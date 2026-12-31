// Package crash keeps a mistake in one piece of background work from ending the
// whole server. The web server of Go does the same for requests on its own.
package crash

import (
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"sync"
	"time"
)

// Err means that a piece of work has ended because of a mistake in the program.
var Err = errors.New("crashed")

// quiet is how long the same place is not explained again: something that runs
// every second would otherwise fill the log.
const quiet = time.Hour

var (
	mu   sync.Mutex
	told = map[string]time.Time{}
	note = func(string) {}
)

// Note sets who writes the place of a crash into the log of actions.
func Note(write func(where string)) {
	mu.Lock()
	defer mu.Unlock()
	note = write
}

// Catch ends a panic and reports it through err, which may be nil. It must be
// deferred directly: defer crash.Catch("picture", &err). Use it only where no
// lock can stay behind.
func Catch(where string, err *error) {
	r := recover()
	if r == nil {
		return
	}
	if err != nil {
		*err = fmt.Errorf("%w: %v", Err, r)
	}
	mu.Lock()
	again, write := time.Since(told[where]) < quiet, note
	if !again {
		told[where] = time.Now()
	}
	mu.Unlock()
	if again {
		log.Printf("crash in %s again: %v", where, r)
		return
	}
	log.Printf("crash in %s: %v\n%s", where, r, debug.Stack())
	write(where)
}
