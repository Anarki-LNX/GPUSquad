// Tests the whole way with scripted models: manager, worker, reviewer.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"kiserver/internal/projects"
	"kiserver/internal/providers"
	"kiserver/internal/terminals"
)

type script struct {
	room    int // tokens of a local model, 0: unknown
	answers []providers.Turn
	seen    []providers.Turn // what it was given in the last step
}

func (s *script) Next(_ context.Context, turns []providers.Turn, _ []providers.Tool) (providers.Turn, error) {
	s.seen = turns
	if len(s.answers) == 0 {
		return providers.Turn{Role: "assistant", Text: "Fertig."}, nil
	}
	a := s.answers[0]
	s.answers = s.answers[1:]
	return a, nil
}

func (s *script) Room() int { return s.room }

// results are the answers of the tools in the last conversation.
func (s *script) results() (out []string) {
	for _, t := range s.seen {
		if t.Role == "tool" {
			out = append(out, t.Text)
		}
	}
	return out
}

func call(name string, input map[string]any) providers.Turn {
	b, _ := json.Marshal(input)
	return providers.Turn{Role: "assistant", Calls: []providers.Call{{ID: "1", Name: name, Input: b}}}
}

func say(text string) providers.Turn { return providers.Turn{Role: "assistant", Text: text} }

const stand = "# Test: Stand\n\n**Kurz:** Skript rechnet\n"

// stage is a project with scripted models for the roles.
type stage struct {
	t      *testing.T
	client terminals.Client
	dir    string
	minds  map[Role]*script
	mu     sync.Mutex
	log    []string // kind and what matters about it
	given  map[Role]string
	allow  bool
	orders int
	runs   *Runs
}

func newStage(t *testing.T) *stage {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bubblewrap is not installed")
	}
	dir, err := os.MkdirTemp("", "ki")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	c := terminals.Client{Socket: filepath.Join(dir, "s.sock"), UID: uint32(os.Getuid())}
	go terminals.Serve(t.Context(), c.Socket, filepath.Join(dir, "p"), nil)
	for range 100 {
		if _, err := c.List(t.Context()); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := c.Project(t.Context(), "POST", "", terminals.ProjectRequest{Name: "Test", Who: "anna"}, nil); err != nil {
		t.Fatal(err)
	}
	return &stage{t: t, client: c, dir: dir, minds: map[Role]*script{}, given: map[Role]string{}, runs: NewRuns()}
}

// play runs one message to the end and returns the entries it has made.
func (s *stage) play(j Job) string {
	s.t.Helper()
	s.log = nil
	ended := make(chan struct{})
	ready := make(chan struct{})
	var run *Run
	j.User, j.Project, j.Client, j.Allowed = "anna", "test", s.client, func() bool { return true }
	j.Mind = func(r Role) (providers.Mind, Choice, error) {
		m := s.minds[r]
		if m == nil {
			return nil, Choice{}, nil
		}
		return m, Choice{Brain: "model:" + string(r), Name: "drehbuch"}, nil
	}
	j.Choices = func() []Choice {
		return []Choice{{Brain: "model:q", Name: "Qwen4-35B"}, {Brain: "source:1", Name: "Fern", External: true}}
	}
	j.Assign = func(r Role, brain string) error { s.given[r] = brain; return nil }
	j.NextOrder = func() int { s.orders++; return s.orders }
	j.Log = func(kind string, data map[string]any) {
		entry := kind
		for _, k := range []string{"order", "action", "state", "error"} {
			if v := data[k]; v != nil && v != "" {
				entry += ":" + fmt.Sprint(v)
			}
		}
		s.mu.Lock()
		s.log = append(s.log, entry)
		s.mu.Unlock()
		if kind == "ask" {
			go func() {
				<-ready
				if err := run.Answer(data["ask"].(string), s.allow); err != nil {
					s.t.Error(err)
				}
			}()
		}
		if kind == "end" {
			close(ended)
		}
	}
	run, err := s.runs.Start(j)
	if err != nil {
		s.t.Fatal(err)
	}
	close(ready)
	if _, err := s.runs.Start(j); err == nil {
		s.t.Error("two runs in one project")
	}
	select {
	case <-ended:
	case <-time.After(30 * time.Second):
		s.t.Fatal("does not end")
	}
	if s.runs.Active("anna", "test") != nil {
		s.t.Error("nobody works any more")
	}
	return strings.Join(s.log, " ")
}

