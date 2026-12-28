package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"time"
)

type App struct {
	cfg       Config
	db        *Store
	themes    *themeFeed
	engine    Engine
	search    *Jackett
	downloads map[string]subtitleOffer
	mu        sync.Mutex
	current   *job
	state     Session
	changed   chan struct{}
	look      chan struct{}
	ctx       context.Context
}

func newApp(ctx context.Context, c Config, db *Store) *App {
	return &App{
		cfg: c, db: db, ctx: ctx, themes: watchThemes(ctx, c.themeDir),
		engine: Engine{c.TorrServer}, search: newJackett(c, db),
		state: Session{State: "idle"}, changed: make(chan struct{}), look: make(chan struct{}),
	}
}

// Keep display updates separate from playback state and file-specific controls.
func (a *App) lookSignal() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.look
}

func (a *App) refreshLook() {
	a.mu.Lock()
	defer a.mu.Unlock()
	close(a.look)
	a.look = make(chan struct{})
}

// Each job owns a single mutable session. Only immutable snapshots leave
// its goroutine. Each connection waits on a notification, never on a queue.
type job struct {
	*App
	ctx         context.Context
	cancel      context.CancelFunc
	req         Open
	s           Session
	actions     chan Action
	done        chan struct{}
	source      Source
	owner       string
	owned       bool
	counter     transferCounter
	lastAttempt *Item
}

