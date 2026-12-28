package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func TestJoinedTopicFields(t *testing.T) {
	v := trackListing("Продолжительность: 02:43:27Перевод: Профессиональный (дублированный)\nОригинальная аудиодорожка: английскийРежиссер: Проверка\nАудио 4: Dolby Digital Audio Russian 640 kbps", "", ruWebID)
	if !containsAudio(v.Audio, "RUS", "Dub") || !containsAudio(v.Audio, "ENG", "Original") || v.Duration != 9807 {
		t.Fatal(v)
	}
}
func TestTopicFacts(t *testing.T) {
	const disc = "Продолжительность: 02:43:27\nПеревод: Дублированный\nСубтитры: английские, датские, русские, эстонские, финские, немецкие\nАудио 1: TrueHD, 8 ch - Английский\nАудио 2: DTS-HD MA - Немецкий\nАудио 4: AC3, 6 ch - Русский\nВидео: HEVC, 3840x2160"
	for _, site := range []string{"rutor", "noname-club", ruWebID} {
		v := trackListing(disc, "en", site)
		if !containsAudio(v.Audio, "RUS", "Dub") || !containsAudio(v.Audio, "ENG", "Original") || containsAudio(v.Audio, "DEU", "Dub") || len(v.Subs) != 6 || v.Duration != 9807 || v.Codec != "HEVC" {
			t.Fatalf("missing facts for %s: %+v", site, v)
		}
	}
	v := trackListing("Перевод: Отсутствует\nЯзык озвучки: Английский\nСубтитры: английские, французские, испанские\nАудио: английский / DTS-HD / 5.1", "en", "noname-club")
	if len(v.Audio) != 1 || v.Audio[0].Lang != "ENG" || len(v.Subs) != 3 {
		t.Error(v)
	}
	v = trackListing("Аудио #1: Русский, DTS-HD | Дублированный |\nАудио #2: English, Original\nСубтитры: Русские (форсированные, полные), украинские (полные), английские (полные, SDH)", "en", "rutor")
	if !containsAudio(v.Audio, "RUS", "Dub") || len(v.Subs) != 3 || strings.Join(v.Subs[0].Types, "/") != "Forced/Full" || strings.Join(v.Subs[2].Types, "/") != "Full/SDH" {
		t.Error(v)
	}
	v = trackListing("Перевод: Дублированный\nСубтитры: Отсутствуют\nАудио 1: Английский", "en", "noname-club")
	if !v.NoSubs || len(v.Subs) != 0 || containsAudio(v.Audio, "RUS", "Dub") {
		t.Error(v)
	}
}
func containsAudio(in []AudioHint, lang, kind string) bool {
	for _, a := range in {
		if a.Lang == lang && a.Kind == kind {
			return true
		}
	}
	return false
}

func TestTopicBoundaries(t *testing.T) {
	for _, invalid := range []string{
		`{"Site":"rutracker-web","ID":"123"}`,
		`{"Site":"https://nnmclub.to","ID":"123"}`,
		`{"Site":"noname-club","ID":"1&user=test"}`,
		`{"Site":"rutor","ID":"../another"}`,
	} {
		if serveTopic(strings.NewReader(invalid), io.Discard) == nil {
			t.Error("invalid topic accepted")
		}
	}
	i := Indexer{ID: "noname-club", Type: "public"}
	const safe = "https://nnmclub.to/forum/viewtopic.php?t=5878"
	for _, s := range []string{"http://127.0.0.1:4039/", safe + "&token=secret", safe + "#user", "https://nnmclub.to.attacker.invalid/forum/viewtopic.php?t=5878", "https://me@nnmclub.to/forum/viewtopic.php?t=5878", "https://nnmclub.to/forum/viewtopic.php?t=../../../", "javascript:void(0)"} {
		if listingFor(i, jackettResult{Details: s}, proxy).address() != "" {
			t.Errorf("accepted %v", s)
		}
	}
	ref := listingFor(i, jackettResult{Details: safe}, proxy)
	if ref.address() != safe {
		t.Error(ref)
	}
	i.Type = "private"
	if listingFor(i, jackettResult{Details: safe}, proxy).address() != "" {
		t.Error("account followed")
	}
	html := `<div class="postbody"><b>Аудио:</b> Русский<br/>Субтитры: английские<blockquote>Аудио: JPN</blockquote></div><div class="postbody">Субтитры: RUS</div>`
	data, _ := charmap.Windows1251.NewEncoder().String(html)
	txt, _ := pageBody([]byte(data), ref)
	v := trackListing(txt, "en", ref.site)
	if len(v.Audio) != 1 || v.Audio[0].Lang != "RUS" || len(v.Subs) != 1 || v.Subs[0].Lang != "ENG" {
		t.Error(txt, v)
	}
}

