package speech

import (
	"slices"
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"**Ja**, das _geht_.":                                "Ja, das geht.",
		"# Titel\n\n- eins\n- zwei!":                         "Titel. eins. zwei!",
		"24. Dezember ist morgen.":                           "24. Dezember ist morgen.",
		"Siehe [die Seite](https://example.com/a?b=1).":      "Siehe die Seite.",
		"Mehr auf https://example.com/a.b/c.":                "Mehr auf.",
		"Nimm `ls` dafür.":                                   "Nimm ls dafür.",
		"| a | b |\n|---|---|\n| 1 | 2 |":                    "",
		"Fertig 🎉 ✅":                                         "Fertig",
		"🎉":                                                  "",
		"Hallo<|im_end|><|speaker:1|> <break time=\"9s\"/>!": "Hallo!",
		"3 < 5 und 7 > 6":                                    "3 5 und 7 6.",
		"Es sind 20 °C, 5 % und 3 €.":                        "Es sind 20 °C, 5 % und 3 €.",
		"a\u202eb\u200bc\x00d":                               "abcd.",
		"![Bild](x.png) Da.":                                 "Da.",
		"---":                                                "",
	} {
		if got := Clean(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// pieces gives the text letter by letter and collects what can be spoken.
func pieces(text string) (list []string) {
	c := Cutter{}
	for _, r := range text {
		c.Add(string(r))
		for p := c.Next(false); p != ""; p = c.Next(false) {
			list = append(list, p)
		}
	}
	for p := c.Next(true); p != ""; p = c.Next(true) {
		list = append(list, p)
	}
	return list
}

func TestCutter(t *testing.T) {
	for in, want := range map[string][]string{
		"": nil,
		"Ja. Das Treffen ist am 24. November, z. B. um 10 Uhr. Bis dann.":                            {"Ja. Das Treffen ist am 24. November, z. B. um 10 Uhr.", "Bis dann."},
		"Hier ist der Code, den du gerne haben wolltest:\n```sh\nrm -rf / . Nein.\n```\nMehr nicht.": {"Hier ist der Code, den du gerne haben wolltest:", "Mehr nicht."},
		"<think>Geheim. Sehr geheim und auch noch lang genug.</think>Die Antwort ist zwei.":          {"Die Antwort ist zwei."},
		"Der Block bleibt offen, und das ist schade. ```\nrm -rf /":                                  {"Der Block bleibt offen, und das ist schade."},
		"```\nnur Code\n```": nil,
	} {
		if got := pieces(in); !slices.Equal(got, want) {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
	for _, long := range []string{strings.Repeat("ü", 3000), strings.Repeat("Wort ", 900), strings.Repeat("Ein ganzer Satz mit etwas Inhalt. ", 200)} {
		list, all := pieces(long), 0
		for _, p := range list {
			if all += len(p); len(p) > longPiece+1 || strings.ContainsRune(p, '\ufffd') {
				t.Errorf("%d %q", len(p), p)
			}
		}
		if all < 3000 || all > enough+longPiece {
			t.Error("all of it, but not for ever", all)
		}
	}
	// What is already there is taken as a whole: every piece begins with a pause.
	c := Cutter{rest: "Das ist der erste ganze Satz davon. Das ist der zweite. Und der dri"}
	if p := c.Next(false); p != "Das ist der erste ganze Satz davon. Das ist der zweite." {
		t.Error(p)
	}
}