func (a *App) snapshot() (Session, <-chan struct{}) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state, a.changed
}
func (a *App) publishLocked(s Session) {
	s.Revision = a.state.Revision + 1
	a.state = s
	close(a.changed)
	a.changed = make(chan struct{})
}
func (j *job) publish(state, message string) {
	j.s.State = state
	j.s.Message = message
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.current == j && j.ctx.Err() == nil {
		snapshot := j.s
		if state != "awaiting selection" {
			snapshot.Files = nil
		}
		j.publishLocked(snapshot)
	}
}
func (a *App) open(req Open) (Session, error) {
	if req.History != "" {
		item, src, err := a.db.get(req.History)
		if err != nil {
			return Session{}, errors.New("Saved source not found")
		}
		if req.Next {
			f, ok := adjacent(item.Files, item.File, 1)
			if !ok {
				return Session{}, errors.New("No unambiguous next episode")
			}
			item.File = f
			item.Title = fileTitle(item.Title, f, src.Hash)
			item.Key = fileKey(src.Hash, f)
		}
		req.Title, req.source, req.saved = item.Title, src, &item
	} else if req.Magnet != "" {
		src, err := magnetSource(req.Magnet)
		if err != nil {
			return Session{}, err
		}
		req.source = src
	} else if req.Release != "" {
		src, err := a.search.lookup(req.Release)
		if err != nil {
			return Session{}, err
		}
		req.source = src
	} else if len(req.source.Torrent) == 0 {
		return Session{}, errors.New("Choose a release first")
	}
	return a.start(req), nil
}
func (a *App) start(req Open) Session {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.startLocked(req)
}
func (a *App) startLocked(req Open) Session {
	previous := a.current
	if previous != nil {
		previous.cancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	id := token()
	j := &job{App: a, req: req, source: req.source, owner: "takt-" + id, ctx: ctx, cancel: cancel, done: make(chan struct{}), actions: make(chan Action, 8),
		s: Session{SubProvider: a.cfg.subtitleProvider(), ID: id, State: "resolving", Message: "Resolving source", Title: req.Title, Release: req.source.Name, History: req.History}}
	a.current = j
	a.publishLocked(j.s)
	go func() {
		defer close(j.done)
		if previous != nil {
			<-previous.done
		}
		if ctx.Err() != nil {
			return
		}
		defer j.cleanup()
		err := j.run()
		if err != nil && ctx.Err() == nil {
			j.s.Active = false
			j.s.Buffer = nil
			j.publish("failed", err.Error())
		}
		if ctx.Err() != nil {
			a.mu.Lock()
			if a.current == j && j.s.History != "" {
				// Early Cancel releases the UI instantly. Notify it again
				// after the final player checkpoint has committed.
				a.publishLocked(Session{ID: id, State: "idle", History: j.s.History})
			}
			a.mu.Unlock()
		}
	}()
	return a.state
}
func (a *App) act(ac Action) (Session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	j := a.current
	if j == nil || ac.ID != a.state.ID || a.state.State == "idle" {
		return a.state, errors.New("This session has changed")
	}
	if (ac.AudioDelay != nil && (*ac.AudioDelay < -0.5 || *ac.AudioDelay > 0.5)) ||
		(ac.SubDelay != nil && (*ac.SubDelay < -2 || *ac.SubDelay > 2)) {
		return a.state, errors.New("Track delay out of range")
	}
	switch ac.Op {
	case "cancel":
		j.cancel()
		a.publishLocked(Session{ID: ac.ID, State: "idle"})
	case "retry":
		if a.state.State != "failed" {
			return a.state, errors.New("Retry is only available after a failure")
		}
		req := j.req
		// A failed manual selection or episode transition belongs to the
		// attempted file, even if its first checkpoint has not been saved.
		if v := j.lastAttempt; v != nil {
			req = Open{source: j.source, Title: v.Title, saved: v, resume: true, History: a.state.History}
		} else if a.state.History != "" && (!req.Next || req.History != a.state.History) {
			if item, source, err := a.db.get(a.state.History); err == nil {
				req.source, req.saved, req.History, req.Title, req.Restart = source, &item, item.Key, item.Title, false
			}
		}
		return a.startLocked(req), nil
	case "inspect", "play", "scan", "stopscan", "measure", "cues":
		if a.state.State != "awaiting selection" || j.ctx.Err() != nil {
			return a.state, errors.New("File list is no longer active")
		}
		if _, ok := findFile(a.state.Files, ac.File); !ok && ac.Op != "stopscan" {
			return a.state, errors.New("Select a video in this release")
		}
		if ac.Sub != nil && ac.Sub.Attachment != "" {
			if _, err := os.Stat(a.cfg.attachment(ac.Sub.Attachment)); err != nil {
				return a.state, errors.New("Imported subtitle is missing")
			}
		}
		select {
		case j.actions <- ac:
		default:
			return a.state, errors.New("Busy, try again")
		}
	default:
		return a.state, errors.New("Unknown session action")
	}
	return a.state, nil
}
func (a *App) shutdown() {
	defer a.search.sampler.close()
	a.mu.Lock()
	j := a.current
	if j != nil {
		j.cancel()
	}
	a.mu.Unlock()
	if j != nil {
		<-j.done
	}
}
func (j *job) cleanup() {
	if j.owned && j.source.Hash != "" {
		last := j.engine.drop(j.source.Hash, j.owner)
		if canonicalHash(last.Hash) == j.source.Hash {
			j.search.noteTorrent(last)
		}
	}
}
func (j *job) noteConnections(t torrentStatus) {
	if j.source.Hash == "" || canonicalHash(t.Hash) != j.source.Hash {
		return
	}
	j.s.Peers = max(0, t.Peers)
	j.s.EngineSeeds = t.fullSeeds()
	j.counter = transferCounter{}
	if j.owned && t.Data == j.owner && t.Useful >= 0 {
		j.counter = transferCounter{time.Now(), t.Useful}
	}
	j.search.noteTorrent(t)
}

func (j *job) resolve() ([]File, error) {
	ctx, cancel := context.WithTimeout(j.ctx, 80*time.Second)
	defer cancel()
	if oneOf(j.cfg.personalMode(ctx), "blocked", "unknown") {
		return nil, noDirect
	}
	src, err := j.search.download(ctx, j.source)
	if err != nil {
		return nil, err
	}
	var old []torrentStatus
	if err := j.engine.request(ctx, "/torrents", map[string]string{"action": "list"}, &old); err != nil {
		return nil, errors.New("TorrServer is offline. Check the local engine")
	}
	var ts torrentStatus
	for _, v := range old {
		if src.Hash != "" && canonicalHash(v.Hash) == src.Hash {
			ts = v
			break
		}
	}
	if ts.Hash == "" {
		ts, err = j.engine.add(ctx, src, j.owner)
		if err != nil {
			return nil, errors.New("TorrServer could not open this release")
		}
	}
	hash := canonicalHash(ts.Hash)
	if hash == "" {
		return nil, errors.New("No valid torrent metadata returned")
	}
	preexisting := false
	for _, v := range old {
		if canonicalHash(v.Hash) == hash && v.Data != j.owner {
			preexisting = true
			break
		}
	}
	if !preexisting {
		j.owned = true
	}
	if src.Hash != "" && src.Hash != hash {
		if !preexisting {
			j.engine.drop(hash, j.owner)
		}
		return nil, errors.New("Torrent identity changed. Choose a source explicitly")
	}
	src.Hash = hash
	j.search.resolved(j.req.Release, src)
	j.source = src
	for len(ts.Files) == 0 {
		j.s.Peers = ts.Peers
		j.publish("resolving", "Reading torrent metadata")
		select {
		case <-ctx.Done():
			return nil, errors.New("No file list after 80 seconds. Try another source")
		case <-time.After(850 * time.Millisecond):
			ts, err = j.engine.get(ctx, hash)
			if err != nil {
				return nil, errors.New("Lost contact with this release")
			}
		}
	}
	j.noteConnections(ts)
	j.s.Release = first(src.Name, ts.Name, "Magnet")
	j.source.Name = j.s.Release
	return playlist(ts.Files), nil
}
func (j *job) ensure(f File) error {
	ctx, cancel := context.WithTimeout(j.ctx, 3*time.Second)
	defer cancel()
	t, err := j.engine.get(ctx, j.source.Hash)
	if err == nil {
		if current, ok := findFile(playlist(t.Files), f.ID); ok && sameFile(current, f) {
			j.noteConnections(t)
			return nil
		}
	}
	j.publish("resolving", "Reconnecting to the same file")
	files, err := j.resolve()
	if err != nil {
		return err
	}
	if current, ok := findFile(files, f.ID); !ok || !sameFile(current, f) {
		return errors.New("The original file is no longer available")
	}
	return nil
}
func (j *job) run() error {
	files, err := j.resolve()
	if err != nil {
		return err
	}
	j.s.Files = files
	selected, why, err := choose(files, j.req.Title, j.req.saved)
	if err != nil {
		return err
	}
	j.s.Selected = selected
	ac := Action{Op: "play", File: selected}
	if selected == 0 || j.req.Inspect {
		ac, err = j.selectFile(selected, why)
		if err != nil {
			return err
		}
	}
	f, ok := findFile(files, ac.File)
	if !ok {
		return errors.New("Selected video is missing")
	}
	var previous *Item
	for {
		if j.ctx.Err() != nil {
			return j.ctx.Err()
		}
		j.s.Probe = nil
		j.s.Active = false
		j.s.History = ""
		j.s.Selected = f.ID
		j.s.Title = fileTitle(j.req.Title, f, j.source.Hash)
		p := j.db.prefs(j.s.Title.ID)
		item := j.item(f, p, previous)
		if ac.Trim && ac.measure != nil && ac.measure.Crop != "" {
			item.Controls.Scale = "Trim"
			item.Controls.Crop = ac.measure.Crop
		}
		if ac.Sub != nil && ac.Sub.Attachment != "" {
			item.Attachments = appendUnique(item.Attachments, *ac.Sub)
		}
		if ac.Audio != nil {
			item.Audio = ac.Audio
		}
		if ac.Sub != nil || ac.SubOff {
			item.Sub = ac.Sub
			item.SubOff = ac.SubOff
			item.Controls.SubDelay = 0
		}
		if ac.AudioDelay != nil {
			item.Controls.AudioDelay = *ac.AudioDelay
		}
		if ac.SubDelay != nil {
			item.Controls.SubDelay = *ac.SubDelay
		}
		j.lastAttempt = &item
		if err := j.ensure(f); err != nil {
			return err
		}
		j.s.Position = item.Position
		j.s.Duration = item.Duration
		j.s.Buffer = nil
		j.publish("buffering", "Waiting for playable data")
		var result playerResult
		var meter playbackMeter
		for attempt := 0; attempt < 2; attempt++ {
			result, err = j.play(&item, p, result.paused, &meter)
			if j.ctx.Err() != nil {
				return j.ctx.Err()
			}
			if err == nil || !result.reconnect || attempt == 1 {
				break
			}
			j.s.Active = false
			j.s.Buffer = nil
			j.publish("buffering", "Reconnecting to the saved position")
			if err = j.ensure(f); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
		if result.next == -1 {
			j.s.Sources = true
		} else if result.next != 0 {
			if next, valid := findFile(files, result.next); valid && next.ID != f.ID {
				f = next
				previous = &item
				ac = Action{}
				continue
			}
		}
		if item.Finished && p.Autoplay {
			next, ok := adjacent(files, f, 1)
			if ok {
				f = next
				previous = &item
				ac = Action{}
				continue
			}
		}
		j.s.Active = false
		j.s.Finished = item.Finished
		j.s.Buffer = nil
		j.publish("ended", "")
		return nil
	}
}
func appendUnique(list []Track, t Track) []Track {
	for _, v := range list {
		if v.Attachment == t.Attachment {
			return list
		}
	}
	return append(list, t)
}
func carryTrack(t *Track) *Track {
	if t == nil || t.Attachment != "" {
		return nil
	}
	v := *t
	// Language and studio carry over. An mpv index is local to one file.
	v.ID = 0
	return &v
}
func (j *job) item(f File, p Preferences, previous *Item) Item {
	key := fileKey(j.source.Hash, f)
	if saved := j.req.saved; j.req.resume && saved != nil && saved.Key == key && sameFile(saved.File, f) {
		v := *saved
		v.Files = j.s.Files
		return v
	}
	v := Item{Key: key, Title: j.s.Title, File: f, Files: j.s.Files, Release: j.s.Release, Controls: Controls{Volume: 100, Compressor: p.Compressor, Scale: p.Scale, SubScale: 1, SubPos: 100}, SubOff: p.Sub == "off"}
	if previous != nil {
		v.Audio = carryTrack(previous.Audio)
		v.Sub = carryTrack(previous.Sub)
		v.SubOff = previous.SubOff
		v.Controls = previous.Controls
		v.Controls.SubDelay = 0
		v.Controls.AudioDelay = 0
		v.Controls.Crop = ""
	}
	if saved, _, err := j.db.get(key); err == nil && sameFile(saved.File, f) {
		if v.Title.Kind == "local" && saved.Title.Kind != "local" {
			v.Title = saved.Title
			j.s.Title = saved.Title
		}
		v.Controls = saved.Controls
		v.Edition = saved.Edition
		v.Duration = saved.Duration
		v.Audio = saved.Audio
		v.Sub = saved.Sub
		v.SubOff = saved.SubOff
		v.Attachments = saved.Attachments
		if !saved.Finished && !j.req.Restart {
			v.Position = saved.Position
		}
	}
	return v
}
func (j *job) checkpoint(item Item, firstWrite bool) error {
	var src *Source
	if firstWrite {
		src = &j.source
	}
	if err := j.db.save(item, src); err != nil {
		log.Printf("History write: %v", err)
		return fmt.Errorf("Unable to save progress in the local database")
	}
	j.s.History = item.Key
	return nil
}
