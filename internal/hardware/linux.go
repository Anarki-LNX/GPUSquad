package hardware

// Reads machine and cards from the Linux kernel (/proc and /sys), without any
// extra program. AMD cards report everything there; other vendors only appear
// with their name, missing values stay empty.

import (
	"bufio"
	"cmp"
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// Reader reads one computer. Root is "/" except in tests.
type Reader struct {
	Root  string
	mu    sync.Mutex // one reading at a time, it changes the fields below
	busy  uint64     // processor time so far, to compute the load since the last reading
	all   uint64
	known map[string]Card // cards seen since the start, to notice a lost one
	names map[string]string
	cpu   string
}

var cardDir = regexp.MustCompile(`^card\d+$`)

const amdVendor = "0x1002"

// Read returns the current values. Cards are ordered by their PCI address.
func (r *Reader) Read() Machine {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.known == nil {
		r.known = map[string]Card{}
		r.names = r.pciNames()
	}
	m := Machine{ID: "local", Name: r.text("proc/sys/kernel/hostname"), Cards: []Card{}}
	mem := r.meminfo()
	m.RAMTotal, m.RAMUsed = mem["MemTotal"]/1024, (mem["MemTotal"]-mem["MemAvailable"])/1024

	m.CPUName = r.cpuName()
	m.CPUPct = r.cpuLoad()

	seen := map[string]bool{}
	entries, _ := os.ReadDir(filepath.Join(r.Root, "sys/class/drm")) // missing: no cards
	for _, e := range entries {
		if !cardDir.MatchString(e.Name()) {
			continue
		}
		dev, err := filepath.EvalSymlinks(filepath.Join(r.Root, "sys/class/drm", e.Name(), "device"))
		if err != nil {
			continue
		}
		c, ok := r.card(dev)
		if ok {
			seen[c.ID] = true
			r.known[c.ID] = c
			m.Cards = append(m.Cards, c)
		}
	}
	for id, old := range r.known {
		if !seen[id] {
			m.Cards = append(m.Cards, Card{ID: id, Name: old.Name, Lost: true, Link: old.Link})
		}
	}
	slices.SortFunc(m.Cards, func(a, b Card) int { return cmp.Compare(a.ID, b.ID) })
	return m
}

func (r *Reader) card(dev string) (Card, bool) {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dev, name))
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	vendor := read("vendor")
	c := Card{ID: filepath.Base(dev)}
	c.Name = r.names[strings.TrimPrefix(vendor, "0x")+":"+strings.TrimPrefix(read("device"), "0x")]
	if c.Name == "" {
		c.Name = vendor + ":" + read("device")
	}
	if s, w := read("current_link_speed"), read("current_link_width"); s != "" {
		c.Link = s + " x" + w
	}
	total, ok := number(read("mem_info_vram_total"))
	if vendor != amdVendor {
		c.Asleep = read("power/runtime_status") == "suspended"
		return c, vendor == "0x10de" // Nvidia: visible, values follow with its driver
	}
	if !ok {
		c.Lost = true
		return c, true
	}
	total /= 1 << 20
	c.VRAMTotal = &total
	if used, ok := number(read("mem_info_vram_used")); ok {
		used /= 1 << 20
		c.VRAMUsed = &used
	}
	// A sleeping card has no sensors, and asking would only wake it up.
	if read("power/runtime_status") == "suspended" {
		c.Asleep = true
		return c, true
	}
	if _, err := os.ReadFile(filepath.Join(dev, "gpu_busy_percent")); stuck(err) {
		return Card{ID: c.ID, Name: c.Name, Link: c.Link, Lost: true}, true
	}
	if v, ok := number(read("gpu_busy_percent")); ok {
		f := float64(v)
		c.LoadPct = &f
	}
	hw, _ := filepath.Glob(filepath.Join(dev, "hwmon/hwmon*")) // the pattern is valid
	for _, h := range hw {
		rel := func(name string) (int64, bool) {
			b, err := os.ReadFile(filepath.Join(h, name))
			if err != nil {
				return 0, false
			}
			return number(strings.TrimSpace(string(b)))
		}
		if v, ok := rel("temp1_input"); ok {
			f := float64(v / 1000)
			c.TempC = &f
		}
		if v, ok := rel("in0_input"); ok { // millivolts
			f := float64(v) / 1000
			c.VoltageV = &f
		}
		if v, ok := rel("fan1_input"); ok {
			// A cool card stops its fan but keeps reporting the last speed.
			if power, ok := rel("pwm1"); ok && power == 0 {
				v = 0
			}
			f := float64(v)
			c.FanRPM = &f
		}
		// Older cards call it power1_input, newer ones power1_average.
		for _, name := range []string{"power1_average", "power1_input"} {
			if v, ok := rel(name); ok {
				f := float64(v / 1_000_000)
				c.PowerW = &f
				break
			}
		}
	}
	return c, true
}

