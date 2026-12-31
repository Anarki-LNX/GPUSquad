package main

// Runs install.sh against an invented system: its own folder instead of /, its
// own programs in the path. The invented sudo only starts invented programs.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"

	"kiserver/internal/brand"
)

// harmless are the real programs that the script may use here.
var harmless = strings.Fields("bash sh awk sed curl tar gzip sha256sum stat mktemp timeout dirname cat cut tr wc sort tail rm mkdir chmod cmp cp mv ln nproc id df uname env sleep touch")

var invented = map[string]string{
	"sudo":          `echo "sudo $*" >>"$T/log"; while :; do case "$1" in --|-n) shift;; -v) exit 0;; *) break;; esac; done; exec "$@"`,
	"ldconfig":      `cat "$T/libs"`,
	"ldd":           `cat "$T/ldd" 2>/dev/null; exit 0`,
	"ip":            `case "$*" in *"route get"*) echo "1.1.1.1 via 192.168.1.50 dev eth0 src 192.168.1.50 uid 1000";; *default*) echo "default via 192.168.1.50 dev eth0";; *) echo "192.168.1.0/24 proto kernel";; esac`,
	"systemd-creds": `:`,
	"systemctl":     `case "$1" in --version) echo "systemd $(cat "$T/systemd") (test)";; is-active) [ -e "$T/active-$3" ];; *) echo "systemctl $*" >>"$T/log";; esac`,
	"vulkaninfo":    `cat "$T/vulkan"`,
	"git":           `:`,
	"bwrap":         `:`,
}

// packager stands for the package manager. It brings everything.
const packager = `echo "PACKAGES ${0##*/} $*" >>"$T/log"; [ ! -e "$T/no-packages" ] || exit 1
for x in git bwrap; do printf '#!/bin/sh\n' >"$T/bin/$x"; done
printf '#!/bin/sh\ncat "$T/vulkan"\n' >"$T/bin/vulkaninfo"; chmod 755 "$T"/bin/*; cp "$T/all-libs" "$T/libs"`

// server stands for the program that is installed.
const server = `#!/bin/bash
R="$GPUSQUAD_TEST_WURZEL"; N=NAME; echo "$N $*" >>"$T/log"
case "$1" in
version) echo "GPUSquad VERSION";;
install) echo working; [ ! -e "$T/slow" ] || sleep 2
  mkdir -p "$R/usr/local/bin"; cp "$0" "$R/usr/local/bin/$N.neu"; mv "$R/usr/local/bin/$N.neu" "$R/usr/local/bin/$N"; touch "$T/active-$N"
  [ ! -e "$T/broken" ] || exit 1;;
engine-add) rm -rf "$R/srv/$N/motoren/aktuell"; mkdir -p "$R/srv/$N/motoren"; cp -r "$2" "$R/srv/$N/motoren/aktuell"; touch "$T/active-$N-motor";;
uninstall) read -r a; [ "$a" = ja ] || exit 1; rm -f "$R/usr/local/bin/$N"; [ "$2" != -alles ] || rm -rf "$R/srv/$N";;
esac
`

const (
	allLibs = "\tlibvulkan.so.1 (libc6,x86-64) => /x\n\tlibssl.so.3 (libc6,x86-64) => /x\n\tlibgomp.so.1 (libc6,x86-64) => /x\n\tlibstdc++.so.6 (libc6,x86-64) => /x\n"
	oneCard = "GPU0:\n\tdeviceType = PHYSICAL_DEVICE_TYPE_DISCRETE_GPU\nGPU1:\n\tdeviceType = PHYSICAL_DEVICE_TYPE_CPU\n"
	card    = "root/sys/bus/pci/devices/0000:01:00.0/"
	driver  = "root/usr/share/vulkan/icd.d/radeon_icd.json"
	engine  = "llama-b13494-bin-ubuntu-vulkan-x64.tar.gz"
)

type system struct {
	*testing.T
	dir, script string
}

