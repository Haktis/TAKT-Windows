package main

import (
	"context"
	"math"
	"time"
)

const playbackTTL = 15 * time.Minute

// PlaybackEvidence is local to this TAKT process and the selected file. It
// describes a past viewing window, not a bandwidth test or a playback promise.
type PlaybackEvidence struct {
	At        int64            `json:"at"`
	PlayedMS  int64            `json:"playedMs"`
	WaitMS    int64            `json:"waitMs"`
	VideoSize int64            `json:"videoSize"`
	Duration  int              `json:"duration,omitempty"`
	Startup   *startupTransfer `json:"startup,omitempty"`
}

type transferCounter struct {
	at    time.Time
	bytes int64
}

type startupTransfer struct {
	Bytes  int64 `json:"bytes"`
	Millis int64 `json:"millis"`
}

// Use the status already obtained by ensure() and a single read-only
// loopback request. Only an engine entry owned by this job has a safe
// baseline. Averaging the real byte delta includes prefetch and slow start.
func (j *job) measureStartup(ctx context.Context) <-chan startupTransfer {
	start := j.counter
	if start.at.IsZero() || time.Since(start.at) >= 10*time.Second {
		return nil
	}
	engine, hash, owner, search := j.engine, j.source.Hash, j.owner, j.search
	result := make(chan startupTransfer, 1)
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(10*time.Second - time.Since(start.at)):
		}
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		t, err := engine.get(ctx, hash)
		if err != nil || ctx.Err() != nil || t.Data != owner || canonicalHash(t.Hash) != hash {
			return
		}
		elapsed := time.Since(start.at)
		search.noteTorrent(t)
		if t.Useful > start.bytes && elapsed < 12*time.Second {
			result <- startupTransfer{Bytes: t.Useful - start.bytes, Millis: elapsed.Milliseconds()}
		}
	}()
	return result
}

type playbackMeter struct {
	last               time.Time
	observed           time.Time
	position           float64
	advancing, waiting bool
	played, waited     time.Duration
	startup            *startupTransfer
}

// Measure progress from mpv's media clock. Initial load, a user pause and
// refilling the buffer after a seek are not mid-stream stalls. The regular
// player tick keeps the cache timer running even when time-pos stops firing.
func (m *playbackMeter) observe(at time.Time, pos float64, o observation) {
	if !o.initialized || !o.restarted || o.paused || o.seeking {
		m.last = time.Time{}
		m.advancing = false
		return
	}
	if !m.last.IsZero() {
		elapsed, delta := at.Sub(m.last), pos-m.position
		switch {
		case elapsed < 0 || elapsed > 3*time.Second:
			// Don't count a suspended machine or a stalled event loop.
			m.advancing = false
		case m.waiting && m.advancing:
			m.waited += elapsed
			m.observed = at
		case delta < 0 || delta > 2.5*elapsed.Seconds()+0.25:
			// Some players publish the new position before the seeking flag.
			m.advancing = false
		case !m.waiting && !o.waiting && delta > 0:
			m.played += time.Duration(delta * float64(time.Second))
			m.advancing = true
			m.observed = at
		}
	}
	m.last, m.position, m.waiting = at, pos, o.waiting
}

func (j *Jackett) notePlayback(hash string, item *Item, m playbackMeter) {
	hash = canonicalHash(hash)
	if m.played < time.Second || hash == "" || time.Since(m.observed) > playbackTTL {
		return
	}
	f, ok := findFile(item.Files, item.File.ID)
	if !ok || !sameFile(f, item.File) {
		return
	}
	p := PlaybackEvidence{
		At: m.observed.UnixMilli(), PlayedMS: m.played.Milliseconds(), WaitMS: m.waited.Milliseconds(),
		VideoSize: f.Length, Duration: max(0, int(math.Round(item.Duration))),
		Startup: m.startup,
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	o := j.observationLocked(hash)
	o.files = item.Files
	if o.played == nil {
		o.played = make(map[int]PlaybackEvidence)
	}
	o.played[f.ID] = p
}
