package host

// Searching, downloading, deleting and measuring models. Hugging Face is the
// only address outside, and only when somebody searches or downloads.

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"kiserver/internal/brand"
	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/engines"
	"kiserver/internal/gguf"
)

var huggingFace = "https://huggingface.co" // replaced in tests

// freeAfter must stay free on the disk after a download.
const freeAfter = 5 << 30

var repoName = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)

// client follows redirects only within Hugging Face.
var client = &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
	h := r.URL.Hostname()
	if r.URL.Scheme != "https" || h != "huggingface.co" && !strings.HasSuffix(h, ".huggingface.co") && !strings.HasSuffix(h, ".hf.co") || len(via) > 5 {
		return fmt.Errorf("redirect to %s refused", h)
	}
	return nil
}}

func ask(ctx context.Context, address string, v any) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return err
	}
	r.Header.Set("User-Agent", brand.Name)
	res, err := client.Do(r)
	if err != nil {
		return fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	defer res.Body.Close()
	if res.StatusCode == 404 || res.StatusCode == 401 {
		return core.ErrNotFound
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("%w: %s", core.ErrUnreachable, res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(v)
}

// Search asks Hugging Face for repositories with GGUF files.
func (h *Host) Search(ctx context.Context, query string) ([]core.SearchHit, error) {
	var raw []struct {
		ID        string   `json:"id"`
		Downloads int64    `json:"downloads"`
		Tags      []string `json:"tags"`
	}
	q := url.Values{"search": {query}, "filter": {"gguf"}, "sort": {"downloads"}, "direction": {"-1"}, "limit": {"30"}}
	if err := ask(ctx, huggingFace+"/api/models?"+q.Encode(), &raw); err != nil {
		return nil, err
	}
	hits := []core.SearchHit{}
	for _, m := range raw {
		license := "?"
		for _, t := range m.Tags {
			if l, ok := strings.CutPrefix(t, "license:"); ok {
				license = l
			}
		}
		hits = append(hits, core.SearchHit{Repo: m.ID, Downloads: m.Downloads, License: license})
	}
	return hits, nil
}

type remote struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	LFS  struct {
		SHA256 string `json:"oid"`
	} `json:"lfs"`
}

// remoteFiles lists the model files of a repository, parts grouped by model.
func remoteFiles(ctx context.Context, repo string) (map[string][]remote, error) {
	if !repoName.MatchString(repo) || strings.Contains(repo, "..") {
		return nil, core.ErrBadRequest
	}
	var tree []remote
	if err := ask(ctx, huggingFace+"/api/models/"+repo+"/tree/main?recursive=true", &tree); err != nil {
		return nil, err
	}
	groups := map[string][]remote{}
	for _, f := range tree {
		name, ok := strings.CutSuffix(path.Base(f.Path), ".gguf")
		if !ok || strings.HasPrefix(name, "mmproj") || strings.HasPrefix(name, "mtp-") || strings.HasPrefix(name, "dflash") || strings.HasPrefix(name, "dspark") {
			continue
		}
		if m := shard.FindStringSubmatch(name); m != nil {
			name = m[1]
		}
		groups[name] = append(groups[name], f)
	}
	return groups, nil
}

// headBytes is enough for the description of a part that is not the first; only
// the first one contains the long list of words.
const headBytes = 64 << 10

// tablePart asks how much of a part is a table that is only looked up. Unknown counts as nothing,
// then the estimate is only too careful.
func tablePart(ctx context.Context, repo string, p remote) int64 {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, "GET", huggingFace+"/"+repo+"/resolve/main/"+(&url.URL{Path: p.Path}).EscapedPath(), nil)
	if err != nil {
		return 0
	}
	r.Header.Set("User-Agent", brand.Name)
	r.Header.Set("Range", fmt.Sprintf("bytes=0-%d", headBytes-1))
	res, err := client.Do(r)
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 206 {
		return 0
	}
	info, err := gguf.ReadFrom(io.LimitReader(res.Body, headBytes), p.Size, p.Path)
	if err != nil {
		return 0
	}
	return info.Table
}

