package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"
)

type playerResult struct {
	reconnect bool
	paused    bool
	next      int
}
type observation struct {
	initialized, paused, waiting, seeking, restarted bool
	buffer                                           int
	width, height                                    int
	lastAdvance                                      time.Time
}

func (o observation) state() (string, string) {
	switch {
	case o.initialized && o.paused:
		return "paused", "Paused"
	case !o.initialized || o.waiting || o.seeking || !o.restarted:
		return "buffering", "Waiting for playable data"
	default:
		return "playing", "Playing"
	}
}
func endedCleanly(reason string, position, duration float64) bool {
	if reason != "eof" || duration <= 0 || position <= 0 {
		return false
	}
	// mpv can report EOF for a broken stream, even halfway through.
	return position >= duration-min(5.0, duration*.03+.25)
}
func (j *job) play(item *Item, prefs Preferences, stayPaused bool, meter *playbackMeter) (out playerResult, err error) {
	ctx, cancel := context.WithCancel(j.ctx)
	defer cancel()
	p, err := launch(ctx, j.cfg, item)
	if err != nil {
		return out, err
	}
	defer p.close()
	stream := j.engine.playURL(j.source.Hash, item.File.ID)
	ext := j.engine.external(ctx, j.source.Hash, item.File.ID)
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	palette, themeChange := j.themes.snapshot()
	lookChange := j.lookSignal()
	p.set("user-data/takt-theme", palette.colors())
	j.setupPlayer(p, item)
	if err := p.send(1, "loadfile", stream, "replace"); err != nil {
		return out, errors.New("Could not send this file to mpv")
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	o := observation{lastAdvance: time.Now()}
	// A reconnect continues this file's totals with a fresh media clock.
	meter.observe(time.Now(), item.Position, o)
	var startup <-chan startupTransfer
	if meter.played == 0 {
		startup = j.measureStartup(ctx)
	}
	extra := map[string]Track{}
	var currentTracks []Track
	lastWrite := time.Now()
	savedOnPause := false
	lastEmit := time.Time{}
	started := false
	end := func() {
		if started {
			// EOF can snap the saved position to the end of the video.
			// Count only the position changes we actually received.
			meter.observe(time.Now(), meter.position, o)
			j.search.notePlayback(j.source.Hash, item, *meter)
			if e := j.checkpoint(*item, false); e != nil && err == nil {
				err = e
			}
		}
		j.s.Position = item.Position
		j.s.Duration = item.Duration
	}
	defer end()
	choices := make(chan subtitleChoice, 1)
	dialog, resumeAfterPicker := false, false
	bars := make(chan string, 1)
	checkingBars := false
	attemptedBars := false
	update := func(force bool) {
		if meter.played > 0 && (o.paused || o.seeking) {
			startup = nil
		}
		meter.observe(time.Now(), item.Position, o)
		state, msg := o.state()
		if !force && state == j.s.State && time.Since(lastEmit) < time.Second {
			return
		}
		lastEmit = time.Now()
		j.s.Active = o.initialized && o.restarted
		j.s.Position = item.Position
		j.s.Duration = item.Duration
		j.s.Buffer = nil
		if o.waiting && o.buffer > 0 && o.buffer < 100 {
			b := o.buffer
			j.s.Buffer = &b
		}
		j.publish(state, msg)
	}
	for {
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case sample := <-startup:
			meter.startup = &sample
			startup = nil
		case <-themeChange:
			palette, themeChange = j.themes.snapshot()
			p.set("user-data/takt-theme", palette.colors())
			j.updatePlayerStyle(p)
		case <-lookChange:
			lookChange = j.lookSignal()
			j.updatePlayerStyle(p)
		case choice := <-choices:
			dialog = false
			if choice.err != nil {
				p.send(0, "script-message", "takt-notice", choice.err.Error())
			} else if t := choice.track; t.Attachment != "" {
				existing := 0
				for _, prev := range currentTracks {
					if prev.Attachment == t.Attachment {
						existing = prev.ID
						break
					}
				}
				if existing != 0 {
					p.set("sid", existing)
					p.send(0, "script-message", "takt-imported")
				} else {
					name := j.cfg.attachment(t.Attachment)
					extra[name] = t
					item.Attachments = appendUnique(item.Attachments, t)
					p.send(3, "sub-add", name, "select", t.Name, first(t.Lang, "und"))
				}
			}
			if resumeAfterPicker {
				p.set("pause", false)
			}
		case crop := <-bars:
			checkingBars = false
			p.send(0, "script-message", "takt-crop", crop)
		case <-ticker.C:
			meter.observe(time.Now(), item.Position, o)
			if o.paused && o.initialized {
				o.lastAdvance = time.Now()
			}
			if time.Since(o.lastAdvance) > 55*time.Second {
				out.reconnect = started
				out.paused = o.paused
				return out, errors.New("No playable data for 55 seconds. Retry or choose another source")
			}
			if started && (!o.paused || !savedOnPause) && time.Since(lastWrite) > 5*time.Second {
				if err = j.checkpoint(*item, false); err != nil {
					return out, err
				}
				lastWrite = time.Now()
				savedOnPause = o.paused
			}
			if o.initialized && o.restarted && !attemptedBars && !checkingBars && item.Controls.Scale == "Trim" && item.Controls.Crop == "" && o.width > 0 && o.height > 0 {
				attemptedBars = true
				checkingBars = true
				pos := item.Position
				if pos < 6 && item.Duration > 35 {
					pos = 10
				}
				go func(w, h int) { bars <- detectBars(ctx, stream, pos, w, h) }(o.width, o.height)
			}
		case msg, ok := <-p.messages:
			if !ok {
				if started {
					return out, nil
				}
				return out, errors.New("Player closed while opening this file")
			}
			if msg.Request == 1 && msg.Error != "success" {
				return out, errors.New("mpv rejected the media stream")
			}
			if msg.Request == 3 {
				if msg.Error == "success" {
					p.send(0, "script-message", "takt-imported")
				} else {
					p.send(0, "script-message", "takt-notice", "Subtitle unavailable")
				}
				continue
			}
			if msg.Request == 2 {
				tracks := parseTracks(msg.Data, extra)
				p.selectTracks(tracks, item, prefs)
				for i, key := range []string{"pause", "time-pos", "duration", "track-list", "current-edition", "paused-for-cache", "cache-buffering-state", "seeking", "user-data/takt-controls", "user-data/takt-file", "width", "height", "user-data/takt-import"} {
					p.send(0, "observe_property", i+1, key)
				}
				o.initialized = true
				p.set("pause", stayPaused)
				p.send(0, "script-message", "takt-ready")
				continue
			}
			switch msg.Event {
			case "file-loaded":
				extra = j.addTrackFiles(p, item, ext)
				p.send(2, "get_property", "track-list")
			case "playback-restart":
				o.restarted = true
				o.lastAdvance = time.Now()
				update(true)
			case "end-file":
				if msg.Reason == "stop" || msg.Reason == "quit" {
					return out, nil
				}
				if endedCleanly(msg.Reason, item.Position, item.Duration) {
					item.Finished = true
					item.Position = item.Duration
					return out, nil
				}
				if msg.Reason == "eof" && item.Duration == 0 && started {
					return out, nil
				}
				out.reconnect = started
				out.paused = o.paused
				return out, errors.New("The stream ended unexpectedly. Your last position is saved")
			case "shutdown":
				return out, nil
			case "property-change":
				if len(msg.Data) == 0 || string(msg.Data) == "null" {
					continue
				}

				switch msg.Name {
				case "time-pos":
					var t float64
					if json.Unmarshal(msg.Data, &t) != nil || t < 0 {
						continue
					}
					if !started && item.Position > 2 && t < .1 {
						continue
					}
					if math.Abs(t-item.Position) > .001 {
						savedOnPause = false
						o.lastAdvance = time.Now()
					}
					item.Position = t
					if !started {
						started = true
						if err = j.checkpoint(*item, true); err != nil {
							return out, err
						}
					}
				case "duration":
					json.Unmarshal(msg.Data, &item.Duration)
				case "width":
					json.Unmarshal(msg.Data, &o.width)
				case "height":
					json.Unmarshal(msg.Data, &o.height)
				case "current-edition":
					json.Unmarshal(msg.Data, &item.Edition)
				case "track-list":
					savedOnPause = false
					tracks := parseTracks(msg.Data, extra)
					if len(tracks) > 0 {
						currentTracks = tracks
						item.Audio = selectedTrack(tracks, "audio")
						item.Sub = selectedTrack(tracks, "sub")
						item.SubOff = item.Sub == nil
					}
				case "pause":
					json.Unmarshal(msg.Data, &o.paused)
					savedOnPause = false
					if o.paused && started {
						if err = j.checkpoint(*item, false); err != nil {
							return out, err
						}
					}
				case "paused-for-cache":
					json.Unmarshal(msg.Data, &o.waiting)
				case "cache-buffering-state":
					json.Unmarshal(msg.Data, &o.buffer)
				case "seeking":
					json.Unmarshal(msg.Data, &o.seeking)
				case "user-data/takt-controls":
					var controls Controls
					if json.Unmarshal(msg.Data, &controls) == nil && controls.Scale != "" {
						if controls.Scale != item.Controls.Scale {
							attemptedBars = false
						}
						savedOnPause = false
						item.Controls = controls
					}
				case "user-data/takt-import":
					var requested float64
					if json.Unmarshal(msg.Data, &requested) != nil || requested <= 0 || dialog || !havePicker() {
						continue
					}
					dialog = true
					resumeAfterPicker = !o.paused
					p.set("pause", true)
					go func() { choices <- j.cfg.pickSubtitle(ctx) }()
				case "user-data/takt-file":
					var next int
					if json.Unmarshal(msg.Data, &next) == nil && next != item.File.ID {
						if _, ok := findFile(item.Files, next); ok || next == -1 {
							out.next = next
							return out, nil
						}
					}
				}
				update(false)
			}
		}
	}
}
