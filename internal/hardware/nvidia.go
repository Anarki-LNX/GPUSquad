package hardware

// Nvidia cards do not report through the kernel, but through nvidia-smi, which
// comes with their driver.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// NvidiaQuery are the arguments for nvidia-smi; ParseNvidia reads the answer.
var NvidiaQuery = []string{"--query-gpu=pci.bus_id,name,memory.total,memory.used,temperature.gpu,power.draw,utilization.gpu", "--format=csv,noheader,nounits"}

// ParseNvidia returns the cards by their PCI address. Values that the card does
// not know, for example "[N/A]" on many laptops, stay empty.
func ParseNvidia(out []byte) map[string]Card {
	cards := map[string]Card{}
	for line := range strings.Lines(string(out)) {
		f := strings.Split(line, ",")
		if len(f) != 7 {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		// nvidia-smi writes 00000000:01:00.0, the kernel 0000:01:00.0.
		id := strings.ToLower(f[0])
		if len(id) == 16 {
			id = id[4:]
		}
		value := func(s string) *float64 {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil
			}
			return &v
		}
		whole := func(s string) *int64 {
			v, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil
			}
			return &v
		}
		cards[id] = Card{ID: id, Name: strings.TrimPrefix(f[1], "NVIDIA "), VRAMTotal: whole(f[2]), VRAMUsed: whole(f[3]), TempC: value(f[4]), PowerW: value(f[5]), LoadPct: value(f[6])}
	}
	return cards
}

// OnBattery says that the computer runs on its battery. Batteries of mice and
// keyboards do not count.
func OnBattery(root string) bool {
	supplies, _ := filepath.Glob(filepath.Join(root, "sys/class/power_supply/*")) // the pattern is valid
	for _, d := range supplies {
		read := func(name string) string {
			b, _ := os.ReadFile(filepath.Join(d, name)) // empty when missing
			return strings.TrimSpace(string(b))
		}
		if read("type") == "Battery" && read("scope") != "Device" && read("status") == "Discharging" {
			return true
		}
	}
	return false
}

// NvidiaIdle says that no card works and none holds a model.
func NvidiaIdle(cards map[string]Card) bool {
	for _, c := range cards {
		if c.LoadPct == nil || *c.LoadPct > 0 || c.VRAMUsed == nil || *c.VRAMUsed > 1024 {
			return false
		}
	}
	return true
}

// NvidiaAsleep says that all Nvidia cards are switched off to save power. Asking
// nvidia-smi would wake them up.
func NvidiaAsleep(root string) bool {
	devices, _ := filepath.Glob(filepath.Join(root, "sys/bus/pci/devices/*")) // the pattern is valid
	found := false
	for _, d := range devices {
		read := func(name string) string {
			b, _ := os.ReadFile(filepath.Join(d, name)) // empty when missing
			return strings.TrimSpace(string(b))
		}
		if read("vendor") != "0x10de" || !strings.HasPrefix(read("class"), "0x03") {
			continue
		}
		if read("power/runtime_status") != "suspended" {
			return false
		}
		found = true
	}
	return found
}

// AddNvidia fills in what the kernel does not know about Nvidia cards.
func AddNvidia(m *Machine, known map[string]Card) {
	for i := range m.Cards {
		if n, ok := known[m.Cards[i].ID]; ok {
			n.Link, n.Asleep = m.Cards[i].Link, m.Cards[i].Asleep
			if n.Asleep { // name and size stay true, readings do not
				n.VRAMUsed, n.TempC, n.PowerW, n.LoadPct = nil, nil, nil, nil
			}
			m.Cards[i] = n
		}
	}
}
