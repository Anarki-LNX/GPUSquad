package module

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const example = `{"schema":1,"id":"probe","version":"1.0.0","lizenz":"AGPL-3.0-only",
"name":{"de":"Probe","en":"Trial"},"kurz":{"de":"Nur ein Test.","en":"Only a test."},"daten":{"de":"Bleibt hier.","en":"Stays here."},
"seite":"probe","nutzt":["eigene-daten"],"plattenplatzMiB":1,
"dienst":{"programm":"basis/probe","ramGrenzeMiB":64},
"dateien":[{"datei":"probe.tar.gz","sha256":"SUM","bytes":5,"ziel":"basis","auspacken":true,"lizenz":"MIT","nennung":{"de":"Probe von uns","en":"Our trial"},"quelle":"https://example.com/a/probe.tar.gz"}]}`

func TestDescriptions(t *testing.T) {
	good := strings.Replace(example, "SUM", strings.Repeat("a", 64), 1)
	if _, err := Parse([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"unknown field":           {`"schema":1`, `"schema":1,"skript":"rm"`},
		"unknown schema":          {`"schema":1`, `"schema":2`},
		"path as name":            {`"id":"probe"`, `"id":"../probe"`},
		"second unit in the name": {`"id":"probe"`, `"id":"probe.service x"`},
		"newest version":          {`"1.0.0"`, `"latest"`},
		"licence":                 {`"lizenz":"MIT"`, `"lizenz":"nur privat"`},
		"language is missing":     {`"en":"Only a test."`, `"en":" "`},
		"dash":                    {`Nur ein Test.`, `Nur \u2013 ein Test.`},
		"unknown right":           {`"eigene-daten"`, `"alles"`},
		"the same right twice":    {`["eigene-daten"]`, `["eigene-daten","eigene-daten"]`},
		"no size":                 {`"plattenplatzMiB":1,`, ``},
		"zero is not unknown":     {`"plattenplatzMiB":1,`, `"plattenplatzMiB":1,"ramMiB":0,`},
		"line in the service":     {`basis/probe`, `basis/probe\nUser=root`},
		"mark of systemd":         {`basis/probe`, `basis/%h`},
		"program elsewhere":       {`basis/probe`, `/bin/sh`},
		"program above":           {`basis/probe`, `basis/../../sh`},
		"no limit":                {`,"ramGrenzeMiB":64`, ``},
		"short checksum":          {`aaaa`, `a`},
		"file elsewhere":          {`"datei":"probe.tar.gz"`, `"datei":"../probe.tar.gz"`},
		"target elsewhere":        {`"ziel":"basis"`, `"ziel":"../basis"`},
		"unknown archive":         {`probe.tar.gz`, `probe.zip`},
		"source without lock":     {`"quelle":"https:`, `"quelle":"http:`},
		"source is missing":       {`,"quelle":"https://example.com/a/probe.tar.gz"`, ``},
		"nobody is named":         {`"en":"Our trial"`, `"en":""`},
		"program and role":        {`"programm":"basis/probe"`, `"programm":"basis/probe","rolle":"speech-service"`},
		"neither":                 {`"programm":"basis/probe",`, ``},
		"unknown role":            {`"programm":"basis/probe"`, `"rolle":"serve"`},
		"card in secret":          {`"programm":"basis/probe"`, `"programm":"basis/probe","karte":true`},
		"service without files":   {`"dateien":[`, `"dateien":[],"x":[`},
	} {
		bad := strings.Replace(good, change[0], change[1], 1)
		if bad == good {
			t.Errorf("%s: nothing was changed", name)
		}
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for _, bad := range []string{"", "{", good + "{}", "[]", "null"} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("%.20q was accepted", bad)
		}
	}
}

func TestOwnModules(t *testing.T) {
	pages := map[string]bool{}
	for _, m := range All() { // panics when one is wrong
		if pages[m.Page] {
			t.Errorf("two modules for %s", m.Page)
		}
		pages[m.Page] = true
	}
	if _, ok := Find("bilder"); !ok || len(All()) == 0 {
		t.Error("pictures are missing")
	}
	if _, ok := Find("../bilder"); ok {
		t.Error("only names of the list")
	}
}

type entry struct {
	name, text string
	kind       byte
	mode       int64
}

