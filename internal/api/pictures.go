package api

// Pictures: everybody orders and sees only the own ones. One is painted after
// the other, in the order of the orders, also when nobody looks at the page.

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/images"
	"kiserver/internal/store"
)

const (
	maxWish   = 2000 // letters
	maxOrders = 20   // open at the same time, per person
)

// formats are the sizes that people choose from; multiples of 16.
var formats = map[string][2]int{"wide": {1280, 720}, "tall": {720, 1280}, "square": {1024, 1024}, "banner": {1536, 640}}

// safety is added on request: work as the German rules (DGUV) want it.
const safety = " Occupational safety per German DGUV rules: every worker wears full PPE (safety helmet, " +
	"high-visibility vest, work gloves, safety boots), work at height only from a scaffold with " +
	"guardrails or with a full-body harness visibly clipped to an anchor point, the work area on " +
	"the ground is fenced off with barrier tape, nobody ever stands, kneels or steps on solar panels."

// describe tells a language model how to turn a wish into a description.
const describe = `Du schreibst Bildbeschreibungen für ein Bildmodell. Aus dem Wunsch machst du eine englische Beschreibung.
Regeln:
- Englisch, 60 bis 120 Wörter, ein zusammenhängender Absatz.
- Bleib beim Wunsch und erfinde kein anderes Motiv. Ergänze Umgebung, Licht, Perspektive und Kamera.
- Wofür das Bild gedacht ist, zum Beispiel für eine Website, einen Flyer oder die Schule, ist kein Motiv. Lass es weg und beschreib nur, was zu sehen ist: ein einzelnes Bild, das die ganze Fläche füllt, ohne Rahmen und Bedienflächen.
- Fotorealistisch, außer der Wunsch nennt einen anderen Stil.
- Kein Text, keine Logos, keine Wasserzeichen im Bild, keine echten erkennbaren Personen oder Marken.
Antworte nur mit der Beschreibung, ohne Einleitung und ohne Anführungszeichen.`

