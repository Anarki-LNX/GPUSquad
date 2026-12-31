// Tests without cards and without the real Hugging Face.
package host

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/engines"
	"kiserver/internal/hardware"
)

func TestQueuePeopleFirstAgentsNotForgotten(t *testing.T) {
	q := &queue{}
	leave, _ := q.enter(t.Context(), false, nil)
	order := make(chan string, 3)
	join := func(name string, agent bool) {
		n := len(q.line)
		go func() {
			end, err := q.enter(t.Context(), agent, func(int) {})
			if err != nil {
				return
			}
			order <- name
			end()
		}()
		for {
			q.mu.Lock()
			ready := len(q.line) > n
			q.mu.Unlock()
			if ready {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
	join("new agent", true)
	join("old agent", true)
	join("person", false)
	q.mu.Lock()
	for _, w := range q.line { // the second agent has waited long
		if w.agent {
			w.since = time.Now().Add(-2 * agentPatience)
			break
		}
	}
	q.mu.Unlock()
	leave()
	got := []string{<-order, <-order, <-order}
	if got[1] != "person" {
		t.Errorf("want patient agent, person, other agent, got %v", got)
	}
}

func TestQueueCancel(t *testing.T) {
	q := &queue{}
	leave, _ := q.enter(t.Context(), false, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if _, err := q.enter(ctx, false, func(int) {}); err == nil {
		t.Fatal("must give up")
	}
	leave()
	if q.busy || len(q.line) != 0 {
		t.Error("queue is stuck")
	}
}

func TestVulkanOrder(t *testing.T) {
	block := func(kind string, bus int) string {
		return fmt.Sprintf("\tdeviceType        = PHYSICAL_DEVICE_TYPE_%s\n\tdeviceName        = AMD Radeon RX 570 Series (RADV POLARIS10)\n\tpciDomain   = 0\n\tpciBus      = %d\n\tpciDevice   = 0\n\tpciFunction = 0\n", kind, bus)
	}
	d, names := hardware.VulkanOrder([]byte(block("DISCRETE_GPU", 3) + block("DISCRETE_GPU", 45) + "\tdeviceType = PHYSICAL_DEVICE_TYPE_CPU\n"))
	if len(d) != 2 || d["0000:03:00.0"] != "Vulkan0" || d["0000:2d:00.0"] != "Vulkan1" || names["0000:03:00.0"] != "Radeon RX 570" {
		t.Error(d, names)
	}
}

// fakeHub serves one file and breaks off the first transfer in the middle.
func fakeHub(t *testing.T, content, sum string) {
	var tries atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			fmt.Fprintf(w, `[{"path":"../../evil.gguf","size":%d,"lfs":{"oid":"%s"}}]`, len(content), sum)
			return
		}
		if tries.Add(1) == 1 {
			w.Header().Set("Content-Length", fmt.Sprint(len(content)))
			w.Write([]byte(content[:len(content)/2]))
			return
		}
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(content))
	}))
	old := huggingFace
	huggingFace = s.URL
	t.Cleanup(func() { s.Close(); huggingFace = old })
}

