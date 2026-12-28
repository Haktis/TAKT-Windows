package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func await(t *testing.T, a *App, d time.Duration, match func(Session) bool) Session {
	t.Helper()
	timeout := time.After(d)
	for {
		s, change := a.snapshot()
		if match(s) {
			return s
		}
		if s.State == "failed" {
			t.Fatalf("session failed: %s", s.Message)
		}
		select {
		case <-change:
		case <-timeout:
			t.Fatalf("timed out, state=%+v", s)
		}
	}
}
func testApp(t *testing.T, c Config) *App {
	t.Helper()
	db, err := database(filepath.Join(c.Data, "takt.db"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := newApp(ctx, c, db)
	t.Cleanup(func() { cancel(); a.shutdown(); db.Close() })
	return a
}

const exampleHash = "0123456789abcdef0123456789abcdef01234567"
const exampleMagnet = "magnet:?xt=urn:btih:" + exampleHash
