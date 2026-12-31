package crash

import (
	"errors"
	"testing"
)

func TestCatch(t *testing.T) {
	var noted []string
	Note(func(where string) { noted = append(noted, where) })
	defer Note(func(string) {})
	work := func(where string, broken bool) (err error) {
		defer Catch(where, &err)
		if broken {
			var list []int
			list[len(where)]++
		}
		return nil
	}
	if err := work("a", false); err != nil || len(noted) != 0 {
		t.Fatal("nothing has happened", err, noted)
	}
	for range 3 {
		if err := work("a", true); !errors.Is(err, Err) {
			t.Fatal("the caller has to know", err)
		}
	}
	if err := work("b", true); !errors.Is(err, Err) || len(noted) != 2 || noted[1] != "b" {
		t.Error("every place once, not every time", noted)
	}
	func() {
		defer Catch("c", nil)
		panic("nobody asks for the error")
	}()
}
