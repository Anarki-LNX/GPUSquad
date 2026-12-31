// Package fans keeps the fans of graphics cards at a chosen speed or above. It
// needs root, so it runs as a small service of its own that only reads wishes.
package fans

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Steps are the speeds to choose from, in percent. 0 leaves it to the card.
var Steps = []int{0, 25, 50, 75, 100}

// Wishes says for each card, by its PCI address, how fast its fans turn at least.
type Wishes map[string]int

var address = regexp.MustCompile(`^[0-9a-f]{4}:[0-9a-f]{2}:[0-9a-f]{2}\.[0-7]$`)

// Read takes the wishes from a file that somebody without rights may have
// written: only a normal small file, only valid cards and steps.
func Read(path string) (Wishes, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return Wishes{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a normal file", path)
	}
	var w Wishes
	if err := json.NewDecoder(io.LimitReader(f, 1<<16)).Decode(&w); err != nil {
		return nil, err
	}
	for card, percent := range w {
		if !address.MatchString(card) || percent < 1 || percent > 100 {
			delete(w, card)
		}
	}
	return w, nil
}

// Write stores the wishes completely or not at all.
func Write(path string, w Wishes) error {
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".neu", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".neu", path)
}

// Change stores the wish for one card.
func Change(path, card string, percent int) error {
	w, err := Read(path)
	if err != nil {
		return err
	}
	if percent == 0 {
		delete(w, card)
	} else {
		w[card] = percent
	}
	return Write(path, w)
}

// curve is the least speed in percent that a temperature needs, whatever was
// wished. It is steeper than that of the cards, which turn slowly for long.
func curve(temp float64) int {
	points := [][2]float64{{45, 0}, {55, 35}, {65, 60}, {75, 100}}
	if temp <= points[0][0] {
		return 0
	}
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if temp <= b[0] {
			return int(a[1] + (temp-a[0])/(b[0]-a[0])*(b[1]-a[1]))
		}
	}
	return 100
}

type card struct{ dev, hwmon string }

func find(root, id string) (card, bool) {
	dev := filepath.Join(root, "sys/bus/pci/devices", id)
	found, _ := filepath.Glob(filepath.Join(dev, "hwmon/hwmon*")) // the pattern is valid
	vendor, err := os.ReadFile(filepath.Join(dev, "vendor"))
	if err != nil || strings.TrimSpace(string(vendor)) != "0x1002" || len(found) == 0 {
		return card{}, false
	}
	return card{dev, found[0]}, true
}

func (c card) own() string { return filepath.Join(c.dev, "gpu_od/fan_ctrl") }

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// modern cards refuse a fixed speed but keep a least one themselves.
func (c card) modern() bool { return exists(filepath.Join(c.own(), "fan_minimum_pwm")) }

// Can says whether the fans of a card may be set on this computer. Cards since
// RDNA3 have the old switch too, but it does nothing.
func Can(root, id string) bool {
	c, ok := find(root, id)
	if !ok {
		return false
	}
	return c.modern() || exists(filepath.Join(c.hwmon, "pwm1_enable")) && exists(filepath.Join(c.hwmon, "pwm1")) && !needsSwitch(c)
}

// needsSwitch recognises a card since RDNA3 whose kernel does not offer its own
// control: only those have the new kind of fan table without it.
func needsSwitch(c card) bool {
	b, err := os.ReadFile(filepath.Join(c.dev, "ip_discovery/die/0/GC/0/major"))
	major, bad := strconv.Atoi(strings.TrimSpace(string(b)))
	return err == nil && bad == nil && major >= 11
}

func write(path, text string) error { return os.WriteFile(path, []byte(text), 0o644) }

// set applies a wish. percent 0 gives the fans back to the card.
func (c card) set(percent int) error {
	if c.modern() {
		least, zero := filepath.Join(c.own(), "fan_minimum_pwm"), filepath.Join(c.own(), "fan_zero_rpm_enable")
		if percent == 0 {
			err := write(least, "r")
			if exists(zero) {
				err = errors.Join(err, write(zero, "r"))
			}
			return err
		}
		if exists(zero) { // otherwise a cool card still stops its fans
			if err := errors.Join(write(zero, "0"), write(zero, "c")); err != nil {
				return errors.Join(err, c.set(0))
			}
		}
		low, high := limits(least)
		if err := errors.Join(write(least, strconv.Itoa(min(max(percent, low), high))), write(least, "c")); err != nil {
			return errors.Join(err, c.set(0))
		}
		if !c.holds(percent) {
			return errIgnored // it still controls itself, so nothing has to be taken back
		}
		return nil
	}
	mode, speed := filepath.Join(c.hwmon, "pwm1_enable"), filepath.Join(c.hwmon, "pwm1")
	if percent == 0 {
		return write(mode, "2")
	}
	b, err := os.ReadFile(filepath.Join(c.hwmon, "temp1_input"))
	milli, bad := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	if err := errors.Join(err, bad); err != nil {
		return errors.Join(err, write(mode, "2")) // blind is worse than automatic
	}
	if err := errors.Join(write(mode, "1"), write(speed, strconv.Itoa(max(percent, curve(milli/1000))*255/100))); err != nil {
		return errors.Join(err, write(mode, "2")) // never stay at whatever speed was there before
	}
	if now, err := os.ReadFile(mode); err != nil || strings.TrimSpace(string(now)) != "1" {
		return errors.Join(errIgnored, err, write(mode, "2"))
	}
	return nil
}