// stuck recognises a card whose driver hangs in a reset: the card is still
// listed and awake, but every reading is refused as busy.
func stuck(err error) bool { return errors.Is(err, syscall.EBUSY) }

func number(s string) (int64, bool) {
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err == nil
}

func (r *Reader) text(path string) string {
	b, _ := os.ReadFile(filepath.Join(r.Root, path)) // empty when missing
	return strings.TrimSpace(string(b))
}

// cpuLoad is the share of time in which the processor worked since the last call.
func (r *Reader) cpuLoad() *float64 {
	line, _, _ := strings.Cut(r.text("proc/stat"), "\n")
	f := strings.Fields(line)
	if len(f) < 8 || f[0] != "cpu" {
		return nil
	}
	var all, idle uint64
	for i, v := range f[1:min(len(f), 9)] { // the fields behind are already contained
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return nil
		}
		all += n
		if i == 3 || i == 4 { // idle and waiting for the disk
			idle += n
		}
	}
	before, beforeBusy := r.all, r.busy
	r.all, r.busy = all, all-idle
	if before == 0 || all <= before || r.busy < beforeBusy {
		return nil // the first reading has nothing to compare with
	}
	pct := math.Round(float64(r.busy-beforeBusy) / float64(all-before) * 100)
	return &pct
}

func (r *Reader) cpuName() string {
	if r.cpu == "" {
		for line := range strings.Lines(r.text("proc/cpuinfo")) {
			if name, ok := strings.CutPrefix(line, "model name"); ok {
				_, name, _ = strings.Cut(name, ":")
				r.cpu = strings.TrimSpace(name)
				break
			}
		}
	}
	return r.cpu
}

func (r *Reader) meminfo() map[string]int64 {
	out := map[string]int64{}
	for line := range strings.Lines(r.text("proc/meminfo")) {
		if f := strings.Fields(line); len(f) >= 2 {
			out[strings.TrimSuffix(f[0], ":")], _ = number(f[1])
		}
	}
	return out
}

// pciNames reads the readable names of graphics cards, "" if the list is missing.
func (r *Reader) pciNames() map[string]string {
	names := map[string]string{}
	f, err := os.Open(filepath.Join(r.Root, "usr/share/hwdata/pci.ids"))
	if err != nil {
		return names
	}
	defer f.Close()
	vendor := ""
	for s := bufio.NewScanner(f); s.Scan(); {
		line := s.Text()
		switch {
		case line == "" || line[0] == '#':
		case line[0] != '\t':
			vendor = strings.Fields(line)[0]
		case (vendor == "1002" || vendor == "10de") && !strings.HasPrefix(line, "\t\t") && len(line) > 7:
			name := line[7:]
			if a, b := strings.Index(name, "["), strings.LastIndex(name, "]"); a >= 0 && b > a {
				name = name[a+1 : b]
			}
			names[vendor+":"+line[1:5]] = name
		}
	}
	return names
}