// tableParts asks for all models of a repository at once, a few at a time.
func tableParts(ctx context.Context, repo string, groups map[string][]remote) map[string]int64 {
	var mu sync.Mutex
	var all sync.WaitGroup
	slots := make(chan struct{}, 8)
	out := map[string]int64{}
	for name, parts := range groups {
		for _, p := range parts {
			m := shard.FindStringSubmatch(strings.TrimSuffix(path.Base(p.Path), ".gguf"))
			if m == nil || strings.Trim(m[2], "0") == "1" {
				continue
			}
			all.Go(func() {
				defer crash.Catch("model search", nil)
				slots <- struct{}{}
				defer func() { <-slots }()
				n := tablePart(ctx, repo, p)
				mu.Lock()
				out[name] += n
				mu.Unlock()
			})
		}
	}
	all.Wait()
	return out
}

// Files lists what can be downloaded, with an estimate whether it would fit. The
// exact plan is only possible once the file is here.
func (h *Host) Files(ctx context.Context, repo string) ([]core.RemoteFile, error) {
	groups, err := remoteFiles(ctx, repo)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	machine := h.forModels()
	h.mu.Unlock()
	out := []core.RemoteFile{}
	tables := tableParts(ctx, repo, groups)
	for name, parts := range groups {
		var size int64
		for _, p := range parts {
			size += p.Size
		}
		mib, table := size>>20, tables[name]>>20
		cards := mib - table
		plan := engines.MakePlan(engines.Model{WeightsMiB: cards, ContextMiB: cards/12 + 300, RAMMiB: cacheRAMMiB + table, Layers: 40}, machine, nil, "")
		out = append(out, core.RemoteFile{File: name, SizeMiB: mib, TableMiB: table, Verdict: plan.Verdict, Reason: plan.Reason})
	}
	slices.SortFunc(out, func(a, b core.RemoteFile) int { return cmp.Compare(a.SizeMiB, b.SizeMiB) })
	return out, nil
}

// Download fetches a model with all its parts. An interrupted download goes on
// where it stopped; the file only appears once its checksum is right.
func (h *Host) Download(repo, name string, who core.Who) (int, error) {
	h.mu.Lock()
	ctx := h.ctx
	h.mu.Unlock()
	groups, err := remoteFiles(ctx, repo)
	if err != nil {
		return 0, err
	}
	parts := groups[name]
	var total int64
	for _, p := range parts {
		if len(p.LFS.SHA256) != 64 || p.Size <= 0 {
			return 0, core.ErrNotFound
		}
		total += p.Size
	}
	if len(parts) == 0 {
		return 0, core.ErrNotFound
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.files[name]; ok {
		return 0, core.ErrAlreadyLoaded
	}
	for _, j := range h.jobs {
		if j.Kind == "download" && j.ModelID == name && j.Error == "" {
			return 0, core.ErrBusy
		}
	}
	return h.start(core.Job{Kind: "download", By: who.ID, ModelID: name, Title: name, Total: total >> 20, Unit: "MiB"}, func(ctx context.Context, j *job) error {
		var before int64
		for _, p := range parts {
			if err := h.fetch(ctx, repo, p, func(done int64) { h.progress(j, (before+done)>>20) }); err != nil {
				return err
			}
			before += p.Size
		}
		h.mu.Lock()
		h.scan()
		h.mu.Unlock()
		return nil
	}), nil
}

func (h *Host) fetch(ctx context.Context, repo string, p remote, progress func(int64)) error {
	target := filepath.Join(h.models, path.Base(p.Path))
	if stat, err := os.Stat(target); err == nil && stat.Size() == p.Size {
		// This part is already here, but it may have been copied by hand or be damaged.
		if ok, err := intact(ctx, target, p.LFS.SHA256); ok || err != nil {
			return err
		}
		log.Printf("%s is damaged and is downloaded again", target)
	}
	partial := target + ".teil"
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	sum := sha256.New()
	have, err := io.Copy(sum, f) // checks what is already here
	if err != nil {
		return err
	}
	if have > p.Size {
		return h.damaged(partial)
	}
	var disk syscall.Statfs_t
	if err := syscall.Statfs(h.models, &disk); err != nil {
		return err
	}
	if int64(disk.Bavail)*disk.Bsize < p.Size-have+freeAfter {
		return core.ErrNoSpace
	}
	for failures := 0; have < p.Size; {
		n, err := h.piece(ctx, repo, p, have, io.MultiWriter(f, sum), func(n int64) { progress(have + n) })
		have += n
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return err
		}
		if n > 0 {
			failures = 0
		}
		if failures++; failures > 5 {
			return fmt.Errorf("%w: %v", core.ErrUnreachable, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(failures) * 2 * time.Second):
		}
	}
	if hex.EncodeToString(sum.Sum(nil)) != p.LFS.SHA256 {
		return h.damaged(partial)
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return errors.Join(f.Chmod(0o644), os.Rename(partial, target)) // independent of the umask
}

// intact compares a complete file with its checksum.
func intact(ctx context.Context, path, sum string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h, buf := sha256.New(), make([]byte, 1<<20)
	for {
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			return hex.EncodeToString(h.Sum(nil)) == sum, nil
		}
		if err := cmp.Or(err, ctx.Err()); err != nil {
			return false, err
		}
	}
}

