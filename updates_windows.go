package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type trayStatus struct {
	text string
	busy bool
	next *upgrade
}

type trayUpdates struct {
	mu           sync.Mutex
	state        trayStatus
	app          *App
	ctx          context.Context
	client       *http.Client
	stop, notify func()
}

func newTrayUpdates(ctx context.Context, app *App, stop context.CancelFunc) *trayUpdates {
	u := &trayUpdates{app: app, ctx: ctx, stop: stop, client: updateHTTP(app.cfg.portable)}
	u.state.text = "Not checked"
	statusFile := filepath.Join(app.cfg.Data, "update-failed")
	if _, err := os.Stat(statusFile); err == nil {
		u.state.text = "Update failed · previous build restored"
		os.Remove(statusFile)
	}
	return u
}

func (u *trayUpdates) snapshot() trayStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}
func (u *trayUpdates) idle() bool {
	s, _ := u.app.snapshot()
	return oneOf(s.State, "idle", "ended")
}
func (u *trayUpdates) set(state trayStatus) {
	u.mu.Lock()
	u.state = state
	u.mu.Unlock()
	u.notify()
}
func (u *trayUpdates) begin(v *upgrade, text string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state.busy || u.ctx.Err() != nil || (v != nil && u.state.next != v) {
		return false
	}
	u.state = trayStatus{busy: true, text: text, next: v}
	u.notify()
	return true
}
func (u *trayUpdates) configured() bool {
	p := u.app.cfg.portable
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.initialized
}
func (u *trayUpdates) poll() {
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-u.ctx.Done():
			return
		case <-timer.C:
			if !u.configured() {
				timer.Reset(30 * time.Second)
				continue
			}
			u.check()
			timer.Reset(6 * time.Hour)
		}
	}
}
func (u *trayUpdates) check() {
	if !u.begin(nil, "Checking…") {
		return
	}
	go func() {
		if !u.configured() {
			u.set(trayStatus{text: "Choose a route first"})
			return
		}
		v, err := checkRelease(u.ctx, u.client, currentVersion())
		switch {
		case err != nil:
			u.set(trayStatus{text: "Check unavailable"})
		case v == nil:
			u.set(trayStatus{text: "Up to date"})
		default:
			u.set(trayStatus{text: "Available " + v.version, next: v})
		}
	}()
}
func (u *trayUpdates) install(v *upgrade) {
	if v == nil || !u.idle() || !u.begin(v, "Downloading…") {
		return
	}
	go func() {
		stage, err := v.download(u.ctx, u.client, appRoot, func(n int) {
			text := fmt.Sprintf("Downloading %d%%", n)
			if n == 100 {
				text = "Verifying…"
			}
			u.set(trayStatus{text: text, busy: true, next: v})
		})
		if err != nil {
			u.set(trayStatus{text: "Download failed", next: v})
			return
		}
		// A film can start during the download. Never interrupt it.
		u.app.mu.Lock()
		defer u.app.mu.Unlock()
		if !oneOf(u.app.state.State, "idle", "ended") || u.ctx.Err() != nil {
			os.RemoveAll(stage)
			u.set(trayStatus{text: "Update after playback", next: v})
			return
		}
		if err = startPatch(stage, os.Getpid(), v.version); err != nil {
			os.RemoveAll(stage)
			u.set(trayStatus{text: "Update failed", next: v})
			return
		}
		u.set(trayStatus{text: "Restarting…", busy: true})
		u.stop()
	}()
}
