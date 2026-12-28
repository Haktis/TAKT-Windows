package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// A control-plane fixture only. Tests never contact a live torrent service.
type testEngine struct {
	mu      sync.Mutex
	entries map[string]torrentStatus
	drops   []string
	files   []File
}

func (e *testEngine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/torrents" {
		http.NotFound(w, r)
		return
	}
	var req struct{ Action, Hash, Link, Data string }
	json.NewDecoder(r.Body).Decode(&req)
	e.mu.Lock()
	defer e.mu.Unlock()
	switch req.Action {
	case "list":
		all := []torrentStatus{}
		for _, v := range e.entries {
			all = append(all, v)
		}
		json.NewEncoder(w).Encode(all)
	case "add":
		src, _ := magnetSource(req.Link)
		v := torrentStatus{Hash: src.Hash, Data: req.Data, Files: e.files}
		e.entries[src.Hash] = v
		json.NewEncoder(w).Encode(v)
	case "get":
		json.NewEncoder(w).Encode(e.entries[req.Hash])
	case "drop":
		e.drops = append(e.drops, req.Hash)
		delete(e.entries, req.Hash)
		fmt.Fprint(w, "{}")
	default:
		http.Error(w, "unknown action", 400)
	}
}
func makeAppWithEngine(t *testing.T, server *testEngine) *App {
	t.Helper()
	ts := httptest.NewServer(server)
	t.Cleanup(ts.Close)
	c := privateConfig(t)
	c.TorrServer = ts.URL
	return testApp(t, c)
}