func (s *stage) history() []projects.Change {
	var list []projects.Change
	if err := s.client.Project(s.t.Context(), "GET", "/test/timeline", terminals.ProjectRequest{}, &list); err != nil {
		s.t.Fatal(err)
	}
	return list
}

func TestOrderFromManagerToReviewer(t *testing.T) {
	s := newStage(t)
	os.WriteFile(filepath.Join(s.dir, "p/05_Projekte/test/Arbeit/vorher.txt"), []byte("von Hand"), 0o600)
	order := map[string]any{"title": "Skript", "goal": "Ein Skript rechnet 6 mal 7", "done": "bash a.sh zeigt 42"}
	manager := &script{answers: []providers.Turn{
		call("write_file", map[string]any{"path": "a.sh", "text": "selbst gebaut"}),
		call("run_command", map[string]any{"command": "echo x > neu.txt; echo netz", "network": true}),
		call("give_order", map[string]any{"title": "ohne Ziel"}),
		call("give_order", order),
		say("Das Skript zeigt 42, der Prüfer ist nicht zufrieden."),
	}}
	worker := &script{answers: []providers.Turn{
		call("write_file", map[string]any{"path": "a.sh", "text": "echo $((6*7))"}),
		call("run_command", map[string]any{"command": "bash a.sh"}),
		say("Fertig, ohne den Stand."),
		call("write_file", map[string]any{"path": "STAND.md", "text": stand}),
		say("Jetzt wirklich fertig."),
	}}
	reviewer := &script{answers: []providers.Turn{
		call("run_command", map[string]any{"command": "bash a.sh; rm a.sh"}),
		say("Sieht schlecht aus."),
		call("verdict", map[string]any{"passed": false, "report": "Kommentar fehlt"}),
	}}
	s.minds = map[Role]*script{Manager: manager, Worker: worker, Reviewer: reviewer}
	log := s.play(Job{Task: "Bau ein Skript\nmehr dazu", Past: []providers.Turn{{Role: "user", Text: "früher"}}})
	want := "tool order:1 tool:1 tool:1 text:1 remind:1 tool:1 text:1 tool:1 text:1 remind:1 check:1:failed result:1:rejected text end"
	if log != want {
		t.Errorf("entries:\n%s\nwant:\n%s", log, want)
	}
	for role, m := range s.minds {
		if first := m.seen[0]; !strings.Contains(first.Text, "# Test: Stand") || role != Reviewer && !strings.Contains(first.Text, "# Rolle: ") {
			t.Errorf("%s does not know the texts", role)
		}
	}
	if len(worker.seen) < 2 || strings.Contains(fmt.Sprint(worker.seen), "früher") || !strings.Contains(worker.seen[1].Text, "Fertig heißt: bash a.sh zeigt 42") {
		t.Errorf("a worker knows the order and not the conversation: %+v", worker.seen)
	}
	got := manager.results()
	if len(got) != 4 || !strings.Contains(got[0], "gib einen Auftrag") || !strings.Contains(got[1], "Read-only") || !strings.Contains(got[2], "goal und done") ||
		!strings.Contains(got[3], "Jetzt wirklich fertig.") || !strings.Contains(got[3], "nicht bestanden.\nKommentar fehlt") {
		t.Errorf("manager: %q", got)
	}
	if out := worker.results(); !strings.Contains(out[1], "42") {
		t.Errorf("worker: %q", out)
	}
	if out := reviewer.results(); !strings.Contains(out[0], "42") || !strings.Contains(out[0], "Read-only") {
		t.Errorf("reviewer: %q", out)
	}
	list := s.history()
	if len(list) < 2 || list[0].Summary != "Auftrag 1: Skript" || *list[0].Who != "anna" || *list[0].By != "Arbeiter (drehbuch)" {
		t.Errorf("history: %+v", list)
	}
}

func TestOrderWithoutStateIsOpen(t *testing.T) {
	s := newStage(t)
	s.minds[Worker] = &script{answers: []providers.Turn{
		call("write_file", map[string]any{"path": "STAND.md", "text": stand}),
		call("write_file", map[string]any{"path": "b.txt", "text": "danach"}), // the state is old again
	}}
	if log := s.play(Job{To: Worker, Task: "Leg b.txt an"}); !strings.HasSuffix(log, "remind:1 text:1 remind:1 text:1 result:1:open:not_closed end:not_closed") {
		t.Errorf("entries: %s", log)
	}
	if list := s.history(); list[0].Summary != "Auftrag 1: Leg b.txt an (nicht fertig)" {
		t.Errorf("history: %+v", list)
	}
}