func (s system) write(name, text string) {
	s.Helper()
	path := filepath.Join(s.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		s.Fatal(err)
	}
}

func (s system) remove(name string) {
	s.Helper()
	if err := os.RemoveAll(filepath.Join(s.dir, name)); err != nil {
		s.Fatal(err)
	}
}

func (s system) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(s.dir, name)) // empty when it is missing
	return string(b)
}

func packed(t *testing.T, files map[string]string) string {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(files[name]))}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, files[name]); err != nil {
			t.Fatal(err)
		}
	}
	w.Close() // a bytes.Buffer cannot fail
	z.Close()
	return b.String()
}

// publish lays out a release like checksums does.
func (s system) publish(version string) {
	s.Helper()
	s.remove("release")
	text := strings.NewReplacer("NAME", brand.Name, "VERSION", version).Replace(server)
	files := map[string]string{
		brand.Name + "-" + version + "-linux-amd64.tar.gz": packed(s.T, map[string]string{brand.Name: text}),
		"suche-einrichten.sh":                              "echo SEARCH >>\"$T/log\"\n",
	}
	list := ""
	for _, name := range slices.Sorted(maps.Keys(files)) {
		s.write("release/"+name, files[name])
		list += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(files[name])), name)
	}
	s.write("release/SHA256SUMS", list)
	s.write("release/"+engine, s.read("engine.tar.gz"))
}

