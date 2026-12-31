// Package host is the real machine: cards from the kernel, model files from a
// folder and llama-server as engine. It offers the same actions as the simulation.
package host

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/engines"
	"kiserver/internal/events"
	"kiserver/internal/fans"
	"kiserver/internal/gguf"
	"kiserver/internal/hardware"
	"kiserver/internal/motor"
	"kiserver/internal/store"
)

// netPrefix begins the id of every card of another computer.
const netPrefix = "net:"

// contextTokens is the length of a conversation that is always planned for.
const contextTokens = 8192

// longerContexts are tried first when a model is loaded. An agent reads a lot,
// and room that stays empty on the cards helps nobody.
var longerContexts = []int64{65536, 32768, 16384}

// enoughContext is what a question with thinking and looking things up needs.
const enoughContext = 16384

// contextMiB is the memory of a conversation, with room for computing.
func contextMiB(perToken, tokens int64) int64 { return perToken*tokens>>20 + 300 }

// roomy looks for the longest conversation that needs no card more and pushes
// out no model more than the normal one.
func roomy(f file, machine hardware.Machine, running []engines.Placement, startCard string) (engines.Plan, int64) {
	normal := engines.MakePlan(f.model, machine, running, startCard)
	if normal.Verdict != engines.Good && normal.Verdict != engines.Tight || len(normal.Shares) == 0 || f.perToken == 0 {
		return normal, contextTokens
	}
	fits := func(tokens int64, slower bool) (engines.Plan, bool) {
		p := engines.MakePlan(f.with(tokens), machine, running, startCard)
		return p, (f.trained == 0 || tokens <= f.trained) &&
			(p.Verdict == engines.Good || normal.Verdict == engines.Tight && p.Verdict == engines.Tight) &&
			(!p.Squeezed || tokens <= enoughContext) &&
			len(p.Shares) == len(normal.Shares) && (slower || p.Last == normal.Last) && len(p.Displaces) == len(normal.Displaces)
	}
	for _, tokens := range longerContexts {
		if p, ok := fits(tokens, false); ok {
			return p, tokens
		}
	}
	// Better some layers on a slow card than an answer that is cut off.
	if p, ok := fits(enoughContext, true); ok {
		return p, enoughContext
	}
	return normal, contextTokens
}

// cacheRAMMiB is what the engine needs in system memory for every model.
const cacheRAMMiB = 1024

type file struct {
	model   engines.Model
	weights int64  // MiB of all layers and the last step, also of extra ones
	path    string // the first part
	parts   []string
	// memory for one token of a conversation, and the longest one; 0 when unknown
	perToken, trained int64
	fixed             int64   // MiB for a conversation of any length
	kv                []int64 // of perToken, for each layer; without it all are alike
	layers            []int64 // bytes of each layer
	extra             int64   // layers at the end that only guess ahead
	ahead             int     // how many tokens they may guess, 0: they are not loaded
	canHush           bool    // can answer without thinking first
}

// aheadMiB is what guessing ahead needs in addition on the card with the extra
// layer and on the one with the last step: it computes like a second small model.
const aheadMiB = 600

// stateMiB is what a layer keeps that does not remember every token: 2 to 4 MiB
// in the models so far.
const stateMiB = 8

// with returns the model as it is with a conversation of that many tokens.
func (f file) with(tokens int64) engines.Model {
	m := f.model
	m.ContextMiB, m.Memory = contextMiB(f.perToken, tokens)+f.fixed, nil
	first := m.Layers // of the extra layers
	if len(f.layers) > 0 {
		m.Sizes, m.WeightsMiB = nil, f.weights
		for _, size := range f.layers {
			m.Sizes = append(m.Sizes, size>>20+1)
		}
		if f.extra > 0 {
			first -= f.extra
		}
		if m.Ahead = f.ahead; m.Ahead == 0 {
			for i := first; i < m.Layers; i++ {
				m.WeightsMiB -= f.layers[i] >> 20
				m.Sizes[i] = 0
			}
		}
	}
	if m.Visits == 0 { // in a loop the plan counts passes
		for i, one := range f.kv {
			if int64(i) >= first && f.ahead == 0 {
				m.Memory = append(m.Memory, 0)
			} else if one == 0 {
				m.Memory = append(m.Memory, stateMiB)
			} else {
				m.Memory = append(m.Memory, one*tokens>>20+1)
			}
		}
	}
	if f.extra > 0 && f.ahead > 0 && int64(len(m.Memory)) == m.Layers {
		m.Memory[m.Layers-1] += aheadMiB
		m.LastMiB += aheadMiB
		m.ContextMiB += 2 * aheadMiB
	}
	return m
}

// aheadFor stops guessing ahead while cards of other computers may help. Every
// guess rewrites what the layers remember. Over the network that was 45 MB for
// each token, and Qwen4 wrote 2 tokens per second instead of 45.
func (f file) aheadFor(machine hardware.Machine) file {
	if f.ahead > 0 && !f.model.Here && slices.ContainsFunc(machine.Cards, func(c hardware.Card) bool { return c.Net }) {
		f.ahead = 0
		f.model = f.with(contextTokens)
	}
	return f
}

type job struct {
	core.Job
	cancel context.CancelFunc
}

