package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func privateConfig(t *testing.T) Config {
	t.Helper()
	data := t.TempDir()
	for _, s := range []string{"run", "subtitles"} {
		if err := os.Mkdir(filepath.Join(data, s), 0700); err != nil {
			t.Fatal(err)
		}
	}
	return Config{Data: data, Listen: "127.0.0.1:7470", Runtime: filepath.Join(data, "run"), Catalog: "off", Subtitles: "auto", CacheGiB: 2, TorrServer: "http://127.0.0.1:8090", Jackett: "http://127.0.0.1:9117", themeDir: filepath.Join(data, "desktop-themes")}
}

// Playwright uses the embedded production site without starting tray services.
func TestOfflineUI(t *testing.T) {
	if os.Getenv("TAKT_WEB_FIXTURE") != "1" {
		t.Skip("Started by Playwright")
	}
	c := privateConfig(t)
	c.Listen = "127.0.0.1:17471"
	c.TorrServer, c.Jackett = "http://127.0.0.1:1", "http://127.0.0.1:1"
	c.MPV = "unavailable.exe"
	server := http.Server{Addr: c.Listen, Handler: testApp(t, c).routes(), ReadHeaderTimeout: 4 * time.Second}
	t.Fatal(server.ListenAndServe())
}

func TestWindowsBundle(t *testing.T) {
	base := os.Getenv("TAKT_BUNDLE_TEST")
	if base == "" {
		t.Skip("Set TAKT_BUNDLE_TEST to the extracted folder")
	}
	root, err := filepath.Abs(base)
	if err != nil {
		t.Fatal(err)
	}
	prev := appRoot
	appRoot = root
	defer func() { appRoot = prev }()
	c := privateConfig(t)
	c.portable = &portableSettings{initialized: true}
	c.headless = true
	c.MPV = mediaTool("mpv")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	movie := filepath.Join(c.Data, "Sample 01.mkv")
	if b, err := child(ctx, mediaTool("ffmpeg"), "-v", "error", "-nostdin", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=24:duration=5", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo", "-c:v", "mpeg4", "-c:a", "aac", "-shortest", movie).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v %s", err, b)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/subs/") {
			w.Write([]byte("[]"))
			return
		}
		http.ServeFile(w, r, movie)
	}))
	defer ts.Close()
	engine := Engine{ts.URL}
	m := engine.inspect(ctx, exampleHash, 1)
	if m == nil || m.Width != 320 || len(m.Tracks) == 0 {
		t.Fatalf("probe %+v", m)
	}
	t.Log("Generated and probed video over loopback")
	a := testApp(t, c)
	item := &Item{Title: Title{Name: "Signal"}, Controls: Controls{Volume: 100, Compressor: "Off", Scale: "Fit", SubScale: 1, SubPos: 100}}
	p, err := launch(ctx, c, item)
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	j := job{App: a}
	j.setupPlayer(p, item)
	if err = p.send(10, "loadfile", engine.playURL(exampleHash, 1), "replace"); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case msg, ok := <-p.messages:
			if !ok {
				t.Fatal("mpv exited before opening clip")
			}
			if msg.Event == "file-loaded" {
				goto loaded
			}
		case <-ctx.Done():
			t.Fatal("mpv failed to load clip")
		}
	}
loaded:
	p.send(0, "script-message", "takt-ready")
	for _, key := range []string{"TAB", "DOWN", "DOWN", "DOWN", "DOWN", "ENTER", "RIGHT", "ESC", "ESC"} {
		if err = p.send(0, "keypress", key); err != nil {
			t.Fatal(err)
		}
	}
	for {
		p.send(42, "get_property", "user-data/takt-controls")
		select {
		case msg, ok := <-p.messages:
			if !ok {
				t.Fatal("mpv exited during dial test")
			}
			if msg.Request != 42 {
				continue
			}
			var state Controls
			if json.Unmarshal(msg.Data, &state) == nil && state.SubDelay > .04 && state.SubDelay < .06 {
				goto sampler
			}
			time.Sleep(75 * time.Millisecond)
		case <-ctx.Done():
			t.Fatal("mpv Lua controls did not change subtitle delay")
		}
	}
sampler:
	t.Log("Named pipe, native Lua dial, subtitle timing and both returns passed")
	worker := a.search.sampler
	if _, err = worker.sample(ctx, []peerRequest{}); err != nil {
		t.Fatal("sampler", err)
	}
	t.Log("Peer sampler answered an empty batch")
}
