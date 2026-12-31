// Package core holds what simulation and real hardware have in common: the
// state the UI shows and the actions it can trigger. See docs/SCHNITTSTELLE.md.
package core

import (
	"context"
	"errors"
	"net/http"

	"kiserver/internal/engines"
	"kiserver/internal/events"
	"kiserver/internal/hardware"
)

// Errors that the UI translates by their text.
var (
	ErrNotFound      = errors.New("not_found")
	ErrDoesNotFit    = errors.New("does_not_fit")
	ErrNeedsConfirm  = errors.New("needs_confirm")
	ErrBusy          = errors.New("busy")
	ErrWorking       = errors.New("agent_working") // an agent is still at it
	ErrNotLoaded     = errors.New("not_loaded")
	ErrAlreadyLoaded = errors.New("already_loaded")
	ErrEngine        = errors.New("engine_failed")
	ErrCardLost      = errors.New("card_lost")     // a dead card blocks the driver for all
	ErrModel         = errors.New("model_failed")  // the engine works, but not with this file
	ErrCards         = errors.New("cards_failed")  // loaded, but computing goes wrong
	ErrNetCard       = errors.New("net_card_gone") // a card of another computer does not answer any more
	ErrFan           = errors.New("fan_fixed")     // the fans of this card cannot be set
	ErrStalled       = errors.New("load_stalled")  // loading went no further for a long time
	ErrPorts         = errors.New("card_ports")    // the engine has no place for one more card of another computer
	ErrNotYours      = errors.New("not_yours")     // somebody else has started it
	ErrAnswering     = errors.New("answering")     // the conversation still gets an answer
	ErrBadRequest    = errors.New("bad_request")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrForbidden     = errors.New("forbidden")
	ErrNoSpace       = errors.New("no_space")
	ErrUnreachable   = errors.New("unreachable")
	ErrNameTaken     = errors.New("name_taken")
	ErrNoSandbox     = errors.New("no_sandbox") // bubblewrap is missing
	ErrPower         = errors.New("power_refused")
	ErrTooLong       = errors.New("too_long")       // the conversation does not fit into the model
	ErrCutOff        = errors.New("cut_off")        // the answer ended because there was no room left
	ErrLocalOnly     = errors.New("local_only")     // the project may not leave this computer
	ErrAccount       = errors.New("account_failed") // the Linux account could not be made
	ErrModuleOff     = errors.New("module_off")     // an admin has switched this function off
	ErrNoAccount     = errors.New("no_account")     // person has no Linux account yet
	ErrNoCard        = errors.New("no_free_card")   // no card has room for a module
	ErrNoMemory      = errors.New("no_memory")      // the system memory has no room for a module
)

// Loaded is a model in memory. TokensPerSecond is nil while it is idle.
type Loaded struct {
	engines.Placement
	TokensPerSecond *float64 `json:"tokensPerSecond"`
	// Working is also true while it reads and nothing is written yet.
	Working bool  `json:"working"`
	By      int64 `json:"-"` // who has loaded it
	// Wires are the connections of the engine to each card of another computer.
	Wires map[string][]int64 `json:"-"`
}

// Who asks for something. What somebody has started, only they and admins stop.
type Who struct {
	ID    int64
	Admin bool
}

// May says whether something that by has started may be stopped.
func (w Who) May(by int64) bool { return w.Admin || w.ID == by }

// Painter is the model for pictures, which is there but not on a card.
type Painter struct {
	Name    string   `json:"name"`
	NeedMiB int64    `json:"needMiB"` // on one card
	Cards   []string `json:"cards"`   // which it would take now, none: no room
	// Reserved is the card that is kept for pictures, empty: any that is free.
	Reserved string `json:"reserved"`
	// Blockers are loaded models of which one has to go to make room.
	Blockers []string `json:"blockers"`
}

// Paint is the picture that is being painted. Its model only stays on the cards
// for that long, so it is not one of the loaded ones.
type Paint struct {
	Name   string          `json:"name"`
	Step   int             `json:"step"` // 0 while it reads the description
	Steps  int             `json:"steps"`
	Shares []engines.Share `json:"shares"`
}

// Job is a long task with progress.
type Job struct {
	ID      int             `json:"id"`
	Kind    string          `json:"kind"` // load, download, benchmark
	ModelID string          `json:"modelId"`
	Title   string          `json:"title"`
	Done    int64           `json:"done"`
	Total   int64           `json:"total"` // 0 when unknown
	Unit    string          `json:"unit"`
	Shares  []engines.Share `json:"shares"`
	Error   string          `json:"error"`
	By      int64           `json:"-"` // who has started it
}

// NetMachine is another computer in the home network that lends its cards.
type NetMachine struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Address string   `json:"address"`
	Online  bool     `json:"online"`
	Cards   []string `json:"cards"`  // names
	Sealed  bool     `json:"sealed"` // its code cannot be read here any more, it has to be entered again
}

