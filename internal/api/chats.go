package api

// Conversations. They belong to one person; nobody else can read them, not even
// an admin through this interface.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/providers"
	"kiserver/internal/store"
)

// honest goes before every conversation. It reduces guessing but cannot prevent it.
const honest = "Antworte in der Sprache der Frage. Wenn du etwas nicht sicher weißt, sag das deutlich und rate nicht. Erfinde keine Quellen, Zahlen oder Zitate."

const maxText = 200_000

type chatInfo struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	ModelID   string `json:"modelId"`
	UpdatedAt int64  `json:"updatedAt"`
}

type chatMessage struct {
	Role string   `json:"role"`
	Text string   `json:"text"`
	At   int64    `json:"at"`
	TPS  *float64 `json:"tokensPerSecond"`
	// Parts are the answers of a team, Text is the common one.
	Parts []*part `json:"parts,omitempty"`
	// Steps are what the model has looked up for this answer.
	Steps []step `json:"steps,omitempty"`
	Model string `json:"model,omitempty"` // who has answered, by name
	// Error is set when there is no answer or not a whole one. Detail are the
	// words of the provider.
	Error  string `json:"error,omitempty"`
	Detail string `json:"detail,omitempty"`
}

func (s *Server) chats() {
	if s.Store == nil {
		return
	}
	db := s.Store.DB
	// own finds a conversation only if it belongs to the user.
	own := func(r *http.Request, u auth.User) (c chatInfo, err error) {
		id, err := number(r, "id")
		if err != nil {
			return c, err
		}
		err = db.QueryRow("SELECT id,title,model,updated_at FROM chats WHERE id=? AND user_id=?", id, u.ID).Scan(&c.ID, &c.Title, &c.ModelID, &c.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			err = core.ErrNotFound
		}
		return c, err
	}
	messages := func(chat int64) ([]chatMessage, error) {
		return store.List(s.Store, func(scan func(...any) error) (m chatMessage, err error) {
			var parts, steps string
			if err := scan(&m.Role, &m.Text, &m.At, &m.TPS, &parts, &m.Model, &m.Error, &m.Detail, &steps); err != nil {
				return m, err
			}
			if parts != "" {
				err = json.Unmarshal([]byte(parts), &m.Parts)
			}
			if steps != "" {
				err = errors.Join(err, json.Unmarshal([]byte(steps), &m.Steps))
			}
			return m, err
		}, "SELECT role,text,at,tps,parts,model,error,detail,steps FROM messages WHERE chat_id=? ORDER BY id", chat)
	}
	s.handle("GET /chats", user, func(w http.ResponseWriter, _ *http.Request, u auth.User) error {
		list, err := store.List(s.Store, func(scan func(...any) error) (c chatInfo, err error) {
			return c, scan(&c.ID, &c.Title, &c.ModelID, &c.UpdatedAt)
		}, "SELECT id,title,model,updated_at FROM chats WHERE user_id=? ORDER BY updated_at DESC, id DESC", u.ID)
		if err != nil {
			return err
		}
		return reply(w, list)
	})
	s.handle("POST /chats", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var c chatInfo
		if err := read(w, r, &c); err != nil {
			return err
		}
		c.Title, c.UpdatedAt = shorten(c.Title, 80), time.Now().Unix()
		res, err := db.Exec("INSERT INTO chats (user_id,title,updated_at) VALUES (?,?,?)", u.ID, c.Title, c.UpdatedAt)
		if err != nil {
			return err
		}
		if c.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		return reply(w, c)
	})
	s.handle("GET /chats/{id}", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		c, err := own(r, u)
		if err != nil {
			return err
		}
		answering := s.answers.of(c.ID) != nil // before reading, so that a finished answer is not missed
		list, err := messages(c.ID)
		if err != nil {
			return err
		}
		return reply(w, map[string]any{"id": c.ID, "title": c.Title, "modelId": c.ModelID, "messages": list, "answering": answering})
	})
	s.handle("DELETE /chats/{id}", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		c, err := own(r, u)
		if err != nil {
			return err
		}
		release, err := s.answers.still(u.ID, c.ID)
		if err != nil {
			return err
		}
		defer release()
		_, err = db.Exec("DELETE FROM chats WHERE id=? AND user_id=?", c.ID, u.ID)
		return done(w, err)
	})
	s.handle("POST /chats/{id}/messages", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		c, err := own(r, u)
		if err != nil {
			return err
		}
		var body struct {
			ModelID, Text string
			Web           bool   // may look things up in the internet
			Spoken        string // language in which the answer is spoken, empty: it is read
		}
		if err := read(w, r, &body); err != nil {
			return err
		}
		if strings.TrimSpace(body.Text) == "" || len(body.Text) > maxText {
			return core.ErrBadRequest
		}
		if body.Spoken != "" {
			if !s.isOn(speechID) {
				return core.ErrModuleOff
			}
			if spokenRules[body.Spoken] == "" || strings.HasPrefix(body.ModelID, teamPrefix) {
				return core.ErrBadRequest
			}
		}
		if strings.HasPrefix(body.ModelID, teamPrefix) {
			if _, _, err := teamOf(body.ModelID); err != nil {
				return err
			}
		}
		a, ctx := s.answers.begin(u.ID, c.ID)
		if a == nil {
			return core.ErrAnswering
		}
		writing := false
		defer func() {
			if !writing {
				s.answers.finish(c.ID, a, "error", nil)
			}
		}()
		before, err := messages(c.ID)
		if err != nil {
			return err
		}
		add := func(m chatMessage) error {
			parts := ""
			if len(m.Parts) > 0 {
				b, err := json.Marshal(m.Parts)
				if err != nil {
					return err
				}
				parts = string(b)
			}
			steps := ""
			if len(m.Steps) > 0 {
				b, err := json.Marshal(m.Steps)
				if err != nil {
					return err
				}
				steps = string(b)
			}
			// Only into a conversation that still belongs to this person.
			r, err := db.Exec("INSERT INTO messages (chat_id,role,text,at,tps,parts,model,error,detail,steps) SELECT id,?,?,?,?,?,?,?,?,? FROM chats WHERE id=? AND user_id=?", m.Role, m.Text, m.At, m.TPS, parts, m.Model, m.Error, m.Detail, steps, c.ID, u.ID)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return core.ErrNotFound
			}
			return nil
		}
		now := time.Now().Unix()
		if err := add(chatMessage{Role: "user", Text: body.Text, At: now}); err != nil {
			return err
		}
		if c.Title == "" {
			c.Title = shorten(body.Text, 60)
		}
		if _, err := db.Exec("UPDATE chats SET model=?, title=?, updated_at=? WHERE id=?", body.ModelID, c.Title, now, c.ID); err != nil {
			return err
		}
		rules := honest
		if body.Spoken != "" {
			rules = rulesFor(body.Spoken, time.Now())
		}
		talk := []core.Message{{Role: "system", Text: rules}}
		for _, m := range before {
			if m.Text == "" { // a failed answer, models refuse empty ones
				continue
			}
			talk = append(talk, core.Message{Role: m.Role, Text: m.Text})
		}
		talk = append(talk, core.Message{Role: "user", Text: body.Text})

		writing = true
		go s.write(ctx, a, u.ID, c.ID, body.ModelID, talk, manner{web: body.Web, spoken: body.Spoken != ""}, add)
		a.follow(r.Context(), eventWriter(w))
		return nil
	})
	s.handle("GET /chats/{id}/answer", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		c, err := own(r, u)
		if err != nil {
			return err
		}
		a := s.answers.of(c.ID)
		if a == nil {
			return core.ErrNotFound
		}
		a.follow(r.Context(), eventWriter(w))
		return nil
	})
	s.handle("POST /chats/{id}/stop", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		c, err := own(r, u)
		if err != nil {
			return err
		}
		if a := s.answers.of(c.ID); a != nil {
			a.cancel()
		}
		return done(w, nil)
	})
}

