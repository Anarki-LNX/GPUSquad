// Package speech listens and speaks. Two programs of others do the work in a
// service of their own; this package looks after them and connects the server.
// Sound only ever lies in memory, and neither sound nor words go into a log.
package speech

import (
	"context"
	"errors"
	"math"
	"regexp"
)

var (
	// ErrMissing means that nothing is set up for speaking.
	ErrMissing = errors.New("no_speech")
	// ErrFailed means that one of the programs did not start or has ended.
	ErrFailed = errors.New("speech_failed")
	errJob    = errors.New("invalid request")
)

// What the page sends: whole numbers of 16 bits, one channel, little endian.
const (
	HearRate = 16000
	longest  = 60 // seconds, the page stops at the same moment
	// MaxSound is a little more than the longest recording.
	MaxSound = (longest + 1) * HearRate * 2
)

// SpeakRate is the rate of the voice, in the same form.
const SpeakRate = 44100

// Parts of the service that become ready one after the other.
const (
	Hears  = "hears"
	Speaks = "speaks"
)

// voices are chosen by the person who runs the project, one for each language.
var voices = map[string]string{"de": "Wolfgang_de_M_1", "en": "Rupert_en-British_M_1"}

// Known says whether there is a voice for a language.
func Known(lang string) bool { return voices[lang] != "" }

var device = regexp.MustCompile(`^Vulkan\d{1,2}$`)

// Engine listens and speaks. Hear and Speak only work while Run does.
type Engine interface {
	// Ready says whether everything is set up. It starts nothing heavy.
	Ready(ctx context.Context) error
	// Run holds everything in memory until ctx ends or something breaks, and only
	// returns when the memory is free again. news hears what is ready.
	Run(ctx context.Context, device string, news func(part string)) error
	Hear(ctx context.Context, sound []byte) (string, error)
	Speak(ctx context.Context, text, lang string, out func([]byte) error) error
	// End stops the service. The next question would start it again.
	End(ctx context.Context) error
}

// Level is how loud a recording is, in decibels below the loudest possible.
func Level(sound []byte) float64 {
	sum, n := 0.0, len(sound)/2
	for i := range n {
		v := float64(int16(uint16(sound[2*i]) | uint16(sound[2*i+1])<<8))
		sum += v * v
	}
	if sum == 0 {
		return -100
	}
	return max(20*math.Log10(math.Sqrt(sum/float64(n))/32768), -100)
}