var errIgnored = errors.New("the card does not keep the speed of its fans")

var value = regexp.MustCompile(`(?m)^(\d+)%?\s*$`)

// holds says whether a modern card has the least speed that was wished.
func (c card) holds(percent int) bool {
	path := filepath.Join(c.own(), "fan_minimum_pwm")
	b, err := os.ReadFile(path)
	m := value.FindSubmatch(b)
	if err != nil || m == nil {
		return false
	}
	low, high := limits(path)
	now, _ := strconv.Atoi(string(m[1])) // the pattern only finds numbers
	return now == min(max(percent, low), high)
}

var span = regexp.MustCompile(`MINIMUM_PWM:\s*(\d+)\s+(\d+)`)

// limits reads what the card accepts.
func limits(path string) (low, high int) {
	b, err := os.ReadFile(path)
	if m := span.FindSubmatch(b); err == nil && m != nil {
		low, _ = strconv.Atoi(string(m[1])) // the pattern only finds numbers
		high, _ = strconv.Atoi(string(m[2]))
		return low, high
	}
	return 0, 100
}

const (
	every = 2 * time.Second
	again = 15 // rounds after which a modern card is asked whether it still obeys
)

// Trouble is the file in which the service names the cards it cannot set.
const Trouble = "fehler.json"

// Failed reads which cards could not be set, from the folder of the service.
func Failed(dir string) map[string]bool {
	list, failed := []string{}, map[string]bool{}
	b, err := os.ReadFile(filepath.Join(dir, Trouble))
	if err != nil || json.Unmarshal(b, &list) != nil {
		return failed // no file means no trouble
	}
	for _, id := range list {
		failed[id] = true
	}
	return failed
}

// Keep holds the wishes from the file until ctx ends, then the cards decide
// again. In dir it leaves word about cards that cannot be set.
func Keep(ctx context.Context, root, path, dir string) {
	written := "[]"
	tell := func(told map[string]bool, wishes Wishes) {
		list := []string{}
		for id, bad := range told {
			if bad && wishes[id] > 0 {
				list = append(list, id)
			}
		}
		slices.Sort(list)
		b, err := json.Marshal(list)
		if err != nil || string(b) == written || dir == "" {
			return
		}
		file := filepath.Join(dir, Trouble)
		if err := errors.Join(os.WriteFile(file+".neu", b, 0o644), os.Rename(file+".neu", file)); err != nil {
			log.Printf("trouble with the fans was not noted: %v", err)
			return
		}
		written = string(b)
	}
	held := Wishes{}          // what was set last
	told := map[string]bool{} // cards whose trouble is already in the log
	release := func(id string) {
		if c, ok := find(root, id); ok {
			if err := c.set(0); err != nil {
				log.Printf("%s: %v", id, err)
			}
		}
		delete(held, id)
	}
	defer func() {
		for id := range held {
			release(id)
		}
	}()
	for round := 0; ; round++ {
		wishes, err := Read(path)
		if err != nil {
			log.Printf("wishes: %v", err)
			wishes = held // stay as it is
		}
		for id := range held {
			if wishes[id] == 0 {
				release(id)
			}
		}
		for id, percent := range wishes {
			c, ok := find(root, id)
			if !ok || !Can(root, id) {
				continue
			}
			if c.modern() && held[id] == percent && (round%again != 0 || c.holds(percent)) {
				continue
			}
			if err := c.set(percent); err != nil {
				if !told[id] {
					log.Printf("%s: %v", id, err)
				}
				told[id] = true
				delete(held, id) // is on automatic, the next round tries again
			} else {
				told[id], held[id] = false, percent
			}
		}
		tell(told, wishes)
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// Release gives the fans of all cards in the file back, also after a crash.
func Release(root, path string) error {
	wishes, err := Read(path)
	for id := range wishes {
		if c, ok := find(root, id); ok && Can(root, id) {
			err = errors.Join(err, c.set(0))
		}
	}
	return err
}