func archive(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.kind, Mode: e.mode, Size: int64(len(e.text))}
		if e.kind == tar.TypeSymlink || e.kind == tar.TypeLink {
			h.Linkname, h.Size = e.text, 0
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			w.Write([]byte(e.text))
		}
	}
	if err := errors.Join(w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPlace(t *testing.T) {
	program := entry{"probe", "#!", tar.TypeReg, 0o4755}
	try := func(data []byte, change func(*Manifest, string)) (string, error) {
		from, to := t.TempDir(), t.TempDir()
		sum := sha256.Sum256(data)
		m, err := Parse([]byte(strings.Replace(example, "SUM", hex.EncodeToString(sum[:]), 1)))
		if err != nil {
			t.Fatal(err)
		}
		m.Files[0].Bytes = int64(len(data))
		if err := os.WriteFile(filepath.Join(from, "probe.tar.gz"), data, 0o600); err != nil {
			t.Fatal(err)
		}
		if change != nil {
			change(&m, from)
		}
		return to, m.Place(from, to)
	}
	to, err := try(archive(t, entry{"./", "", tar.TypeDir, 0o700}, program, entry{"lib/a.txt", "x", tar.TypeReg, 0o600},
		entry{"lib/a", "a.0", tar.TypeSymlink, 0o777}, entry{"lib/a.0", "a.txt", tar.TypeSymlink, 0o777}), nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"basis/probe": 0o755, "basis/lib/a.txt": 0o644, "basis/lib": 0o755 | os.ModeDir} {
		if info, err := os.Stat(filepath.Join(to, name)); err != nil || info.Mode() != mode {
			t.Errorf("%s: %v %v", name, info, err)
		}
	}
	if left, _ := filepath.Glob(to + "/.*"); len(left) != 0 {
		t.Error("the copy has to go", left)
	}
	for name, entries := range map[string][]entry{
		"a way out":           {program, {"../x", "x", tar.TypeReg, 0o644}},
		"an absolute path":    {program, {"/tmp/x", "x", tar.TypeReg, 0o644}},
		"a link":              {program, {"x", "/etc/passwd", tar.TypeSymlink, 0o777}},
		"a link elsewhere":    {program, {"x", "lib/probe", tar.TypeSymlink, 0o777}},
		"a link above":        {program, {"lib/x", "../probe", tar.TypeSymlink, 0o777}},
		"a link to nothing":   {program, {"x", "y", tar.TypeSymlink, 0o777}},
		"a link to itself":    {program, {"x", "x", tar.TypeSymlink, 0o777}},
		"a link to a folder":  {program, {"lib", "", tar.TypeDir, 0o755}, {"x", "lib", tar.TypeSymlink, 0o777}},
		"through a link":      {program, {"lib", "", tar.TypeDir, 0o755}, {"x", "lib", tar.TypeSymlink, 0o777}, {"x/y", "x", tar.TypeReg, 0o644}},
		"a link as program":   {{"other", "x", tar.TypeReg, 0o755}, {"probe", "other", tar.TypeSymlink, 0o777}},
		"a hard link":         {program, {"x", "probe", tar.TypeLink, 0o644}},
		"a device":            {program, {"x", "", tar.TypeChar, 0o644}},
		"the same name twice": {program, program},
		"too much":            {program, {"x", strings.Repeat("x", 1<<20), tar.TypeReg, 0o644}},
		"no program":          {{"other", "x", tar.TypeReg, 0o755}},
		"a folder instead":    {{"probe", "", tar.TypeDir, 0o755}},
	} {
		if _, err := try(archive(t, entries...), nil); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	whole := archive(t, program)
	for name, change := range map[string]func(*Manifest, string){
		"wrong checksum": func(m *Manifest, _ string) { m.Files[0].SHA256 = strings.Repeat("0", 64) },
		"wrong size":     func(m *Manifest, _ string) { m.Files[0].Bytes++ },
		"missing file":   func(_ *Manifest, from string) { os.Remove(filepath.Join(from, "probe.tar.gz")) },
		"cut off":        func(_ *Manifest, from string) { os.Truncate(filepath.Join(from, "probe.tar.gz"), 9) },
		"a folder": func(_ *Manifest, from string) {
			os.Remove(from + "/probe.tar.gz")
			os.Mkdir(from+"/probe.tar.gz", 0o755)
		},
	} {
		if to, err := try(whole, change); err == nil || exists(to+"/basis") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func TestServiceEndsItself(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "s")
	start := func(idle time.Duration) chan error {
		os.Remove(socket)
		l, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		mux := http.NewServeMux()
		mux.HandleFunc("GET /ready", func(http.ResponseWriter, *http.Request) {})
		mux.HandleFunc("GET /long", func(http.ResponseWriter, *http.Request) { time.Sleep(300 * time.Millisecond) })
		go func() { ended <- Serve(t.Context(), l, mux, idle) }()
		return ended
	}
	ended := start(100 * time.Millisecond)
	if err := Ask(t.Context(), socket, "GET", "/long"); err != nil {
		t.Error("work must not be cut off by the pause", err)
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("nobody asks, so it has to end")
	}
	ended = start(0)
	if err := errors.Join(Ask(t.Context(), socket, "GET", "/ready"), Ask(t.Context(), socket, "POST", "/end"), <-ended); err != nil {
		t.Error(err)
	}
	if Ask(t.Context(), socket, "GET", "/ready") == nil {
		t.Error("it has ended")
	}
}

// The test starts itself again in the way systemd does it.
func TestSocketFromSystemd(t *testing.T) {
	if os.Getenv("MODULE_TEST") == "service" {
		l, err := Listen()
		if err != nil || l == nil {
			t.Fatal(l, err)
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /ready", func(http.ResponseWriter, *http.Request) {})
		if err := Serve(t.Context(), l, mux, time.Minute); err != nil {
			t.Fatal(err)
		}
		return
	}
	if l, err := Listen(); l != nil || err != nil {
		t.Fatal("without systemd there is none", l, err)
	}
	socket := filepath.Join(t.TempDir(), "s")
	gate, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	f, err := gate.(*net.UnixListener).File()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // the socket stays when the service ends, and starts it again
		c := exec.Command("sh", "-c", `LISTEN_PID=$$ LISTEN_FDS=1 exec "$0" -test.run='^TestSocketFromSystemd$'`, os.Args[0])
		c.Env, c.ExtraFiles = append(os.Environ(), "MODULE_TEST=service"), []*os.File{f}
		var out bytes.Buffer
		c.Stdout, c.Stderr = &out, &out
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		err := errors.Join(Ask(ctx, socket, "GET", "/ready"), Ask(ctx, socket, "POST", "/end"))
		cancel()
		if err := errors.Join(err, c.Wait()); err != nil {
			t.Fatal(err, out.String())
		}
	}
}