func TestSessionReplacement(t *testing.T) {
	engine := &testEngine{entries: map[string]torrentStatus{}, files: videos("S01E01.mkv", "S01E02.mkv")}
	other := strings.Repeat("a", 40)
	engine.entries[other] = torrentStatus{Hash: other, Data: "private", Files: engine.files}
	a := makeAppWithEngine(t, engine)
	one, err := a.open(Open{Magnet: exampleMagnet})
	if err != nil {
		t.Fatal(err)
	}
	ready := func(s Session) bool { return s.State == "awaiting selection" }
	first := await(t, a, 3*time.Second, ready)
	if first.Selected != 0 || first.ID != one.ID {
		t.Fatal("wanted a picker")
	}
	if _, err := a.act(Action{ID: one.ID, Op: "play", File: 7777}); err == nil {
		t.Fatal("allowed unknown file")
	}
	second, err := a.open(Open{Magnet: "magnet:?xt=urn:btih:" + other})
	if err != nil || one.ID == second.ID {
		t.Fatal("replacement", err)
	}
	if _, err := a.act(Action{ID: one.ID, Op: "cancel"}); err == nil {
		t.Error("accepted a stale callback")
	}
	next := await(t, a, 3*time.Second, ready)
	if next.ID != second.ID || next.Revision <= first.Revision {
		t.Error("stale state")
	}
	if _, err := a.act(Action{ID: next.ID, Op: "cancel"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.act(Action{ID: next.ID, Op: "retry"}); err == nil {
		t.Error("retried a dismissed session")
	}
	a.shutdown()
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if !slices.Equal(engine.drops, []string{exampleHash}) || engine.entries[other].Data != "private" {
		t.Error("touched another session", engine.drops)
	}
}

func TestMetadataCancellationAndOwnership(t *testing.T) {
	engine := &testEngine{entries: map[string]torrentStatus{}}
	a := makeAppWithEngine(t, engine)
	s, err := a.open(Open{Magnet: exampleMagnet})
	if err != nil {
		t.Fatal(err)
	}
	await(t, a, 3*time.Second, func(s Session) bool { return s.Message == "Reading torrent metadata" })
	engine.mu.Lock()
	engine.entries[exampleHash] = torrentStatus{Hash: exampleHash, Data: "someone else"}
	engine.mu.Unlock()
	if _, err := a.act(Action{ID: s.ID, Op: "cancel"}); err != nil {
		t.Fatal(err)
	}
	a.shutdown()
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if len(engine.drops) > 0 {
		t.Fatal("dropped replacement torrent")
	}
}

func TestMissingSourcePreservesHistory(t *testing.T) {
	files := videos("Cut A.mkv", "Cut B.mkv")
	engine := &testEngine{entries: map[string]torrentStatus{}, files: files[1:]}
	a := makeAppWithEngine(t, engine)
	src, _ := magnetSource(exampleMagnet)
	item := Item{Key: fileKey(exampleHash, files[0]), File: files[0], Title: Title{Kind: "movie", Name: "Signal"}, Files: files, Position: 497.81}
	if err := a.db.save(item, &src); err != nil {
		t.Fatal(err)
	}
	if _, err := a.open(Open{History: item.Key}); err != nil {
		t.Fatal(err)
	}
	failed := await(t, a, 3*time.Second, func(s Session) bool { return s.State == "failed" })
	if failed.Active || !strings.Contains(failed.Message, "missing") {
		t.Fatalf("expected missing file, got %v", failed)
	}
	retry, err := a.act(Action{ID: failed.ID, Op: "retry"})
	if err != nil || retry.ID == failed.ID {
		t.Fatal("retry", err)
	}
	await(t, a, 3*time.Second, func(s Session) bool { return s.State == "failed" })
	saved, _, err := a.db.get(item.Key)
	if err != nil || saved.Position != item.Position || saved.File.Path != item.File.Path {
		t.Error("lost the original position")
	}
}

func TestReconnectSSE(t *testing.T) {
	c := privateConfig(t)
	a := testApp(t, c)
	server := httptest.NewUnstartedServer(nil)
	c.Listen = server.Listener.Addr().String()
	a.cfg = c
	server.Config.Handler = a.routes()
	server.Start()
	defer server.Close()
	client := http.Client{Timeout: 4 * time.Second}
	read := func() Session {
		resp, err := client.Get(server.URL + "/api/events")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		input := bufio.NewScanner(resp.Body)
		if !input.Scan() || !strings.HasPrefix(input.Text(), "id: ") {
			t.Fatal("no SSE id")
		}
		var s Session
		if !input.Scan() || json.Unmarshal([]byte(strings.TrimPrefix(input.Text(), "data: ")), &s) != nil {
			t.Fatal("no event data")
		}
		return s
	}
	one := read()
	a.mu.Lock()
	a.publishLocked(Session{ID: "last", State: "paused", Active: true, Position: 701})
	a.mu.Unlock()
	two := read()
	if one.State != "idle" || two.ID != "last" || two.Position != 701 || !two.Active || two.Revision <= one.Revision {
		t.Fatal("lost paused snapshot on reconnect")
	}
}

func TestCacheSettingIsExplicit(t *testing.T) {
	var cache int64
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action string
			Sets   struct {
				CacheSize   int64
				DisableUPNP bool
			}
		}
		json.NewDecoder(r.Body).Decode(&req)
		if req.Action == "set" && req.Sets.DisableUPNP {
			cache = req.Sets.CacheSize
		}
		fmt.Fprint(w, `{"CacheSize":1048576,"DisableUPNP":true}`)
	}))
	defer ts.Close()
	e := Engine{ts.URL}
	if err := e.configureCache(t.Context(), 4); err != nil || cache != 4<<30 {
		t.Error("cache update", cache, err)
	}
	u, _ := url.Parse(e.playURL(exampleHash, 4))
	if u.Path != "/play/"+exampleHash+"/4" {
		t.Fatal(u)
	}
}

func TestInspectorDelayLimits(t *testing.T) {
	server := &testEngine{entries: map[string]torrentStatus{}, files: videos("Signal.mkv")}
	app := makeAppWithEngine(t, server)
	current, err := app.open(Open{Magnet: exampleMagnet, Inspect: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.act(Action{ID: current.ID, Op: "cancel"})
	for _, pair := range [][2]float64{{-.501, 0}, {.501, 0}, {0, -2.001}, {0, 2.001}} {
		_, err := app.act(Action{ID: current.ID, Op: "play", File: 1, AudioDelay: &pair[0], SubDelay: &pair[1]})
		if err == nil || err.Error() != "Track delay out of range" {
			t.Errorf("delay pair %v yielded %v", pair, err)
		}
	}
}
