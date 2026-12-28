package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"time"
)

// Scanning a whole season is opt-in. Probe one file at a time, accepting
// a Play, Stop or new selection even if ffprobe is waiting on a slow peer.
func (j *job) selectFile(selected int, why string) (Action, error) {
	j.s.Checked = map[int]*Media{}
	defer func() { j.s.Checking = 0; j.s.Checked = nil; j.s.Probe = nil }()
	var queue []File
	var task string
	if selected != 0 {
		f, _ := findFile(j.s.Files, selected)
		queue = append(queue, f)
	}
	for {
		var complete chan *Media
		ctx, cancel := context.WithCancel(j.ctx)
		if len(queue) > 0 {
			f := queue[0]
			queue = queue[1:]
			if err := j.ensure(f); err != nil {
				cancel()
				return Action{}, err
			}
			j.s.Checking = f.ID
			hash := j.source.Hash
			cached := j.search.prefetched(hash, f)
			useHeader := cached != nil && (task == "" || task == "inspect" && j.s.Checked[f.ID] == nil)
			if useHeader {
				j.s.Checked = maps.Clone(j.s.Checked)
				j.s.Checked[f.ID] = cached
				j.s.Probe = j.s.Checked[j.s.Selected]
				j.s.Checking = 0
			}
			prev := j.s.Checked[f.ID]
			ready := make(chan *Media, 1)
			complete = ready
			go func(task string) {
				if task == "cues" && prev != nil {
					ready <- j.engine.checkCues(ctx, hash, prev)
					return
				}
				if task != "measure" || prev == nil || prev.Width == 0 {
					var m *Media
					if useHeader {
						// Embedded channels are already known. Collect sidecars and
						// personal imports without blocking the first selection screen.
						v := *cached
						v.Tracks = append(v.Tracks[:len(v.Tracks):len(v.Tracks)], j.engine.external(ctx, hash, f.ID)...)
						m = &v
					} else {
						m = j.engine.inspect(ctx, hash, f.ID)
					}
					if ctx.Err() == nil {
						for _, t := range j.db.imports(fileKey(hash, f)) {
							if _, err := os.Stat(j.cfg.attachment(t.Attachment)); err == nil {
								m.Tracks = append(m.Tracks, t)
							}
						}
					}
					ready <- m
					return
				}
				updated := *prev
				updated.Crop = estimatePicture(ctx, j.engine.playURL(hash, f.ID), prev)
				describeCrop(updated.Crop, &updated)
				updated.Measured = true
				ready <- &updated
			}(task)
		} else {
			j.s.Checking = 0
		}
		j.publish("awaiting selection", first(why, "Choose a file"))
		select {
		case <-j.ctx.Done():
			cancel()
			return Action{}, j.ctx.Err()
		case m := <-complete:
			cancel()
			// Before FFprobe reads from the stream TorrServer may know only
			// candidate addresses. Capture actual connections after the read.
			// This asks the loopback engine for status, never for more pieces.
			statusCtx, stop := context.WithTimeout(j.ctx, 400*time.Millisecond)
			if status, err := j.engine.get(statusCtx, j.source.Hash); err == nil {
				j.noteConnections(status)
			}
			stop()
			j.search.noteInspection(j.source.Hash, j.s.Files, m)
			j.s.Checked = maps.Clone(j.s.Checked)
			j.s.Checked[m.FileID] = m
			j.s.Probe = j.s.Checked[j.s.Selected]
			if j.s.Probe != nil {
				why = "Select tracks or play with your preferences"
			}
			task = ""
		case ac := <-j.actions:
			cancel()
			if ac.Op == "play" {
				ac.measure = j.s.Checked[ac.File]
				return ac, nil
			}
			queue = nil
			task = ""
			if ac.Op == "stopscan" {
				continue
			}
			j.s.Selected = ac.File
			j.s.Probe = j.s.Checked[ac.File]
			f, _ := findFile(j.s.Files, ac.File)
			switch ac.Op {
			case "scan":
				for _, v := range j.s.Files {
					if v.Extra || v.Episode < 1 || v.Season != f.Season {
						continue
					}
					if m := j.s.Checked[v.ID]; m == nil || m.Warning != "" {
						queue = append(queue, v)
					}
				}
			case "inspect", "measure", "cues":
				queue = []File{f}
				task = ac.Op
			}
		}
	}
}

// Probe a few short windows only on explicit request. Require agreement
// across separated samples before suggesting a crop for a feature film.
func estimatePicture(ctx context.Context, stream string, m *Media) string {
	if m == nil || m.Duration < 1 {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 27*time.Second)
	defer cancel()
	var crop string
	for _, pos := range []float64{m.Duration * .17, m.Duration * .58} {
		v := detectBars(ctx, stream, pos, m.Width, m.Height)
		if v == "" || crop != "" && v != crop {
			return ""
		}
		crop = v
	}
	return crop
}
func describeCrop(crop string, media *Media) {
	var w, h, x, y int
	if n, _ := fmt.Sscanf(crop, "%dx%d+%d+%d", &w, &h, &x, &y); n == 4 && h > 0 && w > 0 {
		media.PictureWidth = w
		media.PictureHeight = h
	}
}