type picture struct {
	ID        int64  `json:"id"`
	CreatedAt int64  `json:"createdAt"`
	State     string `json:"state"` // queued, working, done, failed
	Wish      string `json:"wish"`
	Prompt    string `json:"prompt"` // what was really painted
	Writer    string `json:"writer"` // model that wrote the prompt, "": the wish itself
	Safety    bool   `json:"safety"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Error     string `json:"error"`
	Seconds   int64  `json:"seconds"`
	Place     int    `json:"place"`   // in the queue, 1 is next
	Step      int    `json:"step"`    // while working
	Steps     int    `json:"steps"`   // of
	Waiting   bool   `json:"waiting"` // for free cards
}

// easel is the present work.
type easel struct {
	mu      sync.Mutex
	id      int64 // 0: nothing
	step    int
	waiting bool
	cancel  context.CancelFunc
	wake    chan struct{}
}

func (e *easel) change(do func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	do()
}

func (e *easel) call() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (s *Server) pictures() {
	if s.Store == nil || s.Painter == nil {
		return
	}
	const id = "bilder"
	handle, db := s.within(id), s.Store.DB
	s.mods.parts[id] = behind{
		ready: func(ctx context.Context) bool { return s.Painter.Ready(ctx) == nil },
		busy: func() (open bool, err error) {
			err = db.QueryRow("SELECT COUNT(*)>0 FROM pictures WHERE state IN ('queued','working')").Scan(&open)
			return open, err
		},
		turn: s.turnPictures,
	}
	if canvas, ok := s.Backend.(Canvas); ok {
		canvas.Pictures(s.isOn(id))
		handle("PUT /pictures/card", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			var in struct{ Card string }
			if err := read(w, r, &in); err != nil {
				return err
			}
			if err := canvas.Reserve(in.Card); err != nil {
				return err
			}
			s.record(u, "picture_card", in.Card, "")
			return done(w, nil)
		})
	}
	s.easel.wake = make(chan struct{}, 1)
	// What a stop of the server has interrupted begins again.
	if _, err := db.Exec("UPDATE pictures SET state='queued' WHERE state='working'"); err != nil {
		log.Printf("pictures: %v", err)
	}
	go s.paint()

	handle("GET /pictures", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		list, err := store.List(s.Store, func(scan func(...any) error) (p picture, err error) {
			return p, scan(&p.ID, &p.CreatedAt, &p.State, &p.Wish, &p.Prompt, &p.Writer, &p.Safety, &p.Width, &p.Height, &p.Error, &p.Seconds, &p.Place)
		}, `SELECT id,created_at,state,wish,prompt,writer,safety,width,height,error,seconds,
			CASE state WHEN 'queued' THEN (SELECT COUNT(*) FROM pictures o WHERE o.state IN ('queued','working') AND o.id<=p.id) ELSE 0 END
			FROM pictures p WHERE user_id=? ORDER BY id DESC LIMIT 300`, u.ID)
		if err != nil {
			return err
		}
		s.easel.change(func() {
			for i := range list {
				if list[i].Steps = images.Steps; list[i].ID == s.easel.id {
					list[i].Step, list[i].Waiting = s.easel.step, s.easel.waiting
				}
			}
		})
		var average *float64 // of all, so that a new person also gets an estimate
		if err := db.QueryRow("SELECT AVG(seconds) FROM (SELECT seconds FROM pictures WHERE state='done' ORDER BY id DESC LIMIT 20)").Scan(&average); err != nil {
			return err
		}
		return reply(w, map[string]any{"ready": s.Painter.Ready(r.Context()) == nil, "average": average, "list": list})
	})
	handle("POST /pictures", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var body struct {
			Wish, Writer, Format string
			Safety               bool
			Count                int
		}
		if err := read(w, r, &body); err != nil {
			return err
		}
		body.Wish = strings.TrimSpace(body.Wish)
		size, ok := formats[body.Format]
		if !ok || body.Wish == "" || len([]rune(body.Wish)) > maxWish || body.Count < 1 || body.Count > 4 || len(body.Writer) > 300 {
			return core.ErrBadRequest
		}
		if err := s.Painter.Ready(r.Context()); err != nil {
			return err
		}
		var open int
		if err := db.QueryRow("SELECT COUNT(*) FROM pictures WHERE user_id=? AND state IN ('queued','working')", u.ID).Scan(&open); err != nil {
			return err
		}
		if open+body.Count > maxOrders {
			return errManyPictures
		}
		now := time.Now()
		for range body.Count {
			if _, err := db.Exec("INSERT INTO pictures (user_id,created_at,batch,state,wish,writer,safety,width,height,seed) VALUES (?,?,?,'queued',?,?,?,?,?,?)",
				u.ID, now.Unix(), now.UnixNano(), body.Wish, body.Writer, body.Safety, size[0], size[1], rand.Int32()); err != nil {
				return err
			}
		}
		s.easel.call()
		return done(w, nil)
	})
	handle("DELETE /pictures/{id}", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		res, err := db.Exec("DELETE FROM pictures WHERE id=? AND user_id=?", id, u.ID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(core.ErrNotFound, err)
		}
		return done(w, s.removePicture(id))
	})
	handle("GET /pictures/{id}/file", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		var known bool
		if err := db.QueryRow("SELECT COUNT(*) FROM pictures WHERE id=? AND user_id=? AND state='done'", id, u.ID).Scan(&known); err != nil {
			return err
		}
		if !known {
			return core.ErrNotFound
		}
		f, err := os.Open(s.pictureFile(id))
		if err != nil {
			return errors.Join(core.ErrNotFound, err)
		}
		defer f.Close()
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=86400") // never changes under its number
		http.ServeContent(w, r, "", time.Time{}, f)
		return nil
	})
}

func (s *Server) pictureFile(id int64) string {
	return filepath.Join(s.PictureDir, strconv.FormatInt(id, 10)+".png")
}

// removePicture ends the painting and deletes the file, its entry is already gone.
func (s *Server) removePicture(id int64) error {
	s.easel.change(func() {
		if s.easel.id == id && s.easel.cancel != nil {
			s.easel.cancel()
		}
	})
	if err := os.Remove(s.pictureFile(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *Server) picturesOf(user int64) []int64 {
	list, err := store.List(s.Store, func(scan func(...any) error) (id int64, err error) { return id, scan(&id) }, "SELECT id FROM pictures WHERE user_id=?", user)
	if err != nil {
		log.Printf("pictures of a person: %v", err)
	}
	return list
}

// StrayPictures is the end of the name of the folder for pictures without an entry.
const StrayPictures = "-ohne-eintrag"

// SetAside moves pictures that the database does not know out of the way. That
// happens when an older database comes back. They are not deleted: the newer
// one may return too, and their number would be given to another picture.
func SetAside(db *sql.DB, dir string) error {
	files, _ := filepath.Glob(filepath.Join(dir, "*.png")) // the pattern is valid
	var all error
	for _, f := range files {
		id, err := strconv.ParseInt(strings.TrimSuffix(filepath.Base(f), ".png"), 10, 64)
		if err != nil {
			continue
		}
		var known bool
		if err := db.QueryRow("SELECT COUNT(*) FROM pictures WHERE id=?", id).Scan(&known); err != nil {
			return err // without an answer nothing is moved
		}
		if known {
			continue
		}
		aside := dir + StrayPictures
		all = errors.Join(all, os.MkdirAll(aside, 0o700), os.Rename(f, filepath.Join(aside, time.Now().Format("2006-01-02_15-04-05")+"_"+filepath.Base(f))))
	}
	return all
}

// Canvas is a machine that knows which cards are free for painting.
type Canvas interface {
	// FreeCards names a card for the picture and one for the description.
	FreeCards() (paint, read string, cards []string, ok bool)
	// Painter says which model is there for pictures, empty: none.
	Painter(name string)
	// Reserve keeps a card for pictures, empty: none.
	Reserve(card string) error
	// Painting shows on the cards what they do, no cards: finished.
	Painting(name string, cards []string)
	Painted(step, steps int)
	// Pictures says whether there are any at all. Without them no card is kept,
	// but the choice is remembered.
	Pictures(on bool)
}

// paint works through the queue as long as the program runs.
func (s *Server) paint() {
	if err := os.MkdirAll(s.PictureDir, 0o700); err != nil {
		log.Printf("pictures: %v", err)
		return
	}
	if err := SetAside(s.Store.DB, s.PictureDir); err != nil {
		log.Printf("pictures without an entry: %v", err)
	}
	for {
		if !s.paintNext() {
			select {
			case <-s.easel.wake:
			case <-time.After(time.Minute): // after a trouble with the database, and to see whether the painter is there
			}
		}
	}
}

// paintNext paints the next picture of the queue, if there is one.
func (s *Server) paintNext() (more bool) {
	defer crash.Catch("pictures", nil)
	on := s.isOn("bilder")
	if canvas, ok := s.Backend.(Canvas); ok {
		name := images.Model
		if !on || s.Painter.Ready(context.Background()) != nil { // the question would start its service
			name = ""
		}
		canvas.Painter(name)
	}
	if !on {
		return false
	}
	p, userID, batch, seed, err := s.nextPicture()
	if err != nil {
		log.Printf("pictures: %v", err)
	}
	if p.ID == 0 {
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.easel.change(func() { s.easel.id, s.easel.step, s.easel.cancel = p.ID, 0, cancel })
	defer s.easel.change(func() { s.easel.id, s.easel.cancel, s.easel.waiting = 0, nil, false })
	if !s.isOn("bilder") { // since a moment ago, and that did not see this picture yet
		cancel()
	}
	start := time.Now()
	png, err := s.paintOne(ctx, p, userID, batch, seed, func() { start = time.Now() })
	if err == nil {
		err = store.WriteFile(s.pictureFile(p.ID), png)
	}
	if ctx.Err() != nil { // deleted, then there is no entry any more, or switched off
		if _, err := s.Store.DB.Exec("UPDATE pictures SET state='queued' WHERE id=?", p.ID); err != nil {
			log.Printf("picture %d: %v", p.ID, err)
		}
	} else {
		state, key := "done", ""
		if err != nil {
			state, key = "failed", publicError(err)
			log.Printf("picture %d: %v", p.ID, err)
		}
		if _, err := s.Store.DB.Exec("UPDATE pictures SET state=?, error=?, seconds=? WHERE id=?", state, key, int64(time.Since(start).Seconds()), p.ID); err != nil {
			log.Printf("picture %d: %v", p.ID, err)
		}
	}
	return true
}

func (s *Server) nextPicture() (p picture, userID, batch, seed int64, err error) {
	list, err := store.List(s.Store, func(scan func(...any) error) (x picture, err error) {
		return x, scan(&x.ID, &x.Wish, &x.Prompt, &x.Writer, &x.Safety, &x.Width, &x.Height, &userID, &batch, &seed)
	}, "SELECT id,wish,prompt,writer,safety,width,height,user_id,batch,seed FROM pictures WHERE state='queued' ORDER BY id LIMIT 1")
	if err == nil && len(list) == 1 {
		p = list[0]
		_, err = s.Store.DB.Exec("UPDATE pictures SET state='working' WHERE id=?", p.ID)
	}
	return p, userID, batch, seed, err
}

func (s *Server) paintOne(ctx context.Context, p picture, userID, batch, seed int64, begins func()) (png []byte, err error) {
	defer crash.Catch("picture", &err)
	if p.Prompt == "" {
		p.Prompt = s.describe(ctx, userID, p)
		if ctx.Err() != nil { // the bare wish is no description
			return nil, ctx.Err()
		}
		// Pictures of the same order share the description.
		if _, err := s.Store.DB.Exec("UPDATE pictures SET prompt=? WHERE batch=? AND user_id=?", p.Prompt, batch, userID); err != nil {
			return nil, err
		}
	}
	job := images.Job{Prompt: p.Prompt, Width: p.Width, Height: p.Height, Seed: seed, Paint: "vulkan0", Read: "vulkan0"}
	painted := func(int) {}
	if canvas, ok := s.Backend.(Canvas); ok {
		var cards []string
		for {
			if job.Paint, job.Read, cards, ok = canvas.FreeCards(); ok {
				break
			}
			s.easel.change(func() { s.easel.waiting = true })
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(3 * time.Second):
			}
		}
		s.easel.change(func() { s.easel.waiting = false })
		canvas.Painting(images.Model, cards)
		defer canvas.Painting("", nil)
		painted = func(n int) { canvas.Painted(n, images.Steps) }
	}
	begins()
	return s.Painter.Paint(ctx, job, func(n int) {
		s.easel.change(func() { s.easel.step = n })
		painted(n)
	})
}

// describe lets the chosen model write the description. Without one, or when it
// cannot answer now, the wish itself is painted.
func (s *Server) describe(ctx context.Context, userID int64, p picture) string {
	text := p.Wish
	if p.Writer != "" {
		limited, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		wish, answer := "Wunsch: "+p.Wish, strings.Builder{}
		if p.Safety {
			wish += "\nZeige vorbildlichen Arbeitsschutz."
		}
		_, err := s.speak(limited, userID, p.Writer, []core.Message{{Role: "system", Text: describe}, {Role: "user", Text: wish}}, func(int) {}, func(kind, text string) {
			if kind == "text" {
				answer.WriteString(text)
			}
		})
		if written := strings.Trim(strings.TrimSpace(answer.String()), `"„“`); err != nil || len(written) < 20 {
			log.Printf("description of picture %d: %v, using the wish", p.ID, err)
		} else if len(written) > 6000 {
			text = strings.ToValidUTF8(written[:6000], "")
		} else {
			text = written
		}
	}
	if p.Safety {
		text += safety
	}
	return text
}
