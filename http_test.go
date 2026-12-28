package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func TestHTTPBoundaryAndPrivateHistory(t *testing.T) {
	c := privateConfig(t)
	c.TMDBKey = "private-token"
	a := testApp(t, c)
	app := a.routes()
	root := "http://" + c.Listen
	call := func(method, path, origin, site, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, root+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		return w
	}
	for _, tc := range []struct {
		method, path, origin, site, body string
		status                           int
	}{
		{"GET", "/api/session", "https://elsewhere.test", "same-origin", "", 403},
		{"GET", "/api/session", "", "cross-site", "", 403},
		{"GET", "/api/session", "", "same-origin", "", 200},
		{"POST", "/api/open", "", "", "{}", 403},
		{"POST", "/api/open", root, "", "{} {}", 400},
		{"POST", "/api/open", root, "", `{"url":"file:///tmp/bad"}`, 400},
		{"POST", "/api/open", root, "", `{"magnet":"https://elsewhere"}`, 400},
		{"POST", "/api/preferences", root, "", `{"id":"me","prefs":{"scale":"unknown"}}`, 400},
		{"GET", "/api/catalog?kind=movie", "", "", "", 400},
		{"GET", "/api/poster?id=other", "", "", "", 404},
	} {
		if code := call(tc.method, tc.path, tc.origin, tc.site, tc.body).Code; code != tc.status {
			t.Errorf("%+v => %d", tc, code)
		}
	}
	wrong := httptest.NewRequest("GET", "http://elsewhere.test/api/session", nil)
	w := httptest.NewRecorder()
	app.ServeHTTP(w, wrong)
	if w.Code != 403 {
		t.Error("incorrect host accepted")
	}
	html := call("GET", "/", "", "none", "")
	if html.Code != 200 || !strings.Contains(html.Header().Get("Content-Security-Policy"), "sha256-") || !strings.Contains(html.Body.String(), "[TAKT]") {
		t.Fatal("embedded application missing or CSP unenforced")
	}
	files := videos("S01E01.mkv", "S01E02.mkv", "S01E03.mkv")
	item := Item{Key: fileKey(exampleHash, files[0]), File: files[0], Files: files, Title: fileTitle(Title{}, files[0], exampleHash)}
	src := Source{Hash: exampleHash, Magnet: exampleMagnet + "&tr=https://tracker.example/private-token", Torrent: []byte("private-token")}
	if err := a.db.save(item, &src); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"/api/history", "/api/preferences", "/api/session"} {
		result := call("GET", endpoint, "", "", "").Body.String()
		if strings.Contains(result, "private-token") || strings.Contains(result, "magnet:") {
			t.Fatal("credential reached", endpoint)
		}
	}
	items, err := a.db.list()
	if err != nil || len(items) != 1 || len(items[0].Files) != 1 || items[0].Files[0].ID != files[1].ID {
		t.Error("missing next", err)
	}
	data, _ := json.Marshal(map[string]any{"key": item.Key, "title": Title{Kind: "series", ID: "tt1234567", Name: "Signal", Season: 1, Episode: 1}})
	if w = call("POST", "/api/link", root, "same-origin", string(data)); w.Code != 200 {
		t.Fatal("link", w.Body)
	}
	linked, source, err := a.db.get(item.Key)
	if err != nil || linked.Title.Name != "Signal" || len(linked.Files) != 3 || source.Magnet != src.Magnet {
		t.Error("link lost file or source", err)
	}
	p := defaults()
	p.Audio = "rus"
	p.Resolution = "2160"
	if err := a.db.setPrefs("", p); err != nil {
		t.Fatal(err)
	}
	local := defaults()
	local.Dub = "Studio"
	local.Audio = "jpn"
	if err := a.db.setPrefs(linked.Title.ID, local); err != nil {
		t.Fatal(err)
	}
	one, two := a.db.prefs(linked.Title.ID), a.db.prefs("unrelated")
	if one.Audio != "jpn" || one.Resolution != "2160" || two.Audio != "rus" || two.Dub != "" {
		t.Error("preferences leaked")
	}
	call("POST", "/api/preferences", root, "", `{"id":"tt1234567","reset":true}`)
	if a.db.prefs(linked.Title.ID) != p {
		t.Error("reset series preferences")
	}
}

const srtSample = "1\r\n00:01:05,100 --> 00:01:08,510\r\nПривет\r\n"

