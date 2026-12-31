package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"kiserver/internal/projects"
	"kiserver/internal/providers"
	"kiserver/internal/terminals"
)

// Order is what a worker should do, in the form of 06_Vorlagen/AUFTRAG.md.
type Order struct {
	Title string `json:"title"`
	Goal  string `json:"goal"`
	Why   string `json:"why"`
	Known string `json:"known"`
	Leave string `json:"leave"`
	Done  string `json:"done"`
}

func (o Order) String() string {
	var b strings.Builder
	for _, f := range [][2]string{{"Auftrag", o.Title}, {"Ziel", o.Goal}, {"Warum", o.Why}, {"Schon bekannt oder ausgeschlossen", o.Known}, {"Nicht anfassen", o.Leave}, {"Fertig heißt", o.Done}} {
		if f[1] != "" {
			fmt.Fprintf(&b, "%s: %s\n", f[0], f[1])
		}
	}
	return b.String()
}

func nothing() string { return "" }

// manage answers the person as the manager of the project.
func (x *Run) manage(ctx context.Context) error {
	known, err := x.context(ctx, Manager)
	if err != nil {
		return err
	}
	var models []string
	for _, c := range x.job.Choices() {
		name := c.Name
		if c.External {
			name += " (extern)"
		}
		models = append(models, name)
	}
	turns := []providers.Turn{{Role: "system", Text: managerRules + "Modelle für set_model: " + cmp.Or(strings.Join(models, ", "), "keine") + "\n" + known}}
	turns = append(turns, x.job.Past...)
	turns = append(turns, providers.Turn{Role: "user", Text: x.job.Task})
	_, at, err := x.think(ctx, Manager, 0, turns, managerTools, func(at place, c providers.Call) (string, error) {
		switch c.Name {
		case "give_order":
			var o Order
			if json.Unmarshal(c.Input, &o) != nil {
				return badInput, nil
			}
			if o.Goal == "" || o.Done == "" {
				return "Fehler: Zu einem Auftrag gehören goal und done.", nil
			}
			if x.orders++; x.orders > maxOrders {
				return "Fehler: Das waren genug Aufträge auf einmal. Berichte der Person und frag, wie es weitergeht.", nil
			}
			// What the manager has written before belongs to the manager.
			if _, err := x.record(first(x.job.Task), x.job.User, by(at)); err != nil {
				return "", err
			}
			o.Title = first(cmp.Or(o.Title, o.Goal))
			return x.order(ctx, o)
		case "set_model":
			return x.setModel(ctx, at, c)
		case "write_file":
			var f struct{ Path string }
			if json.Unmarshal(c.Input, &f) != nil {
				return badInput, nil
			}
			if p := path.Clean(f.Path); p != "STAND.md" && p != "ENTSCHEIDUNGEN.md" {
				return "Fehler: Du schreibst nur STAND.md und ENTSCHEIDUNGEN.md. Für alles andere gib einen Auftrag.", nil
			}
		case "run_command":
			// Whoever only looks needs no network, so nobody has to be asked.
			c.Input = withoutNetwork(c.Input)
		}
		return x.tool(ctx, at, c, false)
	}, nothing)
	if _, e := x.record(first(x.job.Task), x.job.User, by(at)); e != nil {
		err = cmp.Or(err, e)
	}
	return err
}

func by(at place) string { return at.role.spoken() + " (" + cmp.Or(at.who.Name, "?") + ")" }

func withoutNetwork(input json.RawMessage) json.RawMessage {
	var in map[string]any
	if json.Unmarshal(input, &in) != nil {
		return input // the tool will say what is wrong
	}
	delete(in, "network")
	out, _ := json.Marshal(in) // came from JSON
	return out
}