// Host is the real machine. Use New.
type Host struct {
	hub    events.Hub
	store  *store.Store
	bin    string // llama-server, "" when it is missing
	run    string // private folder for the engine
	remote bool   // the engine is a service of its own that uses run
	models string // folder with model files
	reader hardware.Reader

	mu      sync.Mutex
	machine hardware.Machine
	files   map[string]file
	folder  string // what the model folder looked like at the last scan
	before  string // and a moment ago
	loaded  []core.Loaded
	paint   *core.Paint             // the picture that is being painted
	painter string                  // the model for pictures, empty: none
	kept    string                  // the card for pictures, empty: any that is free
	resting bool                    // pictures are switched off, then kept does not count
	guest   *guest                  // a module that uses a card, nil: none
	presets map[string]motor.Preset // of loaded models
	jobs    []*job
	lastJob int
	names   map[string]string // card id → name from the driver
	devices map[string]string // card id → name at the engine
	motor   *motor.Motor
	queues  map[string]*queue
	changed chan struct{}        // redraw soon
	net     NetCards             // cards of other computers, nil: none
	fans    string               // file with the wishes for the fans, empty: they cannot be set
	apart   map[string]time.Time // since when a model misses the connection to such a card
	ahead   map[string]int       // models that guess ahead, and how many tokens
	here    map[string]bool      // models that only use cards of this computer
	ctx     context.Context
}

// aheadArchs are the kinds of models whose extra layer our engine can use, and
// leaves out completely when it is not used.
var aheadArchs = []string{"qwen4exp"}

// NetCards are graphics cards of other computers that compute for this one.
type NetCards interface {
	Cards() []hardware.Card
	Machines() []core.NetMachine
	Endpoint(card string) (string, bool)
	Open(card string) []int64 // connections of the engine to a card
	Moved() int64             // bytes that have gone to all cards and back
	SetFan(ctx context.Context, card string, percent int) error
}

// EngineDir is the folder that this program shares with the engine.
func (h *Host) EngineDir() string { return h.run }

// FanService exists while the service runs that may set the fans.
const FanService = "/run/kiserver-luefter"

// UseFans lets the fans be set. path is the file that the service reads.
func (h *Host) UseFans(path string) { h.fans = path }

// addFans fills in what was wished for the fans of the own cards.
func (h *Host) addFans(cards []hardware.Card) {
	if h.fans == "" {
		return
	}
	if _, err := os.Stat(FanService); err != nil {
		return
	}
	wishes, err := fans.Read(h.fans)
	if err != nil {
		log.Printf("fans: %v", err)
		return
	}
	failed := fans.Failed(FanService)
	for i := range cards {
		cards[i].FanSet, cards[i].FanMin, cards[i].FanFailed = !cards[i].Lost && fans.Can("/", cards[i].ID), wishes[cards[i].ID], failed[cards[i].ID]
	}
}

