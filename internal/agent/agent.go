// Package agent lets language models work on a project step by step. It runs in
// the server, because the keys of providers are there. What a model wants to do
// is carried out in the closed box of the person's service.
//
// A project has a manager who talks with the person. The manager gives orders to
// a worker, and a reviewer may look at the result. Each of them only knows the
// texts of the project, so that every one can be replaced at any time.
package agent

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/projects"
	"kiserver/internal/providers"
	"kiserver/internal/terminals"
)

const (
	maxSteps   = 60
	maxTime    = 3 * time.Hour
	askTime    = 30 * time.Minute
	maxRunning = 4
	maxOrders  = 6 // for one message of the person
	maxReminds = 2
	maxResult  = 30_000 // characters of one result
	maxTalk    = 70_000 // characters of all turns, about 24,000 tokens
	maxShown   = 2000   // characters of an entry in the conversation
)

// Job is one message of the person and everything that is needed to answer it.
type Job struct {
	User, Project, Task string
	To                  Role             // Manager, or Worker for a direct order
	Probe               bool             // only questions: does the file say enough for a new manager?
	Past                []providers.Turn // the conversation so far
	Client              terminals.Client
	Allowed             func() bool // asked regularly: a removed right stops the work

	// Mind says who thinks for a role right now. It is asked before every step,
	// so that a change counts at once. A nil Mind: nobody has this role.
	Mind func(Role) (providers.Mind, Choice, error)
	// Choices are the models that may be used in this project.
	Choices func() []Choice
	// Assign gives a role another model.
	Assign func(role Role, brain string) error
	// NextOrder is the number for a new order.
	NextOrder func() int
	// Log keeps an entry of the conversation and shows it to the person.
	Log func(kind string, data map[string]any)
}

// Run is one piece of work.
type Run struct {
	id     string
	job    Job
	cancel context.CancelFunc
	done   chan struct{} // closed at the end
	orders int
	mu     sync.Mutex
	asks   map[string]chan bool
}

// Runs are all pieces of work of this server.
type Runs struct {
	mu   sync.Mutex
	list []*Run
}

// NewRuns is empty at first.
func NewRuns() *Runs { return &Runs{} }

func (x *Run) working() bool {
	select {
	case <-x.done:
		return false
	default:
		return true
	}
}

// Start begins to work in the background, one run per project.
func (r *Runs) Start(j Job) (*Run, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var working []*Run
	for _, x := range r.list {
		if x.working() {
			working = append(working, x)
			if x.job.User == j.User && x.job.Project == j.Project {
				return nil, core.ErrWorking
			}
		}
	}
	if r.list = working; len(working) >= maxRunning {
		return nil, core.ErrWorking
	}
	ctx, cancel := context.WithTimeout(context.Background(), maxTime)
	x := &Run{id: strings.ToLower(rand.Text()), job: j, cancel: cancel, done: make(chan struct{}), asks: map[string]chan bool{}}
	r.list = append(r.list, x)
	go x.work(ctx)
	go func() {
		defer cancel() // also after a crash: without an answer nobody is allowed
		defer crash.Catch("agent", nil)
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
				if !j.Allowed() {
					cancel()
				}
			}
		}
	}()
	return x, nil
}

// Active returns the run that is working on a project of the user, nil if there is none.
func (r *Runs) Active(user, project string) *Run {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, x := range r.list {
		if x.job.User == user && x.job.Project == project && x.working() {
			return x
		}
	}
	return nil
}

// ID names the run, "" without one.
func (x *Run) ID() string {
	if x == nil {
		return ""
	}
	return x.id
}

// Waiting says whether the run needs an answer of the person.
func (x *Run) Waiting() bool {
	if x == nil {
		return false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return len(x.asks) > 0
}

// Stop ends the work; what is already written stays and is recorded.
func (x *Run) Stop() { x.cancel() }

// Done is closed when the work has ended.
func (x *Run) Done() <-chan struct{} { return x.done }

// Answer allows or refuses a question of an agent.
func (x *Run) Answer(id string, allow bool) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	ch := x.asks[id]
	if ch == nil {
		return core.ErrNotFound
	}
	delete(x.asks, id)
	ch <- allow // has room for one answer
	return nil
}

// ask waits for the person. A yes is for exactly this one action.
func (x *Run) ask(ctx context.Context, at place, action, target string) bool {
	id := strings.ToLower(rand.Text()[:10])
	ch := make(chan bool, 1)
	x.mu.Lock()
	x.asks[id] = ch
	x.mu.Unlock()
	x.log("ask", at, map[string]any{"ask": id, "action": action, "target": shown(target)})
	allow, late := false, false // no answer means no
	select {
	case allow = <-ch:
	case <-ctx.Done():
		late = true
	case <-time.After(askTime):
		late = true
	}
	x.mu.Lock()
	delete(x.asks, id)
	x.mu.Unlock()
	x.log("answer", at, map[string]any{"ask": id, "allow": allow, "late": late})
	return allow
}

