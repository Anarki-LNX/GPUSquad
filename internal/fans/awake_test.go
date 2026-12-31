package fans

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAwakeAndBack(t *testing.T) {
	for _, c := range []struct{ offered, back string }{{"performance powersave\n", "powersave"}, {"performance schedutil powersave\n", "schedutil"}} {
		root := t.TempDir()
		dir := filepath.Join(root, "sys/devices/system/cpu/cpu3/cpufreq")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := write(filepath.Join(dir, "scaling_available_governors"), c.offered); err != nil {
			t.Fatal(err)
		}
		for on, want := range map[bool]string{true: "performance", false: c.back} {
			err := Awake(root, on)
			if b, _ := os.ReadFile(filepath.Join(dir, "scaling_governor")); err != nil || string(b) != want {
				t.Errorf("%v: %q, want %q, %v", on, b, want, err)
			}
		}
	}
	if err := Awake(t.TempDir(), true); err != nil {
		t.Error("a computer without this switch is fine", err)
	}
}