// State is everything the overview needs.
type State struct {
	Source    string           `json:"source"` // simulation or real
	Scenario  string           `json:"scenario"`
	Scenarios []string         `json:"scenarios"`
	Machine   hardware.Machine `json:"machine"`
	Models    []engines.Model  `json:"models"`
	Loaded    []Loaded         `json:"loaded"`
	Jobs      []Job            `json:"jobs"`
	Plans     []engines.Plan   `json:"plans"`
	Painting  []string         `json:"painting"` // cards that paint a picture
	Paint     *Paint           `json:"paint"`    // what they paint, nil: nothing
	Painter   *Painter         `json:"painter"`  // nil: nothing is set up for pictures
	Net       []NetMachine     `json:"net"`      // computers whose cards compute here
}

// AllPlans computes a plan for every model and every start card, so that the
// UI can show the result while dragging without asking again. The memory of a
// model that is being loaded counts from the first moment: the cards only fill
// slowly, but the place is taken.
func AllPlans(models []engines.Model, m hardware.Machine, loaded []Loaded, jobs []Job) []engines.Plan {
	starts := []string{""}
	for _, c := range m.Cards {
		starts = append(starts, c.ID)
	}
	plans := []engines.Plan{}
	for _, model := range models {
		running := Placements(loaded)
		for _, j := range jobs {
			if j.Kind == "load" && j.Error == "" && j.ModelID != model.ID {
				p := engines.Placement{ModelID: j.ModelID, Shares: j.Shares}
				for _, x := range models {
					if x.ID == j.ModelID {
						p.RAMMiB = x.RAMMiB
					}
				}
				running = append(running, p)
			}
		}
		for _, start := range starts {
			plans = append(plans, engines.MakePlan(model, m, running, start))
		}
	}
	return plans
}

// Placements extracts the memory use of loaded models.
func Placements(loaded []Loaded) []engines.Placement {
	out := []engines.Placement{}
	for _, l := range loaded {
		out = append(out, l.Placement)
	}
	return out
}

// Backend is a machine with models, simulated or real.
type Backend interface {
	Events() *events.Hub
	JSON() []byte // the complete State
	Load(modelID, startCard string, confirm bool, who Who) error
	Unload(modelID string, who Who) error
	Ask(modelID string) error
	CancelJob(id int, who Who) error
	Run(ctx context.Context) // returns when ctx ends
}

// Guest is a module that needs a card and system memory for a while. Models go
// first: a guest that has nothing to do makes room as soon as one is loaded.
type Guest struct {
	Name            string
	VRAMMiB, RAMMiB int64
	// Busy says whether somebody uses it right now. It must not wait for anything.
	Busy func() bool
	// Leave ends the guest and returns when its memory is free.
	Leave func()
}

// Lender finds room for one guest. It never unloads a model for it.
type Lender interface {
	// Lend promises a card, as the engine names it, until GiveBack.
	Lend(g Guest) (device string, err error)
	GiveBack()
}

// Message is one part of a conversation.
type Message struct {
	Role string `json:"role"`
	Text string `json:"content"`
}

// Chatter answers messages with a loaded model. Requests wait in a queue; place
// reports the position. out receives pieces of kind "thinking" or "text".
type Chatter interface {
	Chat(ctx context.Context, modelID string, messages []Message, agent bool, place func(int), out func(kind, text string)) (tokensPerSecond float64, err error)
}

// SearchHit is a model repository at Hugging Face.
type SearchHit struct {
	Repo      string `json:"repo"`
	Downloads int64  `json:"downloads"`
	License   string `json:"license"`
}

// RemoteFile is a model file that can be downloaded, with the traffic light.
type RemoteFile struct {
	File     string          `json:"file"`
	SizeMiB  int64           `json:"sizeMiB"`
	TableMiB int64           `json:"tableMiB"` // part of it that lies in the system memory
	Verdict  engines.Verdict `json:"verdict"`
	Reason   string          `json:"reason"`
}

// Library manages the model files of a real machine.
type Library interface {
	Search(ctx context.Context, query string) ([]SearchHit, error)
	Files(ctx context.Context, repo string) ([]RemoteFile, error)
	Download(repo, file string, who Who) (jobID int, err error)
	Delete(modelID string) error
	Benchmark(modelID string, who Who) (jobID int, err error)
}

// Converser lets a person talk with a loaded model in OpenAI form. The caller
// must close the body.
type Converser interface {
	Converse(ctx context.Context, modelID string, body map[string]any, place func(int)) (*http.Response, error)
	Room(modelID string) int
}

// Completer passes requests in OpenAI form to a loaded model. The caller must
// close the body, only then the next request in the queue begins.
type Completer interface {
	Complete(ctx context.Context, modelID string, body map[string]any) (*http.Response, error)
}
