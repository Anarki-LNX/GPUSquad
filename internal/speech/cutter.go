package speech

// An answer arrives in pieces and is written for eyes. This makes sentences of it
// that can be spoken. The text comes from a model and may contain anything, so
// only letters, numbers and ordinary signs are left over.

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// shortPiece: every piece begins with a pause of about a second, so a lone
	// "Ja." waits for the next sentence.
	shortPiece = 40
	// longPiece is about 25 seconds of speech. The voice makes 34 at once.
	longPiece = 350
	// enough ends an answer that was not made for listening, after some minutes.
	enough = 4000
)

// Cutter collects an answer and gives it back in pieces.
type Cutter struct {
	rest string
	said int
}

// Add takes the next part of the answer.
func (c *Cutter) Add(text string) { c.rest += text }

// Next returns the next piece, "" when there is none yet. final means that
// nothing more follows.
func (c *Cutter) Next(final bool) string {
	for c.said < enough {
		text := c.visible(final)
		end := cut(text, final)
		if end == 0 {
			return ""
		}
		piece := Clean(text[:end])
		c.rest = c.rest[end:]
		if piece != "" {
			c.said += len(piece)
			return piece
		}
	}
	return ""
}

// blocks are never spoken: code, and what a model thinks.
var blocks = [][2]string{{"```", "```"}, {"~~~", "~~~"}, {"<think>", "</think>"}}

// visible takes finished blocks out and returns the text before one that is
// still open.
func (c *Cutter) visible(final bool) string {
	for {
		at, kind := -1, 0
		for i, b := range blocks {
			if k := strings.Index(c.rest, b[0]); k >= 0 && (at < 0 || k < at) {
				at, kind = k, i
			}
		}
		if at < 0 {
			return c.rest
		}
		inside := at + len(blocks[kind][0])
		end := strings.Index(c.rest[inside:], blocks[kind][1])
		if end < 0 {
			if final {
				c.rest = c.rest[:at]
			}
			return c.rest[:at]
		}
		c.rest = c.rest[:at] + "\n" + c.rest[inside+end+len(blocks[kind][1]):]
	}
}

// The rules where a sentence does not end ("24. November", "z. B.") come from
// NuOrb, Copyright (c) 2026 Anarki-LNX, MIT License.
var (
	stop  = regexp.MustCompile(`[.!?…:]["“”»)*_]*(\s)|\n`)
	short = regexp.MustCompile(`(?i)(^|[^\pL])(\pL|bzw|ca|nr|dr|prof|st|str|usw|vgl|ggf|inkl|etc|evtl|max|min|mr|mrs|ms|vs|approx)$`)
	digit = regexp.MustCompile(`\d$`)
)

// cut says how many bytes the next piece has, 0: wait for more. It takes as many
// whole sentences as fit.
func cut(text string, final bool) int {
	if final && len(text) <= longPiece {
		return len(text)
	}
	best := 0
	for _, m := range stop.FindAllStringSubmatchIndex(text, -1) {
		if m[1] > longPiece {
			break
		}
		if before := text[:m[0]]; text[m[0]] == '.' && (digit.MatchString(before) || short.MatchString(before)) {
			continue
		}
		best = m[1]
	}
	if best >= shortPiece || best > 0 && len(text) > longPiece {
		return best
	}
	if len(text) <= longPiece {
		return 0
	}
	// One endless sentence: at a comma, otherwise at a gap, otherwise anywhere.
	head := text[:longPiece]
	for _, sign := range []string{", ", " "} {
		if k := strings.LastIndex(head, sign); k >= shortPiece {
			return k + len(sign)
		}
	}
	end := longPiece
	for !utf8.RuneStart(text[end]) {
		end--
	}
	return end
}

var clean = []struct {
	what *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`(?m)^\s*\|.*$`), ""},                                 // tables
	{regexp.MustCompile(`(?m)^\s*([-*_=]\s*){3,}$`), ""},                      // lines
	{regexp.MustCompile(`!\[[^\]\n]*\]\([^)\n]*\)`), ""},                      // pictures
	{regexp.MustCompile(`\[([^\]\n]*)\]\([^)\n]*\)`), "$1"},                   // links
	{regexp.MustCompile(`(?i)\b(https?://|www\.)[^\s<>]*[^\s<>.,;:!?)]`), ""}, // addresses
	{regexp.MustCompile(`</?[\pL|!][^<>\n]*>`), " "},                          // tags, also those that steer a model
	{regexp.MustCompile(`(?m)^[\s>]*(#{1,6}\s+|[-*+•]\s+)?`), ""},
	{regexp.MustCompile(`(?m)([\pL\d)“”"])[ \t*_]*$`), "$1."}, // a line without an end is a sentence all the same
}

// lonely are signs that something in front of them has left behind.
var lonely = regexp.MustCompile(` ([.,;:!?])`)

// Clean turns text for eyes into text for ears, "" when nothing is left.
func Clean(text string) string {
	text = strings.TrimSpace(text)
	for _, c := range clean {
		text = c.what.ReplaceAllString(text, c.with)
	}
	some := false
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			some = true
			return r
		case unicode.IsSpace(r) || r == '_' || r == '\\':
			return ' '
		case strings.ContainsRune("*`#~|[]{}<>^", r):
			return -1
		case unicode.Is(unicode.Mn, r) && r != '\ufe0f', unicode.IsPunct(r), unicode.Is(unicode.Sc, r), unicode.Is(unicode.No, r), strings.ContainsRune("+=°×÷±≈≤≥", r):
			return r
		}
		return -1
	}, text)
	if !some {
		return ""
	}
	return lonely.ReplaceAllString(strings.Join(strings.Fields(text), " "), "$1")
}