func TestSubtitleImport(t *testing.T) {
	c := privateConfig(t)
	for _, tc := range []struct{ name, contents, codec string }{
		{"sample.ru.srt", srtSample, "srt"},
		{"../series.vtt", "\ufeffWEBVTT\n\n01:10.000 --> 01:14.000 align:left\nText\n", "vtt"},
		{"sample.ass", "[Events]\nDialogue: 0,0:00:02.03,0:00:05.00,Default,,0,0,0,,Text\n", "ass"},
		{"sample.ssa", "[Events]\nDialogue: Marked=0,0:00:02.03,0:00:05.00,Default,,0,0,0,,Text\n", "ssa"},
	} {
		track, err := c.importSub(strings.NewReader(tc.contents), tc.name, "")
		if err != nil || track.Codec != tc.codec || strings.Contains(track.Name, "/") || !strings.HasSuffix(track.Attachment, "."+tc.codec) {
			t.Errorf("failed %s: %v", tc.name, err)
			continue
		}
		if info, err := os.Stat(c.attachment(track.Attachment)); err != nil || info.Mode().Perm() != 0600 {
			t.Error("attachment mode")
		}
	}
	for _, invalid := range []string{"empty", "00:00:01,010 --> broken\nText\n", "00:00:01,010 --> 00:00:01,000\nText\n", "00:00:01,010 --> 00:00:03,000\n\n", "\x00" + srtSample} {
		if _, err := c.importSub(strings.NewReader(invalid), "invalid.srt", ""); err == nil {
			t.Error("accepted invalid subtitle", invalid)
		}
	}
	if c.attachment("../private.srt") != "" {
		t.Error("path traversal")
	}
	enc, err := charmap.Windows1251.NewEncoder().String(srtSample)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	f, _ := m.CreateFormFile("file", "Signal.ru.srt")
	f.Write([]byte(enc))
	m.Close()
	a := testApp(t, c)
	req := httptest.NewRequest("POST", "http://"+c.Listen+"/api/upload", &body)
	req.Header.Set("Origin", "http://"+c.Listen)
	req.Header.Set("Content-Type", m.FormDataContentType())
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	var track Track
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &track) != nil || track.Lang != "rus" {
		t.Fatal("failed upload", w.Body)
	}
	b, err := os.ReadFile(c.attachment(track.Attachment))
	if err != nil || !strings.Contains(string(b), "Привет") {
		t.Error("lost Cyrillic", err)
	}
}

func TestUploadTitleContext(t *testing.T) {
	title := Title{ID: "tt1234567", Name: "Signal", SearchName: "Сигнал & #", Kind: "series", Season: 1, Episode: 2}
	c := privateConfig(t)
	c.TorrServer = "http://127.0.0.1:1"
	a := testApp(t, c)
	for _, valid := range []bool{false, true} {
		var body bytes.Buffer
		m := multipart.NewWriter(&body)
		field, _ := json.Marshal(title)
		if !valid {
			field = []byte(`{"kind":"bad"}`)
		}
		m.WriteField("title", string(field))
		f, _ := m.CreateFormFile("file", "episode.torrent")
		f.Write([]byte("d4:infod4:name1:xee"))
		m.Close()
		req := httptest.NewRequest("POST", "http://"+c.Listen+"/api/upload", &body)
		req.Header.Set("Origin", "http://"+c.Listen)
		req.Header.Set("Content-Type", m.FormDataContentType())
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if !valid {
			if w.Code != 400 {
				t.Fatal("invalid title", w.Code)
			}
			continue
		}
		var session Session
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &session) != nil || session.Title.Episode != 2 || session.Title.ID != title.ID {
			t.Fatal("lost the episode on import", w.Body)
		}
	}
}

func TestPhosphorPreference(t *testing.T) {
	a := testApp(t, privateConfig(t))
	p := defaults()
	p.Phosphor = "amber"
	if err := a.db.setPrefs("", p); err != nil {
		t.Fatal(err)
	}
	if got := a.db.prefs("title").Phosphor; got != "amber" {
		t.Fatalf("got %q", got)
	}
	p.Phosphor = "unavailable"
	if err := a.db.setPrefs("", p); err == nil {
		t.Error("accepted unknown phosphor")
	}
	if got := a.db.prefs("").Phosphor; got != "amber" {
		t.Fatal("failed write changed the previous value")
	}
}