// SetFan chooses the least speed of the fans of a card, 0: the card decides.
func (h *Host) SetFan(ctx context.Context, card string, percent int) error {
	if !slices.Contains(fans.Steps, percent) {
		return core.ErrBadRequest
	}
	h.mu.Lock()
	i := slices.IndexFunc(h.machine.Cards, func(c hardware.Card) bool { return c.ID == card })
	ok := i >= 0 && h.machine.Cards[i].FanSet
	h.mu.Unlock()
	switch {
	case i < 0:
		return core.ErrNotFound
	case !ok:
		return core.ErrFan
	case strings.HasPrefix(card, netPrefix):
		return h.net.SetFan(ctx, card, percent)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return fans.Change(h.fans, card, percent)
}

// UseNet adds the cards of other computers. Call it before Run.
func (h *Host) UseNet(n NetCards) { h.net = n }

// Remote as value for bin means that the engine is a service of its own.
const Remote = "service"

// New prepares the machine. bin may be empty, then models can only be managed.
func New(s *store.Store, bin, run, models string) (*Host, error) {
	if err := os.MkdirAll(models, 0o755); err != nil {
		return nil, err
	}
	if bin != Remote {
		if err := os.MkdirAll(run, 0o700); err != nil {
			return nil, err
		}
		if err := os.Chmod(run, 0o700); err != nil {
			return nil, err
		}
	}
	h := &Host{store: s, bin: bin, run: run, remote: bin == Remote, models: models, reader: hardware.Reader{Root: "/"}, files: map[string]file{}, presets: map[string]motor.Preset{},
		devices: map[string]string{}, queues: map[string]*queue{}, apart: map[string]time.Time{}, ahead: map[string]int{}, here: map[string]bool{}, changed: make(chan struct{}, 1), ctx: context.Background()}
	if s != nil {
		list, err := store.List(s, func(scan func(...any) error) (x struct {
			id     string
			tokens int
		}, err error) {
			return x, scan(&x.id, &x.tokens)
		}, "SELECT model,tokens FROM model_ahead")
		if err != nil {
			return nil, err
		}
		for _, x := range list {
			h.ahead[x.id] = x.tokens
		}
		only, err := store.List(s, func(scan func(...any) error) (id string, err error) { return id, scan(&id) }, "SELECT model FROM model_here")
		if err != nil {
			return nil, err
		}
		for _, id := range only {
			h.here[id] = true
		}
	}
	h.scan()
	h.folder = h.look()
	h.machine = h.reader.Read()
	if s != nil {
		if err := s.DB.QueryRow("SELECT id FROM picture_card").Scan(&h.kept); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	return h, nil
}

// Events returns the stream of states.
func (h *Host) Events() *events.Hub { return &h.hub }

// Run reads the cards regularly and keeps the engine alive until ctx ends.
func (h *Host) Run(ctx context.Context) {
	h.mu.Lock()
	h.ctx = ctx
	h.mu.Unlock()
	if h.bin != "" {
		go h.keepMotor(ctx)
	}
	if !h.remote {
		go motor.ServeCards(ctx, h.run, 0o600)
		go motor.WatchNvidia(ctx, h.run, 0o600)
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		if h.tick() != nil { // the same readings would probably do it again at once
			select {
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-h.changed:
			time.Sleep(50 * time.Millisecond) // collect several changes
		}
	}
}

// tick reads the cards once and shows the result.
func (h *Host) tick() (err error) {
	defer crash.Catch("cards", &err)
	m := h.reader.Read()
	if out, err := motor.ReadShared(h.run, motor.NvidiaName); err == nil { // missing without Nvidia
		hardware.AddNvidia(&m, hardware.ParseNvidia(out))
	}
	h.addFans(m.Cards)
	if h.net != nil {
		m.Cards = append(m.Cards, h.net.Cards()...)
	}
	h.notice()
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range m.Cards {
		m.Cards[i].Name = cmp.Or(h.names[m.Cards[i].ID], m.Cards[i].Name)
	}
	h.machine = m
	h.foreign()
	h.torn()
	h.publish()
	return nil
}

// tornAfter is how long a model may miss a card before it counts as broken.
const tornAfter = 5 * time.Second

// torn finds models that have lost a card of another computer, for example
// because it was switched off. Such a model cannot go on and is unloaded. Call it locked.
func (h *Host) torn() {
	if h.net == nil {
		return
	}
	for _, l := range h.loaded {
		if !h.cut(l) {
			delete(h.apart, l.ModelID)
			continue
		}
		since, known := h.apart[l.ModelID]
		if !known {
			h.apart[l.ModelID] = time.Now()
		} else if time.Since(since) > tornAfter {
			delete(h.apart, l.ModelID)
			id, title := l.ModelID, l.ModelID
			if f, ok := h.files[id]; ok {
				title = f.model.Name
			}
			h.start(core.Job{Kind: "load", ModelID: id, Title: title, Unit: "MiB"}, func(context.Context, *job) error {
				if err := h.unload(id); err != nil {
					log.Printf("%s: %v", id, err)
					h.mu.Lock() // its program is gone, so nothing lies on the cards any more
					h.loaded = slices.DeleteFunc(h.loaded, func(l core.Loaded) bool { return l.ModelID == id })
					delete(h.presets, id)
					h.remember()
					h.mu.Unlock()
				}
				return core.ErrNetCard
			})
		}
	}
}

// cut says whether a model has lost its connection to a card. Several models
// may use the same card, and the connection of one says nothing about another.
// Call it locked.
func (h *Host) cut(l core.Loaded) bool {
	for _, s := range l.Shares {
		if !strings.HasPrefix(s.CardID, netPrefix) {
			continue
		}
		open := h.net.Open(s.CardID)
		own := l.Wires[s.CardID]
		if slices.ContainsFunc(open, func(wire int64) bool { return slices.Contains(own, wire) || !h.taken(s.CardID, wire) }) {
			continue // its own, or a new one that nobody else has
		}
		return true
	}
	return false
}

// taken says whether a connection belongs to a loaded model. Call it locked.
func (h *Host) taken(card string, wire int64) bool {
	return slices.ContainsFunc(h.loaded, func(l core.Loaded) bool { return slices.Contains(l.Wires[card], wire) })
}

// soon asks for a redraw without waiting for the next second.
func (h *Host) soon() {
	select {
	case h.changed <- struct{}{}:
	default:
	}
}

// keepMotor starts the engine again after a crash, with growing pauses. After a
// crash no model is loaded any more, and the UI shows that.
func (h *Host) keepMotor(ctx context.Context) {
	pause := time.Second
	for ctx.Err() == nil {
		start := time.Now()
		m, err := h.startMotor(ctx)
		if err != nil {
			log.Printf("engine did not start: %v", err)
		} else {
			h.findDevices()
			h.mu.Lock()
			h.motor = m
			h.mu.Unlock()
			<-m.Exited
			h.mu.Lock()
			h.motor, h.loaded = nil, nil
			clear(h.presets)
			h.mu.Unlock()
			h.soon()
		}
		if time.Since(start) > time.Minute {
			pause = time.Second
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
		pause = min(pause*2, time.Minute)
	}
}

func (h *Host) startMotor(ctx context.Context) (m *motor.Motor, err error) {
	defer crash.Catch("engine", &err)
	if h.remote {
		return h.reconnect(ctx)
	}
	return motor.Start(ctx, h.bin, h.run)
}

// kept is what the database remembers about a loaded model, so that it goes on
// when the server starts again.
type kept struct {
	Preset motor.Preset
	Loaded engines.Placement
	RAM    int64 // is not part of the JSON of a placement
	By     int64
	Wires  map[string][]int64
}

// remember stores which models are loaded. Call it locked.
func (h *Host) remember() {
	if h.store == nil || !h.remote {
		return
	}
	list := []kept{}
	for _, l := range h.loaded {
		list = append(list, kept{h.presets[l.ModelID], l.Placement, l.RAMMiB, l.By, l.Wires})
	}
	b, err := json.Marshal(list)
	if err == nil {
		_, err = h.store.DB.Exec("INSERT INTO kept_models (id,data) VALUES (1,?) ON CONFLICT (id) DO UPDATE SET data=excluded.data", string(b))
	}
	if err != nil {
		log.Printf("loaded models were not stored: %v", err)
	}
}

// reconnect finds the running engine again together with its models.
func (h *Host) reconnect(ctx context.Context) (*motor.Motor, error) {
	var list []kept
	if h.store != nil {
		var data string
		err := h.store.DB.QueryRow("SELECT data FROM kept_models").Scan(&data)
		if err == nil {
			err = json.Unmarshal([]byte(data), &list)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			log.Printf("loaded models: %v", err) // then they are unloaded
			list = nil
		}
	}
	h.mu.Lock()
	list = slices.DeleteFunc(list, func(k kept) bool { _, there := h.files[k.Loaded.ModelID]; return !there })
	h.mu.Unlock()
	m, err := motor.Connect(ctx, h.run, func(id string) bool {
		return slices.ContainsFunc(list, func(k kept) bool { return k.Loaded.ModelID == id })
	})
	if err != nil {
		return nil, err
	}
	status, err := m.Status(ctx)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, k := range list {
		if status[k.Loaded.ModelID] != "loaded" {
			continue
		}
		k.Loaded.RAMMiB = k.RAM
		h.presets[k.Loaded.ModelID] = k.Preset
		h.loaded = append(h.loaded, core.Loaded{Placement: k.Loaded, By: k.By, Wires: k.Wires})
		log.Printf("%s is still loaded", k.Loaded.ModelID)
	}
	h.remember()
	return m, nil
}

// findDevices learns which name the engine uses for which card. The engine
// counts like Vulkan does, and vulkaninfo shows the PCI address in that order.
func (h *Host) findDevices() {
	defer crash.Catch("devices", nil)
	out, err := motor.ReadShared(h.run, motor.CardsName)
	devices, names := hardware.VulkanOrder(out)
	h.mu.Lock()
	defer h.mu.Unlock()
	own := slices.DeleteFunc(slices.Clone(h.machine.Cards), func(c hardware.Card) bool { return c.Net })
	if len(devices) == 0 && len(own) > 0 {
		log.Printf("vulkaninfo gave no cards (%v), assuming the order of the slots", err)
		for i, c := range own {
			devices[c.ID] = "Vulkan" + strconv.Itoa(i)
		}
	}
	h.devices, h.names = devices, names
}

var shard = regexp.MustCompile(`^(.+)-(\d{5})-of-(\d{5})$`)

// modelPaths finds model files, one folder deep.
func (h *Host) modelPaths() []string {
	var paths []string
	for _, pattern := range []string{"*.gguf", "*/*.gguf"} {
		found, _ := filepath.Glob(filepath.Join(h.models, pattern)) // the pattern is valid
		paths = append(paths, found...)
	}
	slices.Sort(paths)
	return paths
}

// look describes the model folder without opening a file.
func (h *Host) look() string {
	var b strings.Builder
	for _, p := range h.modelPaths() {
		if s, err := os.Stat(p); err == nil {
			fmt.Fprintln(&b, p, s.Size(), s.ModTime().UnixNano())
		}
	}
	return b.String()
}

// notice finds models that somebody put into the folder or removed by hand. A
// file that is still being copied changes all the time and has to wait.
func (h *Host) notice() {
	now := h.look()
	again := now != h.folder && now == h.before
	h.before = now
	if again {
		h.folder = now // first, so that a file that cannot be read is not tried every second
		h.mu.Lock()
		defer h.mu.Unlock()
		h.scan()
	}
}

// helpers are kinds of files that only guess ahead for a bigger model.
var helpers = []string{"dflash", "eagle3"}

// readable lets the engine open a model: it runs as another user, and the umask
// of this program would keep downloaded files to itself.
func readable(p string) error {
	stat, err := os.Stat(p)
	if err != nil || stat.Mode().Perm()&0o044 == 0o044 {
		return err
	}
	return os.Chmod(p, stat.Mode().Perm()|0o044)
}

// scan reads the model files.
func (h *Host) scan() {
	paths := h.modelPaths()
	files := map[string]file{}
	for _, p := range paths {
		id := strings.TrimSuffix(filepath.Base(p), ".gguf")
		if strings.HasPrefix(id, "mmproj") {
			continue
		}
		if m := shard.FindStringSubmatch(id); m != nil {
			id = m[1]
		}
		stat, err := os.Stat(p)
		if err != nil {
			continue
		}
		if err := readable(p); err != nil {
			log.Printf("the engine may not read this model: %v", err)
		}
		info, err := gguf.Read(p)
		if err != nil {
			log.Printf("model is skipped: %v", err)
			continue
		}
		f, seen := files[id]
		if !seen {
			f = file{path: p, model: engines.Model{ID: id, Name: cmp.Or(info.Name, id), License: cmp.Or(info.License, "?"), Quant: quant(id), Layers: info.Layers, RAMMiB: cacheRAMMiB, Installed: true}}
			f.model.Helper = slices.Contains(helpers, info.Arch)
			f.canHush = info.CanHush
			f.perToken, f.trained, f.kv = info.KVBytesPerToken, info.Context, info.KV
			if slices.Contains(aheadArchs, info.Arch) && info.Extra < info.Layers {
				f.extra = info.Extra
			}
			for _, one := range info.KV {
				if one == 0 {
					f.fixed += stateMiB
				}
			}
			if l := info.Loop; l.Passes > 0 {
				f.fixed += l.KVBytes >> 20
				f.model.LoopStart, f.model.Visits = l.Start, info.Layers+(l.Passes-1)*(l.End-l.Start)
			}
		}
		f.parts = append(f.parts, p)
		// A layer can be spread over two parts of the model.
		for layer, size := range info.LayerBytes {
			if layer == len(f.layers) {
				f.layers = append(f.layers, 0)
			}
			f.layers[layer] += size
		}
		f.model.TableMiB += info.Table >> 20
		f.model.RAMMiB += info.Table >> 20
		f.model.RAMMiB += info.Input >> 20
		f.model.LastMiB += info.Output >> 20
		f.model.WeightsMiB += (stat.Size() - info.Table - info.Input) >> 20
		files[id] = f
	}
	for id, f := range files {
		if m := shard.FindStringSubmatch(strings.TrimSuffix(filepath.Base(f.path), ".gguf")); m != nil {
			if want, _ := strconv.Atoi(m[3]); want != len(f.parts) {
				log.Printf("model %s is incomplete: %d of %d parts", id, len(f.parts), want)
				delete(files, id)
				continue
			}
		}
		if f.weights = f.model.WeightsMiB; int64(len(f.layers)) != f.model.Layers {
			f.layers, f.extra = nil, 0
		}
		f.model.CanAhead, f.ahead = f.extra > 0, h.ahead[id]
		f.model.Here = h.here[id]
		f.model = f.with(contextTokens)
		files[id] = f
	}
	h.files = files
}

var quantName = regexp.MustCompile(`(?i)(UD-)?(I?Q\d\w*|BF16|F16|F32|NVFP4)$`)

func quant(id string) string { return cmp.Or(quantName.FindString(id), "?") }

func (h *Host) modelList() []engines.Model {
	list := []engines.Model{}
	for _, f := range h.files {
		list = append(list, f.model)
	}
	slices.SortFunc(list, func(a, b engines.Model) int { return cmp.Compare(a.Name+a.ID, b.Name+b.ID) })
	return list
}

// foreign computes what other programs use on each card, for example a desktop.
func (h *Host) foreign() {
	own, ram := map[string]int64{}, int64(0)
	for _, l := range h.loaded {
		ram += l.RAMMiB
		for _, s := range l.Shares {
			own[s.CardID] += s.MiB
		}
	}
	for _, j := range h.jobs {
		if j.Kind == "load" && j.Error == "" {
			ram += h.files[j.ModelID].model.RAMMiB
			for _, s := range j.Shares {
				own[s.CardID] += s.MiB
			}
		}
	}
	h.machine.RAMOther = max(h.machine.RAMUsed-ram, 0)
	if h.guest != nil {
		h.machine.RAMOther = max(h.machine.RAMOther, h.guest.ramBefore+h.guest.RAMMiB)
	}
	for i := range h.machine.Cards {
		c := &h.machine.Cards[i]
		c.Reserved = c.ID == h.kept && !h.resting
		if c.VRAMUsed != nil {
			c.OtherMiB = max(*c.VRAMUsed-own[c.ID], 0)
		}
		// A picture takes its memory step by step, but it is promised from the start.
		c.Promised = 0
		if h.paint != nil {
			for k, s := range h.paint.Shares {
				if s.CardID == c.ID {
					c.Promised = promised(len(h.paint.Shares), k)
				}
			}
		}
		if h.guest != nil && h.guest.card == c.ID {
			c.Promised += h.guest.before + h.guest.VRAMMiB
		}
	}
}

func (h *Host) state() core.State {
	s := core.State{Source: "real", Scenarios: []string{}, Machine: h.machine, Models: h.modelList(), Loaded: append([]core.Loaded{}, h.loaded...), Jobs: []core.Job{}, Painting: []string{}, Net: []core.NetMachine{}}
	if h.net != nil {
		s.Net = h.net.Machines()
	}
	if h.painter != "" {
		_, _, cards, _ := h.freeCards()
		s.Painter = &core.Painter{Name: h.painter, NeedMiB: bothMiB, Cards: append([]string{}, cards...), Blockers: h.blockers()}
		if h.reserved() != nil {
			s.Painter.Reserved = h.kept
		}
	}
	if h.paint != nil {
		p := *h.paint
		p.Shares = []engines.Share{}
		for _, share := range h.paint.Shares {
			// What no language model needs on this card belongs to the picture.
			for _, c := range h.machine.Cards {
				if c.ID == share.CardID {
					share.MiB = max(c.OtherMiB, 1)
				}
			}
			p.Shares = append(p.Shares, share)
			s.Painting = append(s.Painting, share.CardID)
		}
		s.Paint = &p
	}
	for _, j := range h.jobs {
		s.Jobs = append(s.Jobs, j.Job)
	}
	s.Plans = core.AllPlans(s.Models, h.forModels(), h.loaded, s.Jobs)
	return s
}

func (h *Host) publish() {
	b, err := json.Marshal(h.state())
	if err != nil {
		log.Printf("state: %v", err)
		return
	}
	h.hub.Publish("state", b)
}

// JSON returns the complete state.
func (h *Host) JSON() []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	b, err := json.Marshal(h.state())
	if err != nil {
		panic(err) // only plain values
	}
	return b
}

// engineError says why the engine does not work: a dead card blocks the graphics
// driver, then nothing starts on the healthy cards either. Call it locked.
func (h *Host) engineError() error {
	if slices.ContainsFunc(h.machine.Cards, func(c hardware.Card) bool { return c.Lost }) {
		return core.ErrCardLost
	}
	return core.ErrEngine
}

// start creates a job and runs it in the background. A failed job stays visible
// until somebody removes it. Call it locked.
func (h *Host) start(j core.Job, do func(context.Context, *job) error) int {
	h.lastJob++
	j.ID = h.lastJob
	if j.Shares == nil {
		j.Shares = []engines.Share{}
	}
	ctx, cancel := context.WithCancel(h.ctx)
	entry := &job{j, cancel}
	h.jobs = append(h.jobs, entry)
	h.soon()
	go func() {
		defer cancel()
		err := h.attempt(ctx, entry, do)
		h.mu.Lock()
		if err != nil && ctx.Err() == nil {
			log.Printf("%s %s: %v", j.Kind, j.Title, err)
			reason := h.engineError()
			if reason != core.ErrCardLost && errors.Is(err, core.ErrModel) {
				reason = core.ErrModel
			}
			entry.Error = reason.Error()
			for _, known := range []error{core.ErrCards, core.ErrNetCard, core.ErrStalled, core.ErrNoSpace, core.ErrUnreachable, core.ErrNotFound, crash.Err} {
				if errors.Is(err, known) {
					entry.Error = known.Error()
				}
			}
		} else {
			h.jobs = slices.DeleteFunc(h.jobs, func(x *job) bool { return x == entry })
		}
		h.mu.Unlock()
		h.soon()
	}()
	return j.ID
}

// attempt does a job. When it crashes in the middle of a change, the state stays
// locked and nothing would ever answer again. Then it is better that the program
// ends and systemd starts it anew.
func (h *Host) attempt(ctx context.Context, j *job, do func(context.Context, *job) error) (err error) {
	defer func() {
		if errors.Is(err, crash.Err) && !h.free() {
			log.Fatalf("the state is locked after a crash, starting again: %v", err)
		}
	}()
	defer crash.Catch("job "+j.Kind, &err)
	return do(ctx, j)
}

// free says whether the state can be used within a few seconds.
func (h *Host) free() bool {
	for range 100 {
		if h.mu.TryLock() {
			h.mu.Unlock()
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

func (h *Host) progress(j *job, done int64) {
	h.mu.Lock()
	j.Done = done
	h.mu.Unlock()
	h.soon()
}

// CancelJob stops a job or removes a failed one from the list.
func (h *Host) CancelJob(id int, who core.Who) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, j := range h.jobs {
		if j.ID == id {
			if j.Error == "" && !who.May(j.By) {
				return core.ErrNotYours
			}
			j.cancel()
			if j.Error != "" {
				h.jobs = slices.DeleteFunc(h.jobs, func(x *job) bool { return x == j })
			}
			h.soon()
			return nil
		}
	}
	return core.ErrNotFound
}

// Load plans and starts a model, see core.Backend.
func (h *Host) Load(id, startCard string, confirm bool, who core.Who) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	f, ok := h.files[id]
	if !ok {
		return core.ErrNotFound
	}
	for _, j := range h.jobs {
		if (j.Kind == "load" || j.Kind == "benchmark") && j.Error == "" {
			return core.ErrBusy
		}
	}
	f = f.aheadFor(h.machine)
	p, tokens := roomy(f, h.forModels(), core.Placements(h.loaded), startCard)
	switch {
	case h.motor == nil:
		return h.engineError()
	case p.Reason == "already_loaded":
		return core.ErrAlreadyLoaded
	case p.Verdict == engines.No || p.Verdict == engines.Unknown:
		return core.ErrDoesNotFit
	case len(p.Displaces) > 0 && !confirm:
		return core.ErrNeedsConfirm
	}
	for _, l := range h.loaded {
		if slices.Contains(p.Displaces, l.ModelID) && !who.May(l.By) {
			return core.ErrNotYours
		}
	}
	preset := motor.Preset{ID: id, Path: f.path, Context: int(tokens), Table: f.model.TableMiB > 0, Ahead: f.ahead}
	// Cards of other computers come first: into them goes only little for every
	// token, while the last card sends the whole vocabulary back. The plan gives
	// this last step to a card of this computer when one has room.
	far := func(s engines.Share) int {
		if strings.HasPrefix(s.CardID, netPrefix) {
			return 0
		}
		return 1
	}
	shares := slices.Clone(p.Shares)
	slices.SortStableFunc(shares, func(a, b engines.Share) int { return cmp.Compare(far(a), far(b)) })
	if len(p.Order) > 0 {
		shares = p.Order
	}
	for _, s := range shares {
		device, ok := h.devices[s.CardID]
		if far(s) == 0 && h.net != nil {
			var address string
			if address, ok = h.net.Endpoint(s.CardID); !ok {
				return core.ErrPorts
			}
			device = "RPC" + strconv.Itoa(len(preset.RPC))
			preset.RPC = append(preset.RPC, address)
		}
		if !ok {
			return core.ErrEngine
		}
		preset.Devices = append(preset.Devices, device)
		preset.Split = append(preset.Split, strconv.FormatInt(s.MiB, 10))
	}
	m, leave := h.motor, h.makeRoom()
	h.start(core.Job{Kind: "load", By: who.ID, ModelID: id, Title: f.model.Name, Total: f.model.WeightsMiB, Unit: "MiB", Shares: p.Shares}, func(ctx context.Context, j *job) error {
		leave()
		for _, other := range p.Displaces {
			if err := h.unload(other); err != nil {
				return err
			}
		}
		h.mu.Lock()
		list := []motor.Preset{preset}
		for _, p := range h.presets {
			list = append(list, p)
		}
		h.mu.Unlock()
		slices.SortFunc(list, func(a, b motor.Preset) int { return cmp.Compare(a.ID, b.ID) })
		if err := m.WritePresets(list); err != nil {
			return err
		}
		if _, err := m.Status(ctx); err != nil { // makes the engine read the list
			return err
		}
		watched, stop := h.watch(ctx, j)
		err := m.Load(watched, id, func(part float64) { h.progress(j, int64(part*float64(f.model.WeightsMiB))) })
		if err != nil && ctx.Err() == nil && watched.Err() != nil {
			err = context.Cause(watched)
		}
		stop()
		if err == nil {
			h.progress(j, f.model.WeightsMiB)
			err = m.Check(ctx, id)
		}
		if err != nil {
			// Also after a cancel: free the memory, but not with the ended context.
			end, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			m.Unload(end, id)
			return err
		}
		h.mu.Lock()
		h.presets[id] = preset
		h.loaded = append(h.loaded, core.Loaded{Placement: engines.Placement{ModelID: id, RAMMiB: f.model.RAMMiB, Shares: p.Shares}, By: who.ID, Wires: h.wires(p.Shares)})
		h.remember()
		h.mu.Unlock()
		return nil
	})
	return nil
}

// quietTime is how long loading may show no sign of life. Slow networks and large
// tables are no reason to stop: they move bytes or fill the memory.
var quietTime = 5 * time.Minute

// watch ends the context when loading stands still.
func (h *Host) watch(ctx context.Context, j *job) (context.Context, func()) {
	watched, cancel := context.WithCancelCause(ctx)
	life := func() [3]int64 {
		h.mu.Lock()
		defer h.mu.Unlock()
		moved := int64(0)
		if h.net != nil {
			moved = h.net.Moved() >> 20
		}
		return [3]int64{j.Done, moved, h.machine.RAMUsed / 256}
	}
	go func() {
		last, since := life(), time.Now()
		tick := time.NewTicker(quietTime / 60)
		defer tick.Stop()
		for {
			select {
			case <-watched.Done():
				return
			case <-tick.C:
			}
			if now := life(); now != last {
				last, since = now, time.Now()
			} else if time.Since(since) > quietTime {
				cancel(core.ErrStalled)
				return
			}
		}
	}()
	return watched, func() { cancel(nil) }
}

// wires are the connections to other computers that no loaded model has. Models
// are loaded one after the other, so they belong to the newest. Call it locked.
func (h *Host) wires(shares []engines.Share) map[string][]int64 {
	out := map[string][]int64{}
	if h.net == nil {
		return out
	}
	for _, s := range shares {
		for _, wire := range h.net.Open(s.CardID) {
			if !h.taken(s.CardID, wire) {
				out[s.CardID] = append(out[s.CardID], wire)
			}
		}
	}
	return out
}

// SetAhead chooses how many tokens a model guesses ahead, 0: none. It counts the
// next time the model is loaded.
func (h *Host) SetAhead(id string, tokens int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	f, ok := h.files[id]
	if !ok {
		return core.ErrNotFound
	}
	if tokens < 0 || tokens > 2 || !f.model.CanAhead {
		return core.ErrBadRequest
	}
	if _, err := h.store.DB.Exec("INSERT INTO model_ahead (model,tokens) VALUES (?,?) ON CONFLICT (model) DO UPDATE SET tokens=excluded.tokens", id, tokens); err != nil {
		return err
	}
	h.ahead[id], f.ahead = tokens, tokens
	f.model = f.with(contextTokens)
	h.files[id] = f
	h.soon()
	return nil
}

// SetHere chooses whether a model only uses the cards of this computer. It
// counts the next time the model is loaded.
func (h *Host) SetHere(id string, here bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	f, ok := h.files[id]
	if !ok {
		return core.ErrNotFound
	}
	change := "DELETE FROM model_here WHERE model=?"
	if here {
		change = "INSERT INTO model_here (model) VALUES (?) ON CONFLICT DO NOTHING"
	}
	if _, err := h.store.DB.Exec(change, id); err != nil {
		return err
	}
	h.here[id], f.model.Here = here, here
	h.files[id] = f
	h.soon()
	return nil
}

// Unload removes a model from memory and waits until it is gone.
func (h *Host) Unload(id string, who core.Who) error {
	h.mu.Lock()
	i := slices.IndexFunc(h.loaded, func(l core.Loaded) bool { return l.ModelID == id })
	foreign := i >= 0 && !who.May(h.loaded[i].By)
	h.mu.Unlock()
	if foreign {
		return core.ErrNotYours
	}
	return h.unload(id)
}

func (h *Host) unload(id string) error {
	h.mu.Lock()
	m := h.motor
	known := slices.ContainsFunc(h.loaded, func(l core.Loaded) bool { return l.ModelID == id })
	h.mu.Unlock()
	if !known || m == nil {
		return core.ErrNotLoaded
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := m.Unload(ctx, id); err != nil {
		return err
	}
	h.mu.Lock()
	h.loaded = slices.DeleteFunc(h.loaded, func(l core.Loaded) bool { return l.ModelID == id })
	delete(h.presets, id)
	h.remember()
	h.mu.Unlock()
	h.soon()
	return nil
}

// Ask sends a short test request; the answer is only used to show the speed.
func (h *Host) Ask(id string) error {
	h.mu.Lock()
	known := slices.ContainsFunc(h.loaded, func(l core.Loaded) bool { return l.ModelID == id })
	ctx := h.ctx
	h.mu.Unlock()
	if !known {
		return core.ErrNotLoaded
	}
	go func() {
		defer crash.Catch("test request", nil)
		_, err := h.Chat(ctx, id, []core.Message{{Role: "user", Text: "Erzähle in fünf Sätzen, was ein Computer ist."}}, true, func(int) {}, func(string, string) {})
		if err != nil && ctx.Err() == nil {
			log.Printf("test request: %v", err)
		}
	}()
	return nil
}

// Chat answers with a loaded model, see core.Chatter.
func (h *Host) Chat(ctx context.Context, id string, messages []core.Message, agent bool, place func(int), out func(kind, text string)) (float64, error) {
	res, err := h.complete(ctx, id, map[string]any{"messages": messages, "stream": true}, agent, place)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	speed, err := motor.ReadStream(res.Body, out)
	return speed.Write, err
}

// working says that a model has something to do. Its speed is known later.
func (h *Host) working(id string, busy bool) {
	h.mu.Lock()
	for i := range h.loaded {
		if h.loaded[i].ModelID == id {
			h.loaded[i].Working, h.loaded[i].TokensPerSecond = busy, nil
		}
	}
	h.mu.Unlock()
	h.soon()
}

func (h *Host) speed(id string, v *float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.loaded {
		if h.loaded[i].ModelID == id {
			h.loaded[i].TokensPerSecond = v
		}
	}
}

// Complete passes a request in OpenAI form to a loaded model. The turn in the
// queue ends when the caller closes the body.
func (h *Host) Complete(ctx context.Context, id string, body map[string]any) (*http.Response, error) {
	return h.complete(ctx, id, body, true, func(int) {})
}

// Converse is the same for a person who waits; place hears the place in the line.
func (h *Host) Converse(ctx context.Context, id string, body map[string]any, place func(int)) (*http.Response, error) {
	return h.complete(ctx, id, body, false, place)
}

// Room is how many tokens a conversation with a loaded model may have, 0: unknown.
func (h *Host) Room(id string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.presets[id].Context
}

func (h *Host) complete(ctx context.Context, id string, body map[string]any, agent bool, place func(int)) (*http.Response, error) {
	h.mu.Lock()
	m := h.motor
	known := slices.ContainsFunc(h.loaded, func(l core.Loaded) bool { return l.ModelID == id })
	q := h.queues[id]
	if q == nil {
		q = &queue{}
		h.queues[id] = q
	}
	h.mu.Unlock()
	if !known || m == nil {
		return nil, core.ErrNotLoaded
	}
	leave, err := q.enter(ctx, agent, place)
	if err != nil {
		return nil, err
	}
	body["model"] = id
	if body["stream"] == true {
		body["timings_per_token"] = true // the engine counts, see turn
	}
	h.working(id, true)
	res, err := m.Raw(ctx, body)
	if err != nil {
		h.working(id, false)
		leave()
		return nil, err
	}
	res.Body = &turn{ReadCloser: res.Body, leave: sync.OnceFunc(func() { h.working(id, false); leave() }), show: func(v float64) { h.speed(id, &v) }}
	return res, nil
}

// turn is one streamed answer. It measures the speed while the caller reads.
type turn struct {
	io.ReadCloser
	leave  func()
	show   func(tokensPerSecond float64)
	first  time.Time
	begun  int    // tokens at that moment
	tokens int    // written so far
	rest   []byte // the unfinished line
}

// longestLine is enough for the counter, which stands at the end of a piece.
const longestLine = 1 << 20

var counter = []byte(`"predicted_n":`)

// count reads one line of the stream. The engine says how many tokens it has
// written: with guessing ahead one piece contains several.
func (t *turn) count(line []byte) {
	data, ok := bytes.CutPrefix(line, []byte("data: "))
	if !ok || len(data) == 0 || data[0] != '{' {
		return
	}
	if i := bytes.LastIndex(data, counter); i >= 0 {
		n := 0
		for _, c := range bytes.TrimLeft(data[i+len(counter):], " ") {
			if c < '0' || c > '9' || n > 1<<30 {
				break
			}
			n = n*10 + int(c-'0')
		}
		t.tokens = max(t.tokens, n)
		return
	}
	t.tokens++ // an engine that does not count: one piece per token
}

func (t *turn) Read(p []byte) (int, error) {
	n, err := t.ReadCloser.Read(p)
	before := t.tokens
	for rest := p[:n]; len(rest) > 0; {
		line, after, end := bytes.Cut(rest, []byte("\n"))
		if len(t.rest)+len(line) <= longestLine {
			t.rest = append(t.rest, line...)
		}
		if end {
			t.count(t.rest)
			t.rest = t.rest[:0]
		}
		rest = after
	}
	if before == 0 && t.tokens > 0 {
		t.first, t.begun = time.Now(), t.tokens
	} else if passed := time.Since(t.first).Seconds(); t.tokens > before && passed > 0.5 {
		t.show(float64(t.tokens-t.begun) / passed)
	}
	return n, err
}

func (t *turn) Close() error {
	defer t.leave()
	return t.ReadCloser.Close()
}