// order lets a worker do something and returns the report for the manager. An
// error is only returned when the whole run has to end.
func (x *Run) order(ctx context.Context, o Order) (string, error) {
	n := x.job.NextOrder()
	mind, who, err := x.job.Mind(Worker)
	x.log("order", place{Worker, who, n}, map[string]any{"title": o.Title, "goal": o.Goal, "why": o.Why, "known": o.Known, "leave": o.Leave, "done": o.Done})
	finish := func(at place, state string, err error) (string, error) {
		data := map[string]any{"state": state, "title": o.Title, "error": ""}
		if err != nil {
			data["error"] = key(err)
		}
		x.log("result", at, data)
		if x.job.To == Worker && state != "done" {
			return "", err
		}
		return fmt.Sprintf("Auftrag %d ist nicht fertig geworden: %s. Sag der Person offen, was fehlt.", n, data["error"]), ctx.Err()
	}
	if err == nil && mind == nil {
		err = errNobody
	}
	if err != nil {
		return finish(place{Worker, who, n}, "failed", err)
	}
	known, err := x.context(ctx, Worker)
	if err != nil {
		return "", err
	}
	// Finished is what the server sees, not what the model says: the state has
	// to be written after the last change of the work.
	kept, trace := false, ""
	turns := []providers.Turn{{Role: "system", Text: workerRules + known}, {Role: "user", Text: o.String()}}
	report, at, err := x.think(ctx, Worker, n, turns, workerTools, func(at place, c providers.Call) (string, error) {
		result, err := x.tool(ctx, at, c, true)
		if file, ok := strings.CutPrefix(result, "Geschrieben: "); ok && c.Name == "write_file" && file != "ENTSCHEIDUNGEN.md" {
			if kept = file == "STAND.md"; kept {
				trace = x.trace(ctx)
			}
		} else if c.Name == "run_command" && kept && x.trace(ctx) != trace {
			kept = false // a command has changed files after the state was written
		}
		return result, err
	}, func() string {
		if kept {
			return ""
		}
		return "Der Auftrag ist noch nicht abgeschlossen: STAND.md beschreibt deine letzte Änderung nicht. Schreib STAND.md mit write_file neu, auch die Zeile Kurz, und berichte dann noch einmal."
	})
	summary := fmt.Sprintf("Auftrag %d: %s", n, o.Title)
	if err != nil {
		summary += " (nicht fertig)"
	}
	rev, e := x.record(summary, x.job.User, by(at))
	if e != nil {
		return "", e
	}
	if err != nil {
		state := "failed"
		if ctx.Err() != nil {
			state, err = "stopped", ctx.Err()
		} else if err == errOpen {
			state = "open"
		}
		return finish(at, state, err)
	}
	answer := fmt.Sprintf("Auftrag %d ist abgeschlossen. Bericht des Arbeiters, noch nicht von dir geprüft:\n%s", n, cmp.Or(report, "(kein Bericht)"))
	if rev == "" {
		answer += "\nDer Server hat keine Änderung an Dateien gefunden."
	}
	checked, state, err := x.review(ctx, n, o, report)
	if err != nil {
		return "", err
	}
	x.log("result", at, map[string]any{"state": state, "title": o.Title, "error": ""})
	return answer + "\n" + checked, nil
}

// trace describes the files of the work. Without an answer it is always the same,
// then only what was written with write_file counts.
func (x *Run) trace(ctx context.Context) string {
	var out struct{ Text string }
	if err := x.job.Client.Project(ctx, "POST", terminals.Part(x.job.Project)+"/tool", terminals.ProjectRequest{Tool: projects.ToolCall{Name: projects.Trace}}, &out); err != nil {
		return ""
	}
	return out.Text
}

// The end of an order: accepted by a reviewer, done without anybody having
// looked at it, or done and not good enough.
const (
	accepted  = "done"
	unchecked = "unchecked"
	rejected  = "rejected"
)

