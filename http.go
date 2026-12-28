package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed all:web/build
var site embed.FS

func send(w http.ResponseWriter, x any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(x)
}
func bad(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	send(w, map[string]string{"error": err.Error()})
}
func reply[T any](w http.ResponseWriter, res T, err error) {
	if err != nil {
		bad(w, err)
		return
	}
	send(w, res)
}
func readBody(w http.ResponseWriter, r *http.Request, x any) bool {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		bad(w, errors.New("Expected a JSON request"))
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 160<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(x) != nil || dec.Decode(&struct{}{}) != io.EOF {
		bad(w, errors.New("Check the submitted values"))
		return false
	}
	return true
}
func (a *App) boundary(next http.Handler) http.Handler {
	origin := "http://" + a.cfg.Listen
	html, _ := site.ReadFile("web/build/index.html")
	policy := "default-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'; object-src 'none'; img-src 'self' data:; font-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'"
	for _, m := range regexp.MustCompile(`(?s)<script[^>]*>(.*?)</script>`).FindAllSubmatch(html, -1) {
		sum := sha256.Sum256(m[1])
		policy += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		o := r.Header.Get("Origin")
		if r.Host != a.cfg.Listen || (o != "" && o != origin) || (r.Method != "GET" && r.Method != "HEAD" && o != origin) ||
			!oneOf(r.Header.Get("Sec-Fetch-Site"), "", "none", "same-origin") {
			http.Error(w, "Local requests only", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/portable", a.portableStatus)
	if a.cfg.portable != nil {
		mux.HandleFunc("POST /api/portable", a.savePortable)
		mux.HandleFunc("GET /changelog", serveChanges)
	}
	files, _ := fs.Sub(site, "web/build")
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("GET /theme.css", func(w http.ResponseWriter, _ *http.Request) {
		t, _ := a.themes.snapshot()
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, t.stylesheet())
	})
	icon, _ := fs.ReadFile(files, "takt.svg")
	mux.HandleFunc("GET /takt.svg", func(w http.ResponseWriter, _ *http.Request) {
		t, _ := a.themes.snapshot()
		w.Header().Set("Content-Type", "image/svg+xml")
		replacer := strings.NewReplacer(velvet.Base, t.Base, velvet.Border, t.Border, velvet.Text, t.Text, velvet.Accent, t.Accent, velvet.Hot, t.Hot)
		replacer.WriteString(w, string(icon))
	})
	mux.HandleFunc("GET /api/events", a.events)
	mux.HandleFunc("GET /api/status", a.status)
	mux.HandleFunc("POST /api/ru-account", a.ruAccount)
	mux.HandleFunc("POST /api/route", a.routeAction)
	mux.HandleFunc("POST /api/test-indexer", a.routeAction)
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) { s, _ := a.snapshot(); send(w, s) })
	mux.HandleFunc("GET /api/history", func(w http.ResponseWriter, r *http.Request) { items, err := a.db.list(); reply(w, items, err) })
	mux.HandleFunc("GET /api/preferences", func(w http.ResponseWriter, r *http.Request) { send(w, a.db.prefs(r.URL.Query().Get("id"))) })
	mux.HandleFunc("POST /api/preferences", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Reset bool        `json:"reset"`
			ID    string      `json:"id"`
			Prefs Preferences `json:"prefs"`
		}
		display := a.db.prefs("")
		v.Prefs = Preferences{Design: display.Design, UIMode: display.UIMode, UIScale: display.UIScale, Curvature: display.Curvature}
		if readBody(w, r, &v) {
			if v.Reset && v.ID != "" {
				_, err := a.db.Exec("DELETE FROM preferences WHERE key=?", v.ID)
				reply(w, a.db.prefs(""), err)
			} else {
				err := a.db.setPrefs(v.ID, v.Prefs)
				if err == nil && v.ID == "" {
					a.refreshLook()
				}
				reply(w, v.Prefs, err)
			}
		}
	})
	mux.HandleFunc("POST /api/link", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Key   string `json:"key"`
			Title Title  `json:"title"`
		}
		if !readBody(w, r, &v) {
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.state.Active || !oneOf(v.Title.Kind, "movie", "series") || v.Title.Name == "" {
			bad(w, errors.New("Choose a title while playback is stopped"))
			return
		}
		item, _, err := a.db.get(v.Key)
		if err != nil {
			bad(w, errors.New("History item not found"))
			return
		}
		item.Title = v.Title
		reply(w, item, a.db.save(item, nil))
	})
	mux.HandleFunc("GET /api/poster", a.poster)
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		out, err := a.cfg.catalog(r.Context(), q.Get("kind"), clean(q.Get("q"), 160), a.db.prefs("").Language, integer(q.Get("page")))
		reply(w, out, err)
	})
	mux.HandleFunc("GET /api/tagline", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		send(w, map[string]string{"tagline": a.cfg.tagline(r.Context(), q.Get("id"), q.Get("kind"), a.db.prefs("").Language)})
	})
	mux.HandleFunc("GET /api/themes", func(w http.ResponseWriter, _ *http.Request) { send(w, desktopThemes(a.cfg.themeDir)) })
	mux.HandleFunc("GET /api/detail", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := a.cfg.detail(r.Context(), q.Get("id"), q.Get("kind"), a.db.prefs("").Language, integer(first(q.Get("season"), "1")))
		reply(w, v, err)
	})
	mux.HandleFunc("POST /api/sources", a.sources)
	mux.HandleFunc("POST /api/peers", a.scanPeers)
	mux.HandleFunc("POST /api/release-info", a.releaseInfo)
	mux.HandleFunc("POST /api/availability", a.availability)
	mux.HandleFunc("POST /api/swarms", a.swarms)
	mux.HandleFunc("POST /api/check-swarm", a.checkSwarm)
	mux.HandleFunc("POST /api/open", func(w http.ResponseWriter, r *http.Request) {
		var req Open
		if readBody(w, r, &req) {
			s, err := a.open(req)
			reply(w, s, err)
		}
	})
	mux.HandleFunc("POST /api/action", func(w http.ResponseWriter, r *http.Request) {
		var ac Action
		if readBody(w, r, &ac) {
			s, err := a.act(ac)
			reply(w, s, err)
		}
	})
	mux.HandleFunc("POST /api/upload", a.upload)
	mux.HandleFunc("POST /api/subtitles", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Title Title  `json:"title"`
			Lang  string `json:"lang"`
		}
		if readBody(w, r, &v) {
			rows, err := a.cfg.findSub(r.Context(), v.Title, clean(v.Lang, 10))
			reply(w, a.issueOffers(rows), err)
		}
	})
	mux.HandleFunc("POST /api/download-sub", func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			Ticket string `json:"ticket"`
		}
		if readBody(w, r, &m) {
			candidate, ok := a.lookupOffer(m.Ticket)
			if !ok {
				bad(w, errors.New("This match expired. Search for subtitles again"))
				return
			}
			t, err := a.cfg.onlineSub(r.Context(), candidate)
			reply(w, t, err)
		}
	})
	return a.boundary(mux)
}
func (a *App) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, torrentLimit+(64<<10))
	file, info, err := r.FormFile("file")
	if err != nil {
		bad(w, errors.New("Choose a file up to 8 MiB"))
		return
	}
	defer file.Close()
	if strings.EqualFold(filepath.Ext(info.Filename), ".torrent") {
		b, err := limited(file, torrentLimit)
		hash, metaErr := torrentHash(b)
		if err != nil || metaErr != nil {
			bad(w, errors.New("Unrecognized .torrent file"))
			return
		}
		var title Title
		if raw := r.PostFormValue("title"); raw != "" {
			if len(raw) > 160<<10 || json.Unmarshal([]byte(raw), &title) != nil ||
				!oneOf(title.Kind, "movie", "series") || title.Name == "" {
				bad(w, errors.New("Choose a catalogue title or open the file from Home"))
				return
			}
		}
		s, err := a.open(Open{source: Source{Torrent: b, Hash: hash, Name: clean(info.Filename, 250)}, Title: title, Inspect: true})
		reply(w, s, err)
		return
	}
	t, err := a.cfg.importSub(file, info.Filename, "")
	reply(w, t, err)
}
func (a *App) status(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	type summary struct {
		Cache int64 `json:"CacheSize"`
	}
	var c summary
	done := make(chan bool, 1)
	go func() { done <- a.engine.request(ctx, "/settings", map[string]string{"action": "get"}, &c) == nil }()
	idx, network, err := a.search.discover(ctx)
	a.cfg.networkStatus(ctx, &network)
	var why string
	if err != nil {
		why = err.Error()
	}
	ok := <-done
	_, mpvErr := exec.LookPath(a.cfg.MPV)
	_, probeErr := exec.LookPath(mediaTool("ffprobe"))
	send(w, map[string]any{"network": network, "catalog": a.cfg.provider(), "engine": ok, "cache": c.Cache, "target": a.cfg.CacheGiB,
		"mpv": mpvErr == nil, "probe": probeErr == nil, "indexers": idx, "jackett": a.cfg.Jackett, "jackettIssue": why, "subProvider": a.cfg.subtitleProvider()})
}
func (a *App) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	rc := http.NewResponseController(w)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	var sessionChange, themeChange <-chan struct{}
	for {
		rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if sessionChange == nil {
			s, changed := a.snapshot()
			sessionChange = changed
			b, _ := json.Marshal(s)
			if _, err := fmt.Fprintf(w, "id: %d\ndata: %s\n\n", s.Revision, b); err != nil {
				return
			}
		}
		if themeChange == nil {
			t, changed := a.themes.snapshot()
			themeChange = changed
			b, _ := json.Marshal(map[string]any{"name": t.Name, "scheme": t.Scheme, "colors": t.colors()})
			if _, err := fmt.Fprintf(w, "event: theme\ndata: %s\n\n", b); err != nil {
				return
			}
		}
		if rc.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-a.ctx.Done():
			return
		case <-sessionChange:
			sessionChange = nil
		case <-themeChange:
			themeChange = nil
		case <-ticker.C:
			sessionChange = nil
		}
	}
}
func (a *App) sources(w http.ResponseWriter, r *http.Request) {
	var s Search
	if !readBody(w, r, &s) {
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	rc := http.NewResponseController(w)
	enc := json.NewEncoder(w)
	emit := func(b Batch) error {
		rc.SetWriteDeadline(time.Now().Add(8 * time.Second))
		if err := enc.Encode(b); err != nil {
			return err
		}
		return rc.Flush()
	}
	if err := a.search.search(r.Context(), s, a.db.prefs(s.Title.ID), emit); err != nil {
		emit(Batch{Error: err.Error()})
	}
}
func (a *App) poster(w http.ResponseWriter, r *http.Request) {
	u := posterURL(r.URL.Query().Get("id"))
	if u == "" {
		http.NotFound(w, r)
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), "GET", u, nil)
	res, err := a.cfg.catalogueHTTP().Do(req)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer res.Body.Close()
	b, err := limited(res.Body, 4<<20)
	typ := http.DetectContentType(b)
	if err != nil || res.StatusCode != 200 || !oneOf(typ, "image/jpeg", "image/png", "image/webp") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Cache-Control", "private, max-age=604800")
	io.Copy(w, bytes.NewReader(b))
}