func download(t *testing.T, content, sum string) (*Host, string) {
	fakeHub(t, content, sum)
	dir := t.TempDir()
	h, err := New(nil, "", filepath.Join(dir, "run"), filepath.Join(dir, "models"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Download("a/b", "evil", core.Who{}); err != nil {
		t.Fatal(err)
	}
	for range 500 {
		h.mu.Lock()
		finished := len(h.jobs) == 0 || h.jobs[0].Error != ""
		h.mu.Unlock()
		if finished {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return h, dir
}

func TestDownloadContinuesAndStaysInItsFolder(t *testing.T) {
	defer syscall.Umask(syscall.Umask(0o027)) // like the service
	content := strings.Repeat("0123456789", 1000)
	sum := sha256.Sum256([]byte(content))
	_, dir := download(t, content, hex.EncodeToString(sum[:]))
	got, err := os.ReadFile(filepath.Join(dir, "models", "evil.gguf"))
	if err != nil || string(got) != content {
		t.Fatalf("incomplete: %d bytes, %v", len(got), err)
	}
	// The engine runs as another user and has to open the file.
	p := filepath.Join(dir, "models", "evil.gguf")
	if stat, _ := os.Stat(p); stat.Mode().Perm() != 0o644 {
		t.Errorf("the engine cannot read it: %v", stat.Mode())
	}
	os.Chmod(p, 0o640) // from an older version
	if err := readable(p); err != nil {
		t.Error(err)
	}
	if stat, _ := os.Stat(p); stat.Mode().Perm() != 0o644 {
		t.Errorf("an old file is not repaired: %v", stat.Mode())
	}
}

func TestDownloadWithWrongChecksumIsRefused(t *testing.T) {
	h, dir := download(t, "xxxxxxxx", strings.Repeat("0", 64))
	if files, _ := os.ReadDir(filepath.Join(dir, "models")); len(files) != 0 || len(h.jobs) != 1 {
		t.Errorf("a damaged file must not stay: %v %v", files, h.jobs)
	}
}

func TestNoticesFilesPutThereByHand(t *testing.T) {
	h, err := New(nil, "", filepath.Join(t.TempDir(), "run"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	empty := append([]byte("GGUF\x03\x00\x00\x00"), make([]byte, 16)...) // no tensors, no entries
	path := filepath.Join(h.models, "copied.gguf")
	put := func(b []byte) {
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(empty[:10])
	h.notice()
	put(empty)
	h.notice()
	if len(h.files) != 0 {
		t.Error("a file that still changes must wait")
	}
	h.notice()
	if _, ok := h.files["copied"]; !ok {
		t.Error("a new file must appear without a restart")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	h.notice()
	h.notice()
	if len(h.files) != 0 {
		t.Error("a removed file must disappear")
	}
}

func TestDeadCardExplainsTheEngine(t *testing.T) {
	h := &Host{machine: hardware.Machine{Cards: []hardware.Card{{ID: "a"}, {ID: "b"}}}}
	if err := h.engineError(); err != core.ErrEngine {
		t.Error(err)
	}
	h.machine.Cards[1].Lost = true
	if err := h.engineError(); err != core.ErrCardLost {
		t.Error(err)
	}
}

// The second part of Qwen4 is one table that stays on the SSD. The search has to
// know that before the download, otherwise a model that fits looks too big.
func TestSearchKnowsWhatStaysOnTheDisk(t *testing.T) {
	const gib = int64(1) << 30
	var head bytes.Buffer
	name := "per_layer_token_embd.weight"
	for _, v := range []any{uint32(0x46554747), uint32(3), uint64(1), uint64(0), uint64(len(name)), []byte(name), uint32(1), uint64(8), uint32(0), uint64(0)} {
		binary.Write(&head, binary.LittleEndian, v)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			fmt.Fprintf(w, `[{"path":"x/m-00001-of-00002.gguf","size":%d},{"path":"x/m-00002-of-00002.gguf","size":%d}]`, 22*gib, 11*gib)
			return
		}
		if r.URL.Path != "/a/b/resolve/main/x/m-00002-of-00002.gguf" || r.Header.Get("Range") == "" {
			t.Errorf("unexpected request: %s", r.URL)
		}
		w.Write(head.Bytes())
		w.Write(make([]byte, headBytes))
	}))
	old := huggingFace
	huggingFace = s.URL
	defer func() { s.Close(); huggingFace = old }()
	total := int64(8192)
	h := &Host{}
	for i := range 5 {
		h.machine.Cards = append(h.machine.Cards, hardware.Card{ID: fmt.Sprint(i), VRAMTotal: &total})
	}
	h.machine.RAMTotal = 16000
	files, err := h.Files(t.Context(), "a/b")
	if err != nil || len(files) != 1 || files[0].SizeMiB != 33*1024 || files[0].TableMiB != 11*1024 || files[0].Verdict != engines.Good {
		t.Errorf("%+v %v", files, err)
	}
}

// Free room on the cards becomes a longer conversation, but no card and no other
// model has to give way for it.
func TestLongerConversationWhenThereIsRoom(t *testing.T) {
	total := int64(8192)
	m := hardware.Machine{RAMTotal: 16000}
	for i := range 5 {
		m.Cards = append(m.Cards, hardware.Card{ID: fmt.Sprint(i), VRAMTotal: &total})
	}
	const perToken = 83968 // Qwen4
	f := file{model: engines.Model{ID: "q", WeightsMiB: 22100, ContextMiB: contextMiB(perToken, contextTokens), Layers: 41}, perToken: perToken, trained: 1 << 20}
	if p, tokens := roomy(f, m, nil, ""); tokens != 32768 || len(p.Shares) != 4 {
		t.Errorf("%d tokens on %d cards", tokens, len(p.Shares))
	}
	f.trained = 16384
	if _, tokens := roomy(f, m, nil, ""); tokens != 16384 {
		t.Errorf("longer than the model can: %d", tokens)
	}
	f.model.WeightsMiB = 34000
	if _, tokens := roomy(f, m, nil, ""); tokens != contextTokens {
		t.Errorf("there is no room: %d", tokens)
	}
}

// When only the last step is done here, a longer conversation must not push
// layers onto the slow cards of this computer: that happened with Qwen4.
func TestLongerConversationKeepsLayersOnFastCards(t *testing.T) {
	total, pc, laptop := int64(8192), int64(16368), int64(12227)
	m := hardware.Machine{RAMTotal: 16000}
	for i := range 4 {
		m.Cards = append(m.Cards, hardware.Card{ID: fmt.Sprint(i), VRAMTotal: &total})
	}
	m.Cards = append(m.Cards, hardware.Card{ID: "pc", VRAMTotal: &pc, Net: true, OtherMiB: 1000}, hardware.Card{ID: "laptop", VRAMTotal: &laptop, Net: true, OtherMiB: 180})
	const perToken = 83968
	f := file{model: engines.Model{ID: "q", WeightsMiB: 22200, LastMiB: 515, ContextMiB: contextMiB(perToken, contextTokens), RAMMiB: 12300, Layers: 41}, perToken: perToken, trained: 1 << 20}
	p, tokens := roomy(f, m, nil, "")
	if tokens < 16384 || !p.Last || len(p.Shares) != 3 {
		t.Fatalf("%d tokens, %+v", tokens, p)
	}
	var sum int64
	for _, s := range p.Shares {
		sum += s.MiB
	}
	if sum != p.Shares[0].MiB*42 || p.Shares[0].CardID != "0" {
		t.Errorf("one part of 42 belongs here: %+v", p.Shares)
	}
	t.Logf("%d tokens, %+v", tokens, p.Shares)
}

// Qwen4 with all its layers on the two fast cards: only 11 of 41 grow with the
// conversation. Before, all of them counted and it got half the length.
func TestOnlySomeLayersGrow(t *testing.T) {
	total, pc, laptop := int64(8192), int64(16368), int64(12227)
	f := file{model: engines.Model{ID: "q", WeightsMiB: 22224, LastMiB: 515, RAMMiB: 12353, Layers: 41}, perToken: 11 * 2560, trained: 1 << 20, fixed: 30 * stateMiB}
	for i := range 41 {
		size, one := int64(500), int64(0)
		if i >= 32 {
			size = 611
		}
		if i%4 == 3 || i == 40 {
			one = 2560
		}
		f.model.Sizes, f.kv = append(f.model.Sizes, size), append(f.kv, one)
	}
	f.model = f.with(contextTokens)
	for _, busy := range []int64{900, 1400} {
		m := hardware.Machine{RAMTotal: 16000}
		for i := range 4 {
			m.Cards = append(m.Cards, hardware.Card{ID: fmt.Sprint(i), VRAMTotal: &total})
		}
		m.Cards = append(m.Cards, hardware.Card{ID: "pc", VRAMTotal: &pc, Net: true, OtherMiB: busy}, hardware.Card{ID: "laptop", VRAMTotal: &laptop, Net: true, OtherMiB: 200})
		if p, tokens := roomy(f, m, nil, ""); tokens < 32768 || !p.Last {
			t.Errorf("%d in use: %d tokens, %+v", busy, tokens, p.Order)
		}
	}
}

// The extra layer of Qwen4 is only in memory when it is used, then with room for
// computing twice.
func TestGuessingAheadNeedsRoom(t *testing.T) {
	f := file{model: engines.Model{ID: "q", LastMiB: 500, Layers: 4, CanAhead: true}, perToken: 2 * 2560, weights: 4500, extra: 1, kv: []int64{0, 0, 2560, 2560}}
	for range 4 {
		f.layers = append(f.layers, 1000<<20)
	}
	off := f.with(8192)
	if off.WeightsMiB != 3500 || off.Sizes[3] != 0 || off.Memory[3] != 0 || off.Ahead != 0 {
		t.Errorf("%+v", off)
	}
	f.ahead = 2
	on := f.with(8192)
	if on.WeightsMiB != 4500 || on.Sizes[3] != 1001 || on.Memory[3] < aheadMiB || on.LastMiB != 500+aheadMiB || on.Ahead != 2 {
		t.Errorf("%+v", on)
	}
	if again := f.with(8192); again.LastMiB != on.LastMiB || again.ContextMiB != on.ContextMiB {
		t.Error("it must not grow each time")
	}
}

func TestDamagedPartIsLoadedAgain(t *testing.T) {
	content := strings.Repeat("0123456789", 1000)
	sum := sha256.Sum256([]byte(content))
	fakeHub(t, content, hex.EncodeToString(sum[:]))
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "models"), 0o755)
	h, err := New(nil, "", filepath.Join(dir, "run"), filepath.Join(dir, "models"))
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "models", "evil.gguf")
	os.WriteFile(target, []byte(strings.Repeat("x", len(content))), 0o644) // as long, but not the same
	if ok, err := intact(t.Context(), target, hex.EncodeToString(sum[:])); ok || err != nil {
		t.Error(ok, err)
	}
	if _, err := h.Download("a/b", "evil", core.Who{}); err != nil {
		t.Fatal(err)
	}
	for range 300 {
		if b, _ := os.ReadFile(target); string(b) == content {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the damaged file stayed")
}

func TestNoGuessingOverTheNetwork(t *testing.T) {
	f := file{ahead: 1, extra: 1, perToken: 1, weights: 40, layers: []int64{10 << 20, 10 << 20}, model: engines.Model{Layers: 2}}
	alone := hardware.Machine{Cards: []hardware.Card{{ID: "a"}}}
	helped := hardware.Machine{Cards: []hardware.Card{{ID: "a"}, {ID: "pc", Net: true}}}
	if f.aheadFor(alone).ahead != 1 || f.aheadFor(helped).ahead != 0 || f.ahead != 1 {
		t.Error("only while cards of other computers may help")
	}
	if f.model.Here = true; f.aheadFor(helped).ahead != 1 {
		t.Error("the model stays on this computer")
	}
}