// review lets somebody else look at the result, if the project has a reviewer.
func (x *Run) review(ctx context.Context, n int, o Order, report string) (text, state string, err error) {
	mind, who, err := x.job.Mind(Reviewer)
	if err != nil {
		x.log("check", place{Reviewer, who, n}, map[string]any{"state": "missing", "error": key(err)})
		return "Der Prüfer war nicht bereit, das Ergebnis ist ungeprüft.", unchecked, nil
	}
	if mind == nil {
		return "Einen Prüfer gibt es nicht. Prüf das Ergebnis selbst.", unchecked, nil
	}
	known, err := x.context(ctx, Reviewer)
	if err != nil {
		return "", "", err
	}
	var found struct {
		Passed *bool
		Report string
	}
	turns := []providers.Turn{{Role: "system", Text: reviewerRules + known}, {Role: "user", Text: o.String() + "\nBericht des Arbeiters, bitte selbst nachprüfen:\n" + report}}
	_, at, err := x.think(ctx, Reviewer, n, turns, reviewerTools, func(at place, c providers.Call) (string, error) {
		switch c.Name {
		case "verdict":
			if json.Unmarshal(c.Input, &found) != nil || found.Passed == nil {
				found.Passed = nil
				return "Fehler: passed muss true oder false sein.", nil
			}
			return "", finished{}
		case "write_file":
			return "Fehler: Der Prüfer ändert nichts.", nil
		case "run_command":
			c.Input = withoutNetwork(c.Input)
		}
		return x.tool(ctx, at, c, false)
	}, func() string {
		return "Schließ die Prüfung mit dem Werkzeug verdict ab."
	})
	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	if err != nil || found.Passed == nil {
		x.log("check", at, map[string]any{"state": "missing", "error": key(cmp.Or(err, errOpen))})
		return "Die Prüfung kam zu keinem Urteil, das Ergebnis ist ungeprüft.", unchecked, nil
	}
	verdict, word := "passed", "bestanden"
	state = accepted
	if !*found.Passed {
		verdict, word, state = "failed", "nicht bestanden", rejected
	}
	x.log("check", at, map[string]any{"state": verdict, "text": found.Report, "error": ""})
	return "Urteil des Prüfers: " + word + ".\n" + found.Report, state, nil
}

// setModel changes who has a role. Whatever leaves this computer needs a yes.
func (x *Run) setModel(ctx context.Context, at place, c providers.Call) (string, error) {
	var in struct{ Role, Model string }
	if json.Unmarshal(c.Input, &in) != nil {
		return badInput, nil
	}
	role, ok := map[string]Role{"projektmanager": Manager, "pm": Manager, "arbeiter": Worker, "pruefer": Reviewer, "prüfer": Reviewer}[strings.ToLower(strings.TrimSpace(in.Role))]
	if !ok {
		return "Fehler: Die Rolle ist projektmanager, arbeiter oder pruefer.", nil
	}
	wanted := strings.ToLower(strings.TrimSpace(in.Model))
	var choice Choice
	if role == Reviewer && (wanted == "keiner" || wanted == Nobody) {
		choice = Choice{Brain: Nobody}
	} else {
		var fits []Choice
		names := []string{}
		for _, m := range x.job.Choices() {
			names = append(names, m.Name)
			if strings.EqualFold(m.Name, wanted) {
				fits = []Choice{m}
				break
			}
			if wanted != "" && strings.Contains(strings.ToLower(m.Name), wanted) {
				fits = append(fits, m)
			}
		}
		if len(fits) != 1 {
			return "Fehler: Das ist nicht eindeutig oder hier nicht erlaubt. Zur Wahl stehen: " + strings.Join(names, ", "), nil
		}
		choice = fits[0]
	}
	if choice.External && !x.ask(ctx, at, "model", role.spoken()+": "+choice.Name) {
		return "Das wurde nicht erlaubt.", ctx.Err()
	}
	if err := x.job.Assign(role, choice.Brain); err != nil {
		return "", err
	}
	x.log("assign", at, map[string]any{"to": role, "name": choice.Name})
	return "Geändert. Es gilt ab dem nächsten Schritt.", nil
}

// probe asks a manager who knows nothing but the file of the project.
func (x *Run) probe(ctx context.Context) error {
	known, err := x.context(ctx, Manager)
	if err != nil {
		return err
	}
	mind, who, err := x.job.Mind(Manager)
	if err != nil {
		return err
	}
	if mind == nil {
		return errNobody
	}
	answer, err := mind.Next(ctx, []providers.Turn{{Role: "system", Text: managerRules + known}, {Role: "user", Text: probeTask}}, nil)
	if err != nil {
		return err
	}
	x.log("probe", place{role: Manager, who: who}, map[string]any{"text": answer.Text})
	return nil
}