// place says who does something, and for which order (0: none).
type place struct {
	role  Role
	who   Choice
	order int
}

func (x *Run) log(kind string, at place, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	data["role"], data["by"], data["brain"] = at.role, at.who.Name, at.who.Brain
	if at.order > 0 {
		data["order"] = at.order
	}
	x.job.Log(kind, data)
}

// record keeps all changes as one step of the history, also after stop or
// failure, and then not with the ended context.
func (x *Run) record(summary, who, by string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var out struct{ Text string }
	err := x.job.Client.Project(ctx, "POST", terminals.Part(x.job.Project)+"/commit", terminals.ProjectRequest{Summary: summary, Who: who, By: by}, &out)
	return out.Text, err
}

func (x *Run) work(ctx context.Context) {
	defer crash.Catch("agent", nil)
	defer x.cancel()
	err := x.carryOut(ctx)
	end := map[string]any{"error": ""}
	if ctx.Err() != nil {
		end["error"] = "stopped"
	} else if err != nil {
		end["error"] = key(err)
	}
	close(x.done) // first, so that the page sees the project free again
	x.job.Log("end", end)
}

func (x *Run) carryOut(ctx context.Context) (err error) {
	defer crash.Catch("agent", &err)
	// What was there before does not belong to the agents.
	if _, err := x.record("Änderungen ohne bekannte Herkunft", "", ""); err != nil {
		return err
	}
	switch {
	case x.job.Probe:
		return x.probe(ctx)
	case x.job.To == Worker:
		_, err := x.order(ctx, Order{Title: first(x.job.Task), Goal: x.job.Task})
		return err
	}
	return x.manage(ctx)
}

// context returns the texts that every agent is given.
func (x *Run) context(ctx context.Context, r Role) (string, error) {
	var known struct{ Text string }
	err := x.job.Client.Project(ctx, "GET", terminals.Part(x.job.Project)+"/context?role="+r.file(), terminals.ProjectRequest{}, &known)
	return known.Text, err
}

// finished ends a conversation although the model could go on. It is no trouble.
type finished struct{}

func (finished) Error() string { return "" }

// think lets a model work until it has nothing more to do. do carries out a
// wish; unfinished says what is still missing at the end, "" for nothing.
func (x *Run) think(ctx context.Context, role Role, order int, turns []providers.Turn, tools []providers.Tool, do func(at place, c providers.Call) (string, error), unfinished func() string) (string, place, error) {
	text, at := "", place{role: role, order: order}
	reminds := 0
	for range maxSteps {
		mind, who, err := x.job.Mind(role)
		if err == nil && mind == nil {
			err = core.ErrNotLoaded
		}
		if err != nil {
			return text, at, err
		}
		at.who = who
		answer, err := mind.Next(ctx, fit(turns, limit(mind, tools)), tools)
		if err != nil {
			return text, at, err
		}
		if answer.Text = strings.TrimSpace(answer.Text); answer.Text != "" {
			text = answer.Text
			x.log("text", at, map[string]any{"text": text})
		}
		if len(answer.Calls) == 0 {
			missing := unfinished()
			if missing == "" {
				return text, at, nil
			}
			if reminds++; reminds > maxReminds {
				return text, at, errOpen
			}
			x.log("remind", at, nil)
			turns = append(turns, answer, providers.Turn{Role: "user", Text: missing})
			continue
		}
		turns = append(turns, answer)
		for _, c := range answer.Calls {
			result, err := do(at, c)
			if errors.Is(err, finished{}) {
				return text, at, nil
			}
			if err != nil {
				return text, at, err
			}
			turns = append(turns, providers.Turn{Role: "tool", ResultOf: c.ID, Text: result})
		}
	}
	return text, at, errSteps
}

const badInput = "Fehler: Die Angaben sind kein gültiges JSON."