// speak asks any model for one answer, without tools.
func (s *Server) speak(ctx context.Context, userID int64, modelID string, talk []core.Message, place func(int), add func(kind, text string)) (float64, error) {
	_, tps, err := s.voice(ctx, userID, modelID, turnsOf(talk), nil, false, place, add)
	return tps, err
}

func turnsOf(talk []core.Message) []providers.Turn {
	turns := []providers.Turn{}
	for _, m := range talk {
		turns = append(turns, providers.Turn{Role: m.Role, Text: m.Text})
	}
	return turns
}

// whole turns an answer that was cut off into an error. The text stays.
func whole(use providers.Usage, err error) error {
	if err == nil && use.CutOff {
		return core.ErrCutOff
	}
	return err
}

// manner is how an answer is made.
type manner struct{ web, spoken bool }

// spokenTokens is much more than three sentences and ends what gets out of hand.
const spokenTokens = 600

// voice lets any model speak once: a local one, an external source or the
// ChatGPT plan of the person. The answer may contain wishes for tools. With hush
// a local model answers at once instead of thinking first, if it can.
func (s *Server) voice(ctx context.Context, userID int64, modelID string, turns []providers.Turn, tools []providers.Tool, hush bool, place func(int), add func(kind, text string)) (turn providers.Turn, tps float64, err error) {
	if sourceID, external := strings.CutPrefix(modelID, "source:"); external {
		id, _ := strconv.ParseInt(sourceID, 10, 64) // 0 is never a source
		x, err := s.remote(id)
		if err != nil {
			return turn, 0, err
		}
		out, end := s.measure(modelID, add)
		turn, use, err := x.Talk(ctx, turns, tools, out)
		return turn, end(use, err), whole(use, err)
	}
	if rest, plan := strings.CutPrefix(modelID, "chatgpt:"); plan && s.Secrets != nil {
		return s.talkToChatGPT(ctx, userID, rest, turns, tools, add)
	}
	if bot, ok := s.Backend.(core.Converser); ok {
		body := providers.Request(turns, tools)
		if b, ok := bot.(interface{ CanHush(string) bool }); ok && hush && b.CanHush(modelID) {
			body["chat_template_kwargs"] = map[string]any{"enable_thinking": false}
			body["max_tokens"] = spokenTokens
		}
		res, err := bot.Converse(ctx, modelID, body, place)
		if err != nil {
			return turn, 0, err
		}
		defer res.Body.Close()
		turn, use, err := providers.Answer(res.Body, add)
		return turn, use.Speed, whole(use, err)
	}
	if bot, ok := s.Backend.(core.Chatter); ok { // the simulation
		talk := []core.Message{}
		for _, t := range turns {
			talk = append(talk, core.Message{Role: t.Role, Text: t.Text})
		}
		tps, err = bot.Chat(ctx, modelID, talk, false, place, add)
		return turn, tps, err
	}
	return turn, 0, core.ErrNotLoaded
}