// A command can change files as well. Then the state is old again.
func TestCommandAfterTheState(t *testing.T) {
	s := newStage(t)
	s.minds[Worker] = &script{answers: []providers.Turn{
		call("write_file", map[string]any{"path": "STAND.md", "text": stand}),
		call("run_command", map[string]any{"command": "ls"}), // only looks
		say("Fertig."),
	}}
	if log := s.play(Job{To: Worker, Task: "Schau nach"}); strings.Contains(log, "remind") {
		t.Errorf("looking changes nothing: %s", log)
	}
	s.minds[Worker] = &script{answers: []providers.Turn{
		call("write_file", map[string]any{"path": "STAND.md", "text": stand}),
		call("run_command", map[string]any{"command": "echo danach > c.txt"}),
		say("Fertig."),
		call("write_file", map[string]any{"path": "STAND.md", "text": stand + "c.txt ist da.\n"}),
	}}
	if log := s.play(Job{To: Worker, Task: "Leg c.txt an"}); !strings.Contains(log, "remind:2") || !strings.HasSuffix(log, "result:2:unchecked end") {
		t.Errorf("entries: %s", log)
	}
}

func TestAskForNetworkAndModel(t *testing.T) {
	s := newStage(t)
	s.minds[Worker] = &script{answers: []providers.Turn{
		call("run_command", map[string]any{"command": "echo netz", "network": true}),
		call("format_disk", map[string]any{}),
		call("write_file", map[string]any{"path": "STAND.md", "text": stand}),
	}}
	if log := s.play(Job{To: Worker, Task: "x"}); !strings.Contains(log, "tool:1 ask:1:network answer:1 tool:1") || !strings.HasSuffix(log, "result:1:unchecked end") {
		t.Errorf("entries: %s", log)
	}
	if got := s.minds[Worker].results(); !strings.Contains(got[0], "nicht erlaubt") || !strings.Contains(got[1], "gibt es nicht") {
		t.Errorf("%q", got)
	}
	change := func(role, model string) providers.Turn {
		return call("set_model", map[string]any{"role": role, "model": model})
	}
	s.minds[Manager] = &script{answers: []providers.Turn{change("arbeiter", "qwen4"), change("pruefer", "Fern"), change("pruefer", "gibt es nicht")}}
	if log := s.play(Job{Task: "Nimm Qwen4 für die Arbeiter"}); log != "assign ask:model answer text end" {
		t.Errorf("entries: %s", log)
	}
	if s.given[Worker] != "model:q" || s.given[Reviewer] != "" {
		t.Errorf("only the local model needs no question: %v", s.given)
	}
	s.allow = true
	s.minds[Manager].answers = []providers.Turn{change("pruefer", "Fern"), change("prüfer", "keiner")}
	s.play(Job{Task: "Und Fern als Prüfer"})
	if s.given[Reviewer] != Nobody {
		t.Errorf("%v", s.given)
	}
}

func TestProbeKnowsOnlyTheFile(t *testing.T) {
	s := newStage(t)
	s.minds[Manager] = &script{answers: []providers.Turn{say("## Was läuft?\nNichts.")}}
	if log := s.play(Job{Probe: true, Past: []providers.Turn{{Role: "user", Text: "früher"}}}); log != "probe end" {
		t.Errorf("entries: %s", log)
	}
	if len(s.minds[Manager].seen) != 2 {
		t.Errorf("%+v", s.minds[Manager].seen)
	}
	s.minds[Manager] = nil
	if log := s.play(Job{Task: "x"}); log != "end:not_loaded" {
		t.Errorf("entries: %s", log)
	}
}

func TestLongConversationFits(t *testing.T) {
	turns := []providers.Turn{{Role: "system", Text: "Regeln"}, {Role: "user", Text: "Auftrag"}}
	for range 10 {
		turns = append(turns, call("write_file", map[string]any{"path": "a", "text": strings.Repeat("x", 8000)}), providers.Turn{Role: "tool", ResultOf: "1", Text: strings.Repeat("y", 8000)})
	}
	got, size := fit(turns, maxTalk), 0
	for _, turn := range got {
		size += sizeOf(turn)
		if turn.Role == "assistant" && !json.Valid(turn.Calls[0].Input) {
			t.Error("a call must stay readable")
		}
	}
	if size > maxTalk || len(got) != len(turns) || got[1].Text != "Auftrag" || got[len(got)-1].Text != turns[len(turns)-1].Text || len(turns[3].Text) != 8000 {
		t.Errorf("size %d", size)
	}
}