type pageTransport func(*http.Request) (*http.Response, error)

func (f pageTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestListingCache(t *testing.T) {
	c := newListings(Config{Proxy: "http://proxy.invalid:8080"})
	hits := 0
	c.clients[proxy].Transport = pageTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://rutor.info/torrent/123/" || req.Header.Get("Cookie") != "" {
			t.Error(req.URL)
		}
		hits++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`<table id="details"><tr><td>Аудио: Русский<br>Субтитры: Французские</td></tr></table>`))}, nil
	})
	for range 2 {
		v, err := c.load(context.Background(), listingRef{site: "rutor", id: "123", via: proxy}, nil)
		if err != nil || !strings.Contains(v.text, "Русский") {
			t.Error(v, err)
		}
	}
	if hits != 1 {
		t.Error("cache miss")
	}
}

func TestLocalReleaseFixtures(t *testing.T) {
	dir := os.Getenv("TAKT_LISTING_FIXTURES")
	if dir == "" {
		t.Skip("optional locally collected public track listings")
	}
	for _, f := range []string{"details-634508", "details-634604", "details-1010714", "nnm", "nnm-b", "nnm-c"} {
		b, e := os.ReadFile(filepath.Join(dir, f+".html"))
		if e != nil {
			t.Fatal(e)
		}
		ref := listingRef{site: "rutor"}
		if strings.HasPrefix(f, "nnm") {
			ref.site = "noname-club"
		}
		txt, hash := pageBody(b, ref)
		v := trackListing(txt, "en", ref.site)
		t.Log(f, v.Duration, v.Audio, len(v.Subs), v.NoSubs, hash != "")
		if len(v.Audio) < 1 || v.Duration < 9800 || v.Duration > 9900 {
			t.Error("incomplete page", f)
		}
		if f == "details-634508" || f == "nnm" {
			if !containsAudio(v.Audio, "RUS", "Dub") || len(v.Subs) < 14 {
				t.Error("missing dub or subtitles", v)
			}
		}
		if f == "nnm-b" && (!v.NoSubs || len(v.Subs) != 0) || f == "nnm-c" && (len(v.Audio) != 1 || v.Audio[0].Lang != "ENG") {
			t.Error(v)
		}
	}
}

func TestReleasePageRouting(t *testing.T) {
	for _, trial := range []struct {
		route  string
		status int
		retry  bool
	}{
		{auto, 502, true}, {auto, 403, false}, {auto, 429, false}, {auto, 200, false}, {direct, 502, false},
	} {
		c := newListings(Config{Proxy: "http://proxy.invalid:8080"})
		idx := Indexer{ID: "rutor", Type: "public", Direct: true, Proxy: true, Automatic: true, Route: Route{Search: trial.route}}
		ref := listingFor(idx, jackettResult{Details: "https://rutor.info/torrent/123/"}, direct)
		tries := 0
		c.clients[direct].Transport = pageTransport(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: trial.status, Body: io.NopCloser(strings.NewReader("no info"))}, nil
		})
		c.clients[proxy].Transport = pageTransport(func(req *http.Request) (*http.Response, error) {
			tries++
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`<div id="details">Аудио: Русский</div>`))}, nil
		})
		v, err := c.load(t.Context(), ref, nil)
		if (tries == 1) != trial.retry || (err == nil) != trial.retry || (trial.retry && !strings.Contains(v.text, "Русский")) {
			t.Errorf("route %s status %d: attempts=%d, error=%v", trial.route, trial.status, tries, err)
		}
	}
}
