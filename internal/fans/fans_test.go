// Tests with invented cards: too slow fans would damage real ones.
package fans

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const id = "0000:01:00.0"

func pretend(t *testing.T, files map[string]string) (root string, read func(string) string) {
	t.Helper()
	root = t.TempDir()
	dev := filepath.Join(root, "sys/bus/pci/devices", id)
	for name, text := range files {
		p := filepath.Join(dev, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, func(name string) string {
		b, err := os.ReadFile(filepath.Join(dev, name))
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(b))
	}
}

func old(temp string) map[string]string {
	return map[string]string{"vendor": "0x1002\n", "hwmon/hwmon1/pwm1": "0", "hwmon/hwmon1/pwm1_enable": "2", "hwmon/hwmon1/temp1_input": temp}
}

func TestCurveNeverFalls(t *testing.T) {
	before := 0
	for temp := 0.0; temp < 120; temp++ {
		now := curve(temp)
		if now < before {
			t.Fatalf("%v °C: %d after %d", temp, now, before)
		}
		before = now
	}
	if curve(75) != 100 || curve(30) != 0 {
		t.Error("full at 75 °C, nothing when cool")
	}
}

func TestWishIsTheLeast(t *testing.T) {
	for _, c := range []struct {
		temp    string
		percent int
		want    string
	}{{"40000", 50, "127"}, {"40000", 25, "63"}, {"80000", 25, "255"}, {"65000", 25, "153"}, {"65000", 75, "191"}} {
		root, read := pretend(t, old(c.temp))
		k, _ := find(root, id)
		if err := k.set(c.percent); err != nil || read("hwmon/hwmon1/pwm1") != c.want || read("hwmon/hwmon1/pwm1_enable") != "1" {
			t.Errorf("%+v: %s, %v", c, read("hwmon/hwmon1/pwm1"), err)
		}
	}
}

func TestWithoutTemperatureTheCardDecides(t *testing.T) {
	root, read := pretend(t, old("broken"))
	k, _ := find(root, id)
	if err := k.set(25); err == nil || read("hwmon/hwmon1/pwm1_enable") != "2" {
		t.Error("must go back to automatic", err)
	}
}

func TestKeepAndRelease(t *testing.T) {
	root, read := pretend(t, old("40000"))
	path := filepath.Join(t.TempDir(), "luefter.json")
	if err := Write(path, Wishes{id: 50}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { Keep(ctx, root, path, ""); close(done) }()
	for range 100 {
		if read("hwmon/hwmon1/pwm1_enable") == "1" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if read("hwmon/hwmon1/pwm1") != "127" {
		t.Error("the wish was not applied")
	}
	cancel()
	<-done
	if read("hwmon/hwmon1/pwm1_enable") != "2" {
		t.Error("after the end the card must decide again")
	}
}

func TestModernCardKeepsItself(t *testing.T) {
	files := old("40000")
	files["ip_discovery/die/0/GC/0/major"] = "11"
	root, _ := pretend(t, files)
	if Can(root, id) {
		t.Error("without permission of the kernel it cannot be set")
	}
	files["gpu_od/fan_ctrl/fan_minimum_pwm"] = "FAN_MINIMUM_PWM:\n15\nOD_RANGE:\nMINIMUM_PWM: 15 100\n"
	root, read := pretend(t, files)
	if low, high := limits(filepath.Join(root, "sys/bus/pci/devices", id, "gpu_od/fan_ctrl/fan_minimum_pwm")); low != 15 || high != 100 {
		t.Error(low, high)
	}
	k, _ := find(root, id)
	// The pretended file only keeps the last word, the real one shows the value.
	if err := k.set(50); !errors.Is(err, errIgnored) || !Can(root, id) || read("hwmon/hwmon1/pwm1_enable") != "2" {
		t.Error("only its own control may be used", err)
	}
}

func TestForeignFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "w")
	os.WriteFile(path, []byte(`{"../../etc":50,"0000:01:00.0":300,"0000:03:00.0":75}`), 0o600)
	if w, err := Read(path); err != nil || len(w) != 1 || w["0000:03:00.0"] != 75 {
		t.Error(w, err)
	}
	link := filepath.Join(dir, "link")
	os.Symlink(path, link)
	if _, err := Read(link); err == nil {
		t.Error("links are refused")
	}
	if w, err := Read(filepath.Join(dir, "missing")); err != nil || len(w) != 0 {
		t.Error("missing means automatic", err)
	}
}

// When the speed cannot be written, the card must decide itself and not stay at
// the speed that was there before.
func TestFailureGoesBackToAutomatic(t *testing.T) {
	root, read := pretend(t, old("40000"))
	dev := filepath.Join(root, "sys/bus/pci/devices", id)
	speed := filepath.Join(dev, "hwmon/hwmon1/pwm1")
	os.Remove(speed)
	if err := os.Mkdir(speed, 0o755); err != nil { // cannot be written, for root neither
		t.Fatal(err)
	}
	path, dir := filepath.Join(t.TempDir(), "luefter.json"), t.TempDir()
	if err := Write(path, Wishes{id: 50}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go Keep(ctx, root, path, dir)
	for range 200 {
		if Failed(dir)[id] {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !Failed(dir)[id] {
		t.Error("nobody hears about it")
	}
	if read("hwmon/hwmon1/pwm1_enable") != "2" {
		t.Error("not on automatic")
	}
	os.Remove(speed)
	os.WriteFile(speed, []byte("0"), 0o644)
	for range 400 {
		if !Failed(dir)[id] {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if Failed(dir)[id] || read("hwmon/hwmon1/pwm1") != "127" {
		t.Error("it is not tried again")
	}
}

func TestModernCardThatIgnoresTheWish(t *testing.T) {
	files := old("40000")
	files["gpu_od/fan_ctrl/fan_minimum_pwm"] = "FAN_MINIMUM_PWM:\n15\nOD_RANGE:\nMINIMUM_PWM: 15 100\n"
	root, _ := pretend(t, files)
	k, _ := find(root, id)
	if k.holds(50) || !k.holds(15) || !k.holds(5) {
		t.Error("the present value is 15, and it cannot be less")
	}
}