// tool carries out work with files and commands. Without build, nothing in the
// folder of the work can be changed.
func (x *Run) tool(ctx context.Context, at place, c providers.Call, build bool) (string, error) {
	call := projects.ToolCall{}
	if err := json.Unmarshal(c.Input, &call); err != nil {
		return badInput, nil
	}
	call.Name, call.ReadOnly = c.Name, !build
	x.log("tool", at, map[string]any{"name": c.Name, "input": shown(cmp.Or(call.Path, call.Command))})
	// The model only asks for the network. Whether it gets it, a person decides.
	if call.Network && c.Name == "run_command" {
		// Nobody can allow what they do not see completely.
		if len([]rune(call.Command)) > maxShown {
			return fmt.Sprintf("Fehler: Ein Befehl mit Netz darf höchstens %d Zeichen haben, sonst kann ihn die Person nicht ganz lesen. Teile ihn auf.", maxShown), nil
		}
		if call.Network = x.ask(ctx, at, "network", call.Command); !call.Network {
			return "Das wurde nicht erlaubt.", ctx.Err()
		}
	}
	var out struct{ Text string }
	err := x.job.Client.Project(ctx, "POST", terminals.Part(x.job.Project)+"/tool", terminals.ProjectRequest{Tool: call}, &out)
	if err != nil && key(err) == core.ErrBadRequest.Error() {
		return "Fehler: Dieses Werkzeug gibt es nicht.", nil
	}
	if r := []rune(out.Text); len(r) > maxResult {
		out.Text = string(r[:maxResult]) + fmt.Sprintf("\n[nach %d Zeichen gekürzt. Schreib so eine Datei nie ganz neu, ändere sie mit einem Befehl.]", maxResult)
	}
	return out.Text, err
}

// shown keeps entries of the conversation short.
func shown(s string) string {
	if r := []rune(s); len(r) > maxShown {
		return string(r[:maxShown]) + "…"
	}
	return s
}

// limit is how many characters a model can be given. A local one says how long
// its conversation may be. Two characters per token are a third less than usual
// in German, that third is for the answer.
func limit(mind providers.Mind, tools []providers.Tool) int {
	local, ok := mind.(interface{ Room() int })
	if !ok || local.Room() <= 0 {
		return maxTalk
	}
	list, _ := json.Marshal(tools) // the schemas are plain maps
	return min(maxTalk, max(local.Room()*2-len(list), 4000))
}

// fit leaves out old results when a conversation gets too long for the memory
// of a model. The files are still there and can be read again. When that is not
// enough, the recent results are cut too, the newest one last.
func fit(turns []providers.Turn, limit int) []providers.Turn {
	size := 0
	for _, t := range turns {
		size += sizeOf(t)
	}
	if size <= limit {
		return turns
	}
	out := append([]providers.Turn{}, turns...)
	const recent = 6 // these are what the model is working with
	for i := range out[:max(0, len(out)-recent)] {
		if size <= limit {
			return out
		}
		before := sizeOf(out[i])
		if out[i].Role == "tool" && len(out[i].Text) > 200 {
			out[i].Text = "[ältere Ausgabe weggelassen, bei Bedarf noch einmal lesen]"
		}
		out[i].Calls = withoutTexts(out[i].Calls)
		size += sizeOf(out[i]) - before
	}
	for i := max(0, len(out)-recent); i < len(out) && size > limit; i++ {
		before := sizeOf(out[i])
		if out[i].Role == "tool" {
			out[i].Text = middle(out[i].Text, before-(size-limit))
		} else {
			out[i].Calls = withoutTexts(out[i].Calls)
		}
		size += sizeOf(out[i]) - before
	}
	// What is left are long messages of the conversation itself. The rules at the
	// beginning and the newest message stay as they are.
	for i := 1; i < len(out)-1 && size > limit; i++ {
		before := sizeOf(out[i])
		out[i].Text = middle(out[i].Text, before-(size-limit))
		size += sizeOf(out[i]) - before
	}
	const gone = "[älterer Teil des Gesprächs weggelassen]"
	for i := 1; i < len(out)-1 && size > limit; i++ {
		if len(out[i].Text) > len(gone) {
			size += len(gone) - len(out[i].Text)
			out[i].Text = gone
		}
	}
	return out
}

// withoutTexts leaves out what was written into files, it can be read there.
func withoutTexts(calls []providers.Call) []providers.Call {
	if len(calls) == 0 {
		return calls
	}
	calls = append([]providers.Call{}, calls...)
	for k, c := range calls {
		var in map[string]any
		if len(c.Input) > 1000 && json.Unmarshal(c.Input, &in) == nil && in["text"] != nil {
			in["text"] = "[hier weggelassen, steht in der Datei]"
			calls[k].Input, _ = json.Marshal(in) // came from JSON
		}
	}
	return calls
}

const cutNote = "\n[Mitte weggelassen, weil der Platz nicht reicht. Lies bei Bedarf nur einen Teil.]\n"

// middle leaves out the middle of a text, so that about size bytes remain, but
// never less than 1000: beginning and end say most.
func middle(s string, size int) string {
	size = max(size-len(cutNote), 1000)
	if len(s) <= size+len(cutNote) {
		return s
	}
	return strings.ToValidUTF8(s[:size/2], "") + cutNote + strings.ToValidUTF8(s[len(s)-size/2:], "")
}

func sizeOf(t providers.Turn) int {
	n := len(t.Text)
	for _, c := range t.Calls {
		n += len(c.Input)
	}
	return n
}