// noSummary stands where a team was interrupted; an empty text would confuse
// models that read the conversation later.
const noSummary = "Es gibt keine Zusammenfassung. Die einzelnen Antworten stehen darüber."

// write lets the model answer and stores the result. It does not depend on the
// request that began it.
func (s *Server) write(ctx context.Context, a *answer, userID, chat int64, modelID string, talk []core.Message, how manner, add func(chatMessage) error) {
	defer s.answers.abandon(chat, a)
	defer crash.Catch("answer", nil)
	tps, err := s.compose(ctx, a, userID, modelID, talk, how)
	if errors.Is(ctx.Err(), context.Canceled) {
		err = nil // somebody pressed stop
	}
	// Keep what was written, also after a stop.
	text := a.text.String()
	if text == "" && slices.ContainsFunc(a.parts, func(p *part) bool { return p.Text != "" }) {
		text = noSummary
	}
	key, detail := "", ""
	if err != nil {
		key, detail = publicError(err), detailOf(err)
		log.Printf("answer of %s: %v", modelID, err)
	}
	if text != "" || err != nil {
		m := chatMessage{Role: "assistant", Text: text, At: time.Now().Unix(), Parts: a.parts, Steps: a.steps, Error: key, Detail: detail}
		if a.parts == nil {
			m.Model = s.nameOfModel(modelID)
		}
		if tps > 0 {
			m.TPS = &tps
		}
		if saveErr := add(m); saveErr != nil {
			log.Printf("answer was not stored: %v", saveErr)
			key, detail = "internal", ""
		}
	}
	if key != "" {
		s.answers.finish(chat, a, "error", map[string]string{"error": key, "detail": detail})
		return
	}
	s.answers.finish(chat, a, "done", map[string]float64{"tokensPerSecond": tps})
}

func (s *Server) compose(ctx context.Context, a *answer, userID int64, modelID string, talk []core.Message, how manner) (tps float64, err error) {
	defer crash.Catch("answer", &err)
	if strings.HasPrefix(modelID, teamPrefix) {
		return s.askTeam(ctx, a, userID, modelID, talk)
	}
	if how.spoken { // without tools, somebody waits for the first word
		_, tps, err := s.voice(ctx, userID, modelID, squeeze(turnsOf(talk), s.room(modelID)), nil, true, func(place int) { a.change(func() { a.place = place }) }, a.add)
		return tps, err
	}
	return s.converse(ctx, a, userID, modelID, talk, how.web)
}

// detailOf returns the words of a provider, "" for other errors.
func detailOf(err error) string {
	if r, ok := errors.AsType[*providers.Refusal](err); ok {
		return r.Detail
	}
	return ""
}

// eventWriter starts an event stream and returns the function that sends events.
// writeTime is how long a browser may take to accept one event.
var writeTime = 10 * time.Second

func eventWriter(w http.ResponseWriter) func(kind string, v any) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	out := http.NewResponseController(w)
	return func(kind string, v any) {
		data, err := json.Marshal(v)
		if err != nil {
			panic(err) // only plain values
		}
		out.SetWriteDeadline(time.Now().Add(writeTime))
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data) // a closed browser ends the request on its own
		out.Flush()
		// The limit is for this event only. HTTP/2 would otherwise end the whole
		// stream when a model thinks for longer than that.
		out.SetWriteDeadline(time.Time{})
	}
}

func shorten(s string, limit int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return string(r)
}
