// Tests reading with invented files, so that no real card is needed.
package hardware

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func write(t *testing.T, root, path, text string) {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fakeCard(t *testing.T, root, card, pci string, files map[string]string) {
	dev := "sys/devices/pci0/" + pci
	write(t, root, dev+"/vendor", "0x1002")
	write(t, root, dev+"/device", "0x67df")
	for name, v := range files {
		write(t, root, dev+"/"+name, v)
	}
	dir := filepath.Join(root, "sys/class/drm", card)
	os.MkdirAll(dir, 0o755)
	if err := os.Symlink(filepath.Join(root, dev), filepath.Join(dir, "device")); err != nil {
		t.Fatal(err)
	}
}

func TestRead(t *testing.T) {
	root := t.TempDir()
	write(t, root, "proc/meminfo", "MemTotal: 16318464 kB\nMemAvailable: 15269888 kB")
	write(t, root, "usr/share/hwdata/pci.ids", "1002  AMD\n\t67df  Ellesmere [Radeon RX 570]")
	fakeCard(t, root, "card1", "0000:03:00.0", map[string]string{"mem_info_vram_total": "8589934592", "mem_info_vram_used": "5242880", "power/runtime_status": "suspended"})
	fakeCard(t, root, "card0", "0000:01:00.0", map[string]string{"mem_info_vram_total": "8589934592", "mem_info_vram_used": "13631488", "gpu_busy_percent": "0", "power/runtime_status": "active", "hwmon/hwmon2/temp1_input": "23000", "hwmon/hwmon2/in0_input": "750", "hwmon/hwmon2/fan1_input": "1240", "hwmon/hwmon2/power1_input": "6100000"})
	write(t, root, "proc/cpuinfo", "processor : 0\nmodel name\t: Test CPU @ 3 GHz")
	write(t, root, "proc/stat", "cpu  100 0 100 700 100 0 0 0 50 0\ncpu0 1")
	r := Reader{Root: root}
	m := r.Read()
	if m.CPUPct != nil || m.CPUName != "Test CPU @ 3 GHz" {
		t.Errorf("the first reading cannot know the load: %+v", m)
	}
	write(t, root, "sys/class/drm/card0/device/hwmon/hwmon2/pwm1", "0")
	if rpm := r.Read().Cards[0].FanRPM; rpm == nil || *rpm != 0 {
		t.Errorf("a stopped fan still reports its last speed: %v", rpm)
	}
	write(t, root, "proc/stat", "cpu  150 0 125 800 125 0 0 0 99 0")
	if p := r.Read().CPUPct; p == nil || *p != 38 {
		t.Errorf("load: %v", p)
	}
	if m.RAMTotal != 15936 || m.RAMUsed != 1024 || len(m.Cards) != 2 {
		t.Fatalf("machine: %+v", m)
	}
	a, b := m.Cards[0], m.Cards[1]
	if a.ID != "0000:01:00.0" || a.Name != "Radeon RX 570" || *a.VRAMTotal != 8192 || *a.TempC != 23 || *a.PowerW != 6 || *a.VoltageV != 0.75 || *a.FanRPM != 1240 || *a.LoadPct != 0 {
		t.Errorf("active card: %+v", a)
	}
	if !b.Asleep || b.TempC != nil || b.PowerW != nil || *b.VRAMTotal != 8192 {
		t.Errorf("sleeping card must have no invented values: %+v", b)
	}
	os.RemoveAll(filepath.Join(root, "sys/class/drm/card1"))
	if m = r.Read(); len(m.Cards) != 2 || !m.Cards[1].Lost {
		t.Errorf("a vanished card must be shown as lost: %+v", m.Cards)
	}
}

func TestNvidia(t *testing.T) {
	m := Machine{Cards: []Card{{ID: "0000:01:00.0", Name: "0x10de", Link: "x8"}, {ID: "0000:05:00.0", Name: "AMD"}}}
	AddNvidia(&m, ParseNvidia([]byte("00000000:01:00.0, NVIDIA GeForce RTX 5070 Ti Laptop GPU, 12227, 15, 41, [N/A], 0\nbroken\n")))
	c := m.Cards[0]
	if c.Name != "GeForce RTX 5070 Ti Laptop GPU" || *c.VRAMTotal != 12227 || *c.TempC != 41 || c.PowerW != nil || *c.LoadPct != 0 || c.Link != "x8" || m.Cards[1].Name != "AMD" {
		t.Errorf("%+v", m.Cards)
	}
}

func TestNvidiaSleeps(t *testing.T) {
	root := t.TempDir()
	dev := "sys/bus/pci/devices/0000:01:00.0/"
	write(t, root, dev+"vendor", "0x10de")
	write(t, root, dev+"class", "0x030000")
	write(t, root, dev+"power/runtime_status", "suspended")
	write(t, root, "sys/bus/pci/devices/0000:01:00.1/vendor", "0x10de") // its sound part does not count
	write(t, root, "sys/bus/pci/devices/0000:01:00.1/class", "0x040300")
	if !NvidiaAsleep(root) {
		t.Error("a sleeping card must not be asked")
	}
	write(t, root, dev+"power/runtime_status", "active")
	if NvidiaAsleep(root) || NvidiaAsleep(t.TempDir()) {
		t.Error("awake, or no card at all")
	}
	known := ParseNvidia([]byte("00000000:01:00.0, NVIDIA GeForce RTX 5070 Ti Laptop GPU, 12227, 15, 41, 9.5, 0"))
	if !NvidiaIdle(known) || NvidiaIdle(ParseNvidia([]byte("00000000:01:00.0, x, 12227, 9000, 41, 9.5, 0"))) {
		t.Error("idle means no work and no model")
	}
	m := Machine{Cards: []Card{{ID: "0000:01:00.0", Asleep: true}}}
	AddNvidia(&m, known)
	if c := m.Cards[0]; !c.Asleep || *c.VRAMTotal != 12227 || c.TempC != nil || c.VRAMUsed != nil {
		t.Errorf("a sleeping card keeps its size but has no old readings: %+v", c)
	}
}

func TestOnBattery(t *testing.T) {
	root := t.TempDir()
	mouse, main := "sys/class/power_supply/hidpp_battery_0/", "sys/class/power_supply/BAT0/"
	write(t, root, mouse+"type", "Battery")
	write(t, root, mouse+"scope", "Device")
	write(t, root, mouse+"status", "Discharging")
	write(t, root, main+"type", "Battery")
	write(t, root, main+"status", "Not charging")
	if OnBattery(root) {
		t.Error("plugged in, only the mouse uses its battery")
	}
	write(t, root, main+"status", "Discharging")
	if !OnBattery(root) {
		t.Error("the laptop runs on battery")
	}
}

func TestStuckCard(t *testing.T) {
	if !stuck(&os.PathError{Op: "read", Path: "gpu_busy_percent", Err: syscall.EBUSY}) {
		t.Error("a busy answer means that the driver hangs")
	}
	if stuck(nil) || stuck(os.ErrNotExist) {
		t.Error("a missing reading is no failure")
	}
}