// computer is an Arch system with one AMD card where everything is ready.
func computer(t *testing.T) system {
	t.Helper()
	s := system{T: t, dir: t.TempDir()}
	for _, name := range harmless {
		real, err := exec.LookPath(name)
		if err != nil {
			t.Skipf("%s is not installed", name)
		}
		s.write("tools/.keep", "")
		if err := os.Symlink(real, filepath.Join(s.dir, "tools", name)); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range invented {
		s.write("bin/"+name, "#!/bin/bash\n"+text+"\n")
	}
	for _, name := range []string{"pacman", "apt-get", "dnf", "zypper"} {
		s.write("bin/"+name, "#!/bin/bash\n"+packager+"\n")
	}
	for name, text := range map[string]string{
		"libs": allLibs, "all-libs": allLibs, "vulkan": oneCard, "systemd": "257", "log": "",
		"root/etc/os-release": "ID=arch\nPRETTY_NAME=\"Arch Linux\"\n", "root/proc/meminfo": "MemTotal: 32000000 kB\n",
		"root/run/systemd/system/x": "", card + "class": "0x030000", card + "vendor": "0x1002", driver: "{}", "home/.cache/x": "",
	} {
		s.write(name, text)
	}
	s.write("engine.tar.gz", packed(t, map[string]string{"b/llama-server": "x", "b/libggml-vulkan.so": "x", "b/libggml-rpc.so": "x"}))
	script, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("ENGINE_SHA256=%x", sha256.Sum256([]byte(s.read("engine.tar.gz"))))
	s.script = regexp.MustCompile(`(?m)^ENGINE_SHA256=.*$`).ReplaceAllString(string(script), sum)
	s.publish("0.1.0")
	return s
}

func (s system) command(args ...string) *exec.Cmd {
	c := exec.Command("bash", append([]string{"-s", "--"}, args...)...)
	c.Env = []string{"PATH=" + s.dir + "/bin:" + s.dir + "/tools", "T=" + s.dir, "HOME=" + s.dir + "/home", "LANG=de_DE.UTF-8",
		"GPUSQUAD_TEST_WURZEL=" + s.dir + "/root", "GPUSQUAD_QUELLE=file://" + s.dir + "/release"}
	c.Stdin = strings.NewReader(s.script) // like curl | bash
	return c
}

// run starts the script and compares success and text. Nothing may be left over.
func (s system) run(ok bool, want string, args ...string) string {
	s.Helper()
	out, err := s.command(args...).CombinedOutput()
	s.check(string(out), err, ok, want)
	return string(out)
}

func (s system) check(out string, err error, ok bool, want string) {
	s.Helper()
	if (err == nil) != ok || !strings.Contains(out, want) {
		s.Fatalf("success %v expected, text %q, got %v:\n%s", ok, want, err, out)
	}
	if left, _ := filepath.Glob("/var/tmp/gpusquad.*"); len(left) > 0 {
		s.Fatalf("left over: %v", left)
	}
}

func (s system) untouched() {
	s.Helper()
	if log := s.read("log"); strings.Contains(log, "sudo") || strings.Contains(log, "install") {
		s.Fatalf("something was changed:\n%s", log)
	}
}

func TestInstallUpdateRemove(t *testing.T) {
	s := computer(t)
	n := brand.Name
	s.run(true, "Nur gezeigt", "--dry-run")
	s.untouched()

	out := s.run(true, "http://192.168.1.50:8090", "--yes")
	if log := s.read("log"); !strings.Contains(log, n+" install\n") || !strings.Contains(log, n+" engine-add ") || strings.Contains(log, "PACKAGES") {
		t.Fatalf("wrong steps:\n%s\n%s", log, out)
	}
	if !strings.HasPrefix(s.read("root/srv/"+n+"/motoren/aktuell/motor-fassung.txt"), "b13494 ") {
		t.Fatal("the engine has no mark")
	}

	s.write("log", "")
	s.run(true, "läuft schon", "--yes")
	s.untouched()

	s.publish("0.2.0-rc1")
	s.run(true, "0.1.0 auf 0.2.0-rc1", "--yes")
	s.publish("0.2.0")
	s.run(true, "0.2.0-rc1 auf 0.2.0", "--yes")
	if log := s.read("log"); strings.Contains(log, "engine-add") {
		t.Fatal("the same engine was installed again")
	}
	s.publish("0.1.0")
	s.write("log", "")
	s.run(false, "neuere Version 0.2.0", "--yes")
	s.untouched()

	s.write("root/srv/"+n+"/modelle/a.gguf", "model")
	s.run(true, "", "--uninstall", "--yes")
	if s.read("root/usr/local/bin/"+n) != "" || s.read("root/srv/"+n+"/modelle/a.gguf") == "" {
		t.Fatal("the program must go, the models must stay")
	}
	s.run(true, "nicht installiert", "--uninstall", "--yes")
}

func TestOwnEngineStays(t *testing.T) {
	s := computer(t)
	path := "root/srv/" + brand.Name + "/motoren/aktuell/llama-server"
	s.write(path, "own")
	s.run(true, "Deinen eigenen Motor", "--yes")
	if s.read(path) != "own" {
		t.Fatal("the own engine was replaced")
	}
}

func TestPackages(t *testing.T) {
	for id, want := range map[string]string{
		"arch":                   "pacman -S --needed --noconfirm git bubblewrap vulkan-tools vulkan-icd-loader openssl-3",
		"cachyos\nID_LIKE=arch":  "pacman -S --needed",
		"debian":                 "apt-get install -y --no-install-recommends git bubblewrap vulkan-tools libvulkan1 libssl3 libgomp1",
		"ubuntu\nID_LIKE=debian": "apt-get install",
		"fedora":                 "dnf install -y --setopt=install_weak_deps=False git bubblewrap vulkan-tools libvulkan.so.1()(64bit) libssl.so.3()(64bit)",
		"\"opensuse-leap\"\nID_LIKE=\"suse opensuse\"": "zypper --non-interactive install --no-recommends git-core bubblewrap vulkan-tools libvulkan1 libopenssl3",
	} {
		s := computer(t)
		s.write("root/etc/os-release", "ID="+id+"\n")
		s.write("libs", "")
		for _, x := range []string{"git", "bwrap", "vulkaninfo"} {
			s.remove("bin/" + x)
		}
		s.run(true, "Fertig", "--yes")
		if log := s.read("log"); !strings.Contains(log, "PACKAGES "+want) {
			t.Fatalf("%s: wrong packages:\n%s", id, log)
		}
	}
	s := computer(t)
	s.write("root/etc/os-release", "ID=nixos\n")
	s.remove("bin/git")
	s.run(false, "kenne ich nicht", "--yes")
	s.untouched()
}

func TestRefusals(t *testing.T) {
	for want, change := range map[string]func(system){
		"Programm awk fehlt":      func(s system) { s.remove("tools/awk") },
		"kein systemd":            func(s system) { s.remove("root/run") },
		"systemd ist zu alt":      func(s system) { s.write("systemd", "249") },
		"Architektur aarch64":     func(s system) { s.write("bin/uname", "#!/bin/sh\n[ \"$1\" = -m ] && echo aarch64 || echo Linux\n") },
		"Unter 2 GB":              func(s system) { s.write("root/proc/meminfo", "MemTotal: 1000000 kB\n") },
		"Kein Platz":              func(s system) { s.write("bin/df", "#!/bin/sh\nprintf 'h\\nx 9 9 9000 9 /\\n'\n") },
		"Keine Grafikkarte":       func(s system) { s.write(card+"vendor", "0x8086") },
		"vulkan-radeon":           func(s system) { s.remove(driver) },
		"Vulkan sieht keine":      func(s system) { s.write("vulkan", "deviceType = PHYSICAL_DEVICE_TYPE_CPU\n") },
		"noch keine veröffentlic": func(s system) { s.remove("release") },
		"unvollständig":           func(s system) { s.write("release/SHA256SUMS", "") },
		"Prüfsumme von " + brand.Name: func(s system) {
			s.write("release/"+brand.Name+"-0.1.0-linux-amd64.tar.gz", "changed")
		},
		"Prüfsumme von llama": func(s system) { s.write("release/"+engine, s.read("engine.tar.gz")[:50]) },
		"abgerissen": func(s system) {
			s.write("bin/curl", "#!/bin/bash\ncase \"$*\" in *llama*) exit 18;; esac\nexec \"$T/tools/curl\" \"$@\"\n")
		},
	} {
		t.Run(want, func(t *testing.T) {
			s := computer(t)
			change(s)
			s.run(false, want, "--yes")
			s.untouched()
		})
	}
}

func TestFailuresLater(t *testing.T) {
	s := computer(t)
	s.write("ldd", "version `GLIBC_9' not found\n")
	s.run(false, "--motor-bauen", "--yes")
	s.untouched()

	s = computer(t)
	s.remove("bin/git")
	s.write("no-packages", "")
	s.run(false, "ließen sich nicht installieren", "--yes")
	if strings.Contains(s.read("log"), brand.Name+" install") {
		t.Fatal("went on without packages")
	}

	s = computer(t)
	s.write("broken", "")
	s.run(false, "räume wieder auf", "--yes")
	if s.read("root/usr/local/bin/"+brand.Name) != "" {
		t.Fatal("a broken first installation was left")
	}
}

func TestSearchAndSwitches(t *testing.T) {
	s := computer(t)
	s.run(true, "Kein Motor", "--yes", "--ohne-motor")
	if strings.Contains(s.read("log"), "SEARCH") || strings.Contains(s.read("log"), "engine-add") {
		t.Fatal("did more than asked")
	}
	s = computer(t)
	s.write("bin/openssl", "#!/bin/sh\n")
	s.write("bin/python3", "#!/bin/sh\n")
	s.run(true, "Fertig", "--yes", "--mit-suche")
	if !strings.Contains(s.read("log"), "SEARCH") {
		t.Fatal("the search is missing")
	}
	s.run(false, "Unbekannt", "--falsch")
	s.run(false, "Nummer", "--version")
	s.run(false, "nicht 9.9.9", "--version", "9.9.9")
	c := s.command("--dry-run")
	c.Env = append(c.Env, "GPUSQUAD_QUELLE=http://example.org")
	out, err := c.CombinedOutput()
	s.check(string(out), err, false, "nur https://")
	c = s.command("--help")
	c.Env = append(c.Env, "LANG=en_US.UTF-8")
	out, err = c.CombinedOutput()
	s.check(string(out), err, true, "--without-engine")
}

// A download that breaks off must not do anything, wherever it ends.
func TestCutScript(t *testing.T) {
	s := computer(t)
	whole := strings.TrimRight(s.script, "\n")
	cuts := []int{len(whole) - 1, len(whole) - 2, len(whole) - 8, len(whole) - 12}
	for i := 200; i < len(whole); i += 997 {
		cuts = append(cuts, i)
	}
	for _, cut := range cuts {
		s.script = whole[:cut]
		c := s.command("--yes")
		var out bytes.Buffer
		c.Stdout = &out
		c.Run() // most often a syntax error, sometimes nothing at all
		if out.Len() > 0 || s.read("log") != "" {
			t.Fatalf("cut at %d of %d: %s%s", cut, len(whole), out.String(), s.read("log"))
		}
	}
}

// at the terminal: wait for a text, type an answer, in pairs.
func (s system) talk(ok bool, want string, args []string, steps ...string) {
	s.Helper()
	s.write("install.sh", s.script)
	c := s.command()
	c.Args = append([]string{"bash", s.dir + "/install.sh"}, args...)
	c.Stdin = nil
	tty, err := pty.Start(c)
	if err != nil {
		s.Fatal(err)
	}
	defer tty.Close()
	stuck := time.AfterFunc(30*time.Second, func() { c.Process.Kill() })
	defer stuck.Stop()
	var out strings.Builder
	buffer := make([]byte, 4096)
	seen := 0
	for {
		n, err := tty.Read(buffer)
		out.Write(buffer[:n])
		if len(steps) > 1 {
			if i := strings.Index(out.String()[seen:], steps[0]); i >= 0 {
				seen += i + len(steps[0])
				if _, err := io.WriteString(tty, steps[1]); err != nil {
					s.Fatal(err)
				}
				steps = steps[2:]
			}
		}
		if err != nil {
			break // Linux reports an error at the end of a terminal
		}
	}
	s.check(out.String(), c.Wait(), ok, want)
	if len(steps) > 0 {
		s.Fatalf("never asked %q:\n%s", steps[0], out.String())
	}
}

func TestQuestions(t *testing.T) {
	n := brand.Name
	s := computer(t)
	s.talk(false, "nichts geändert", nil, "anfangen? [j/N]", "\n")
	s.talk(false, "nichts geändert", nil, "anfangen? [j/N]", "\x03")
	s.untouched()
	s.talk(true, "Fertig", nil, "anfangen? [j/N]", "j\n")

	s.write("root/srv/"+n+"/modelle/a.gguf", "model")
	s.talk(true, "", []string{"--uninstall"}, "entfernen? [j/N]", "j\n", "bleiben die Daten:", "ja\n")
	if s.read("root/srv/"+n+"/modelle/a.gguf") == "" {
		t.Fatal("ja must not delete data")
	}
	s.talk(true, "Fertig", nil, "anfangen? [j/N]", "j\n")
	s.talk(true, "", []string{"--uninstall"}, "entfernen? [j/N]", "j\n", "bleiben die Daten:", "ALLES LÖSCHEN\n")
	if s.read("root/srv/"+n+"/modelle/a.gguf") != "" {
		t.Fatal("the data should be gone")
	}
}

func TestInterrupted(t *testing.T) {
	s := computer(t)
	s.write("bin/curl", "#!/bin/bash\ncase \"$*\" in *llama*) sleep 1;; esac\nexec \"$T/tools/curl\" \"$@\"\n")
	s.talk(false, "nichts geändert", []string{"--yes"}, "Lade llama", "\x03")
	s.untouched()

	s = computer(t)
	s.write("slow", "")
	s.talk(false, "räume wieder auf", []string{"--yes"}, "working", "\x03")
	if s.read("root/usr/local/bin/"+brand.Name) != "" {
		t.Fatal("half an installation was left")
	}
}
