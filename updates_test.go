package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func releaseFixture(tag string) publishedBuild {
	return publishedBuild{Tag: tag, Assets: []releaseAsset{
		{ID: 1, Name: packageName, State: "uploaded", Size: 42, Digest: "sha256:" + strings.Repeat("a", 64)},
		{ID: 2, Name: packageName + ".sig", State: "uploaded", Size: 64},
	}}
}
func TestPortableReleaseOrder(t *testing.T) {
	draft := releaseFixture("v4.0.0")
	draft.Draft = true
	r := []publishedBuild{draft, releaseFixture("v1.0.0-beta.2"), releaseFixture("v1.0.0-beta.10"), {Tag: "v3.0.0"}, releaseFixture("..")}
	if latest := newestRelease(r, "v1.0.0-beta.1"); latest == nil || latest.version != "v1.0.0-beta.10" || latest.authenticated(make([]byte, 64)) {
		t.Fatal("bad upgrade candidate")
	}
	if newestRelease(r, "v1.0.0") != nil {
		t.Fatal("downgrade offered")
	}
}
func TestPortableUpdateRejectsBadPayloads(t *testing.T) {
	for _, name := range []string{"TAKT/../outside", "TAKT/data/network.json", "TAKT/runtime/../../data/secret", "TAKT/runtime/C:extra", "TAKT/runtime/dir\\entry", "other.exe"} {
		dir := t.TempDir()
		path := filepath.Join(dir, "bad.zip")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		writer := zip.NewWriter(f)
		w, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, "no")
		writer.Close()
		f.Close()
		if err := unpackUpdate(t.Context(), path, dir); err == nil || err.Error() != "unexpected update content" {
			t.Fatalf("path %q: %v", name, err)
		}
	}
}

// Feed the actual packaged archive through the same HTTP, signature and
// extraction path as the tray, with network access replaced by local files.
func stageFixture(t *testing.T, root, archive string) string {
	t.Helper()
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	size, err := io.Copy(h, f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	build := releaseFixture(currentVersion())
	build.Assets[0].Size = size
	build.Assets[0].Digest = fmt.Sprintf("sha256:%x", h.Sum(nil))
	payload, _ := json.Marshal([]publishedBuild{build})
	client := &http.Client{Transport: pageTransport(func(req *http.Request) (*http.Response, error) {
		var body io.ReadCloser
		switch req.URL.Path {
		case "/repositories/1515556249/releases":
			body = io.NopCloser(strings.NewReader(string(payload)))
		case "/repositories/1515556249/releases/assets/2":
			body, err = os.Open(archive + ".sig")
		case "/repositories/1515556249/releases/assets/1":
			body, err = os.Open(archive)
		default:
			t.Fatal("unexpected release route", req.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: body}, err
	})}
	v, err := checkRelease(t.Context(), client, "v0.0.0")
	if err != nil || v == nil {
		t.Fatal("signed offer", err)
	}
	wrong := *v
	wrong.version = "v10.0.0"
	sig, _ := os.ReadFile(archive + ".sig")
	if wrong.authenticated(sig) {
		t.Fatal("signature accepted under a different version")
	}
	pct := 0
	stage, err := v.download(t.Context(), client, root, func(n int) { pct = n })
	if err != nil || pct != 100 {
		t.Fatal("download", pct, err)
	}
	return stage
}

func TestSignedArchive(t *testing.T) {
	if file := os.Getenv("TAKT_SIGNED_ARCHIVE"); file != "" {
		stageFixture(t, t.TempDir(), file)
	}
}

func TestPortableDisplay(t *testing.T) {
	c := privateConfig(t)
	c.portable = &portableSettings{initialized: true}
	a := testApp(t, c)
	if _, err := a.db.Exec("INSERT INTO preferences(key,value) VALUES('',?)", []byte("{\"phosphor\":\"amber\"}")); err != nil {
		t.Fatal(err)
	}
	p := a.db.prefs("")
	if p.Design != "projector" || p.UIMode != "" || p.UIScale != 100 || p.Curvature != 100 {
		t.Fatal(p)
	}
	j := job{App: a}
	if j.playerStyle()["inks"].(map[string]string)["accent"] != stocks["amber"].Accent {
		t.Fatal("projector palette")
	}
	change := a.lookSignal()
	p.Design, p.UIMode, p.UIScale, p.Curvature = "classic", "minimal", 75, 60
	request := func(p Preferences) int {
		b, _ := json.Marshal(map[string]any{"prefs": p})
		r := httptest.NewRequest(http.MethodPost, "http://"+c.Listen+"/api/preferences", strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://"+c.Listen)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w.Code
	}
	if request(p) != 200 {
		t.Fatal("save display")
	}
	select {
	case <-change:
	default:
		t.Fatal("no live display change")
	}
	style := j.playerStyle()
	if style["design"] != "classic" || style["uiMode"] != "minimal" || style["uiScale"] != 75 || style["inks"].(map[string]string)["accent"] != velvet.Accent {
		t.Fatal(style)
	}
	for _, k := range []string{"design", "uiMode", "uiScale", "curvature"} {
		bad := p
		switch k {
		case "design":
			bad.Design = "invalid"
		case "uiMode":
			bad.UIMode = "invalid"
		case "uiScale":
			bad.UIScale = 5
		case "curvature":
			bad.Curvature = 500
		}
		if request(bad) != 400 || a.db.prefs("") != p {
			t.Fatal(k)
		}
	}
}

func TestUpdateBodyCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := releaseBody(ctx, updateHTTP(&portableSettings{initialized: true}), 0); err == nil {
		t.Fatal("ignored cancellation")
	}
}