func TestConversationFitsTheModel(t *testing.T) {
	turns := []providers.Turn{{Role: "system", Text: "Regeln"}, {Role: "user", Text: "Auftrag"}}
	// Even the newest result alone is longer than the memory of the model.
	for _, n := range []int{9000, 30000, 30000} {
		turns = append(turns, call("write_file", map[string]any{"path": "a", "text": strings.Repeat("ü", 4000)}), providers.Turn{Role: "tool", ResultOf: "1", Text: "Anfang " + strings.Repeat("ä", n/2) + " Ende"})
	}
	tools := []providers.Tool{{Name: "read_file", Schema: map[string]any{"type": "object"}}}
	for _, room := range []int{8192, 16384, 32768} {
		most := limit(&script{room: room}, tools)
		if most > room*2 || most > maxTalk {
			t.Errorf("%d tokens: %d characters leave no room for the answer", room, most)
		}
		got, size := fit(turns, most), 0
		for _, turn := range got {
			size += sizeOf(turn)
			if !utf8.ValidString(turn.Text) {
				t.Error("cut inside of a letter")
			}
		}
		last := got[len(got)-1].Text
		if size > most || got[0].Text != "Regeln" || got[1].Text != "Auftrag" || !strings.HasPrefix(last, "Anfang") || !strings.HasSuffix(last, "Ende") {
			t.Errorf("%d tokens: %d of %d characters", room, size, most)
		}
	}
	if limit(&script{}, tools) != maxTalk {
		t.Error("an external model has room enough")
	}
}

func TestNetworkCommandIsSeenCompletely(t *testing.T) {
	s := newStage(t)
	s.allow = true
	long := "echo " + strings.Repeat("x", maxShown) + " && curl http://192.168.1.50"
	s.minds[Worker] = &script{answers: []providers.Turn{call("run_command", map[string]any{"command": long, "network": true})}}
	log := s.play(Job{To: Worker, Task: "x"})
	if strings.Contains(log, "ask") {
		t.Errorf("nobody can allow what they do not see: %s", log)
	}
	if r := s.minds[Worker].results(); len(r) == 0 || !strings.Contains(r[0], "Teile ihn auf") {
		t.Errorf("%v", r)
	}
}

func TestSmallModelIsNotFlooded(t *testing.T) {
	s := newStage(t)
	past := []providers.Turn{}
	for range 10 {
		past = append(past, providers.Turn{Role: "user", Text: strings.Repeat("Frage ", 500)}, say(strings.Repeat("Antwort ", 500)))
	}
	s.minds[Manager] = &script{room: 8192}
	s.play(Job{Task: "Und jetzt?", Past: past})
	size := 0
	for _, turn := range s.minds[Manager].seen {
		size += sizeOf(turn)
	}
	if size == 0 || size > 8192*2 {
		t.Errorf("%d characters for 8192 tokens", size)
	}
}

type brokenMind struct{}

func (brokenMind) Next(context.Context, []providers.Turn, []providers.Tool) (providers.Turn, error) {
	panic("a mistake in the program")
}

func TestACrashOnlyEndsTheRun(t *testing.T) {
	s := newStage(t)
	ended := make(chan any, 1)
	run, err := s.runs.Start(Job{User: "anna", Project: "test", Client: s.client, Task: "x", To: Worker, Allowed: func() bool { return true },
		Mind: func(Role) (providers.Mind, Choice, error) {
			return brokenMind{}, Choice{Brain: "model:x", Name: "x"}, nil
		},
		Choices: func() []Choice { return nil }, Assign: func(Role, string) error { return nil }, NextOrder: func() int { return 1 },
		Log: func(kind string, data map[string]any) {
			if kind == "end" {
				ended <- data["error"]
			}
		}})
	if err != nil {
		t.Fatal(err)
	}
	if reason := <-ended; reason != "crashed" || run.working() {
		t.Error(reason, "the project has to be free again")
	}
}
