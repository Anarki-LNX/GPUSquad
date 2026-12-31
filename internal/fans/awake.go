package fans

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Awake keeps the processor at full speed, or lets it save power again. While a
// model writes, the processor works in many short moments between the cards. It
// then hardly looks busy, and a saving one stays slow. Idle cores sleep anyway.
func Awake(root string, on bool) error {
	cores, _ := filepath.Glob(filepath.Join(root, "sys/devices/system/cpu/cpu[0-9]*/cpufreq")) // the pattern is valid
	var all error
	for _, dir := range cores {
		b, err := os.ReadFile(filepath.Join(dir, "scaling_available_governors"))
		if err != nil {
			all = errors.Join(all, err)
			continue
		}
		offered := strings.Fields(string(b))
		wanted := []string{"schedutil", "powersave"} // the second is the normal one of Intel
		if on {
			wanted = []string{"performance"}
		}
		if i := slices.IndexFunc(wanted, func(w string) bool { return slices.Contains(offered, w) }); i >= 0 {
			all = errors.Join(all, write(filepath.Join(dir, "scaling_governor"), wanted[i]))
		}
	}
	return all
}