// damaged removes a file with a wrong checksum, so that the next try starts fresh.
func (h *Host) damaged(partial string) error {
	if err := os.Remove(partial); err != nil {
		return err
	}
	return fmt.Errorf("%w: wrong checksum, please download again", core.ErrUnreachable)
}

func (h *Host) piece(ctx context.Context, repo string, p remote, from int64, out io.Writer, progress func(int64)) (int64, error) {
	escaped := (&url.URL{Path: p.Path}).EscapedPath()
	r, err := http.NewRequestWithContext(ctx, "GET", huggingFace+"/"+repo+"/resolve/main/"+escaped, nil)
	if err != nil {
		return 0, err
	}
	r.Header.Set("User-Agent", brand.Name)
	want := http.StatusOK
	if from > 0 {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
		want = http.StatusPartialContent
	}
	res, err := client.Do(r)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		return 0, fmt.Errorf("%s", res.Status)
	}
	var done int64
	shown := time.Now()
	buf := make([]byte, 1<<20)
	body := io.LimitReader(res.Body, p.Size-from)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return done, err
			}
			done += int64(n)
			if time.Since(shown) > 300*time.Millisecond {
				progress(done)
				shown = time.Now()
			}
		}
		if err == io.EOF {
			return done, nil
		}
		if err != nil {
			return done, err
		}
	}
}

// Delete removes the files of a model that is not loaded.
func (h *Host) Delete(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	f, ok := h.files[id]
	if !ok {
		return core.ErrNotFound
	}
	if slices.ContainsFunc(h.loaded, func(l core.Loaded) bool { return l.ModelID == id }) || slices.ContainsFunc(h.jobs, func(j *job) bool { return j.ModelID == id && j.Error == "" }) {
		return core.ErrBusy
	}
	for _, p := range f.parts {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	h.scan()
	h.soon()
	return nil
}

const benchmarkRuns = 3

// Benchmark measures reading and writing of a loaded model three times and
// stores the mean. It waits its turn like every other request.
func (h *Host) Benchmark(id string, who core.Who) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	i := slices.IndexFunc(h.loaded, func(l core.Loaded) bool { return l.ModelID == id })
	if i < 0 || h.motor == nil {
		return 0, core.ErrNotLoaded
	}
	m, cards := h.motor, len(h.loaded[i].Shares)
	q := h.queues[id]
	if q == nil {
		q = &queue{}
		h.queues[id] = q
	}
	prompt := strings.Repeat("Der Rechner steht im Keller und rechnet an einer Aufgabe. ", 40)
	return h.start(core.Job{Kind: "benchmark", By: who.ID, ModelID: id, Title: h.files[id].model.Name, Total: 100, Unit: "%"}, func(ctx context.Context, j *job) error {
		leave, err := q.enter(ctx, true, func(int) {})
		if err != nil {
			return err
		}
		defer leave()
		var read, write float64
		for run := range benchmarkRuns {
			// A different beginning and no cache, so that everything is really read.
			text := fmt.Sprintf("Lauf %d. %s Fasse das ausführlich zusammen.", run, prompt)
			s, err := m.Chat(ctx, id, []core.Message{{Role: "user", Text: text}}, map[string]any{"max_tokens": 128, "cache_prompt": false}, func(string, string) {})
			if err != nil {
				return err
			}
			read, write = read+s.Read/benchmarkRuns, write+s.Write/benchmarkRuns
			h.progress(j, int64((run+1)*100/benchmarkRuns))
		}
		_, err = h.store.DB.Exec("INSERT INTO benchmarks (model,at,read_tps,write_tps,cards) VALUES (?,?,?,?,?)", id, time.Now().Unix(), read, write, cards)
		return err
	}), nil
}
