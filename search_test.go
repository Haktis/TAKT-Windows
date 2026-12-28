package main

import (
	"context"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMagnetAndLinks(t *testing.T) {
	raw, _ := hex.DecodeString(exampleHash)
	alt := strings.ToLower(base32.StdEncoding.EncodeToString(raw))
	s, err := magnetSource("magnet:?xt=urn:btih:" + alt + "&tr=udp://tracker.example:50&tr=file:///tmp/bad&dn=Film%20%20Name&ws=https://invalid/")
	if err != nil || s.Hash != exampleHash || s.Name != "Film Name" || strings.Contains(s.Magnet, "file") || strings.Contains(s.Magnet, "ws=") || !strings.Contains(s.Magnet, "tracker.example") {
		t.Fatal(s, err)
	}
	for _, bad := range []string{"magnet:?xt=urn:btih:07", "file:///tmp/media", "https://example.test/a?xt=urn:btih:" + exampleHash, exampleMagnet + strings.Repeat("b", 65000), "magnet:?xt=urn:btih:../../etc"} {
		if _, err := magnetSource(bad); err == nil {
			t.Error("allowed malformed magnet")
		}
	}
	j := Jackett{base: "http://127.0.0.1:9117"}
	if !j.safeLink(j.base + "/dl/foo?abc=1") {
		t.Error("valid download blocked")
	}
	for _, url := range []string{j.base + "/api/password", j.base + "/dl/%2E%2E/config", "http://127.0.0.1:9117@localhost/dl/a", "http://127.0.0.1:8090/dl/something", "file:///dl/movie"} {
		if j.safeLink(url) {
			t.Error("accepted a non-Jackett download")
		}
	}
	if _, ok := j.source(jackettResult{Title: "Mismatched hash", MagnetURI: exampleMagnet, InfoHash: strings.Repeat("1", 40)}); ok {
		t.Error("hash conflict")
	}
}

func TestMatchingAndRanking(t *testing.T) {
	s := Search{Title: Title{Kind: "series", Season: 2, Episode: 5}}
	for name, want := range map[string]bool{
		"Signal S02E05": true, "Signal S02E01-E06": true, "Signal 2x04": false, "Signal S01E05": false, "Signal S02E06": false,
		"Signal S02E06-09": false, "Signal [Сезон 2, Серии: 1-3 из 9]": false,
		"Signal S01-S03": true, "Signal Seasons 3-5": false, "Signal": true,
	} {
		if eligible(name, s) != want {
			t.Error("wrong availability:", name)
		}
	}
	q := Search{Title: Title{Kind: "movie", Year: "2022", Name: "Сигнал", Original: "Signal"}, Cut: "Extended"}
	if eligible("Signal (2021)", q) || eligible("Сигнал [2022] Театральная", q) || !eligible("Signal.2022.Extended", q) || !eligible("Signal", q) {
		t.Error("year or cut filtering")
	}
	if caution("Signal 3D Extended", q, defaults()) == "" || caution("Unrelated Extended", q, defaults()) == "" || caution("Signal Extended", q, defaults()) != "" {
		t.Error("auto-play eligibility")
	}
	p := Preferences{Audio: "rus", Dub: "Студия", Sub: "rus", Packs: true, Wide: true}
	n := 70
	partial := Release{Name: "Signal S02E05 WEB-DL 2160p HEVC", Seeds: &n}
	pack := Release{Name: "Сигнал Сезон 2 (Студия) Blu-Ray 1080p x264 RUS JPN ASS 2.39"}
	score(&partial, p, true)
	score(&pack, p, true)
	if pack.Score <= partial.Score || pack.Quality != "1080p" || pack.Encode != "X264" || pack.Reasons[0] != "Preferred dub" {
		t.Fatalf("bad ranking: %+v", pack)
	}
	n = 0
	score(&partial, p, true)
	unknown := Release{Name: partial.Name}
	score(&unknown, p, true)
	if unknown.Score <= partial.Score {
		t.Error("unknown seed count treated as zero")
	}
}

func TestSearchStream(t *testing.T) {
	const key = "private-value"
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2.0/indexers/all/results/torznab/api", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != key || r.URL.Query().Get("configured") != "true" {
			t.Error("bad indexer request")
		}
		io.WriteString(w, `<indexers><indexer id="one"><title>One</title><language>ru-RU</language></indexer><indexer id="two"><title>Two</title><language>en</language></indexer><indexer id="missing"><title>Missing</title></indexer><indexer id="../bad"><title>Bad</title></indexer></indexers>`)
	})
	mux.HandleFunc("/api/v2.0/indexers/{id}/results", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("Query")
		n := 7
		switch r.PathValue("id") {
		case "one":
			if query != "Сигнал" {
				t.Error("wrong localized name")
			}
		case "two":
			if query != "Signal" {
				t.Error("wrong original name")
			}
			n = 42
		default:
			http.Error(w, key, 500)
			return
		}
		fmt.Fprintf(w, `{"Indexers":[{"Status":1}],"Results":[{"Title":"Signal [2021] 1080p","Seeders":%d,"MagnetUri":%q,"Link":%q},{"Title":"Signal [2020]","InfoHash":"1111111111111111111111111111111111111111"}]}`, n, exampleMagnet+"&tr=https://tracker.example/"+key, "http://"+r.Host+"/dl/item?token="+key)
	})
	mux.HandleFunc("/dl/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "external" {
			http.Redirect(w, r, "https://external.invalid/", 302)
			return
		}
		w.Header().Set("Location", exampleMagnet)
		w.WriteHeader(302)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()
	j := Jackett{base: ts.URL, key: key}
	q := Search{Title: Title{Kind: "movie", Name: "Сигнал", Original: "Signal", Year: "2021"}}
	var last Batch
	merged := map[string]Release{}
	ctx := context.Background()
	err := j.search(ctx, q, defaults(), func(b Batch) error {
		raw, _ := json.Marshal(b)
		if strings.Contains(string(raw), key) || strings.Contains(string(raw), exampleHash) {
			t.Error("private data reached release stream")
		}
		last = b
		for _, r := range b.Releases {
			merged[r.ID] = *r
		}
		return nil
	})
	if err != nil || len(merged) != 1 || last.Total != 3 || last.Done != 3 || last.Failed != 1 || last.Unavailable[0] != "Missing" {
		t.Fatal(last, merged, err)
	}
	for id, r := range merged {
		if len(r.Trackers) != 2 || *r.Seeds != 42 {
			t.Error("failed to merge")
		}
		s, err := j.lookup(id)
		if err != nil || s.Hash != exampleHash {
			t.Error("handle lost")
		}
	}
	if _, err := j.lookup(exampleHash); err == nil {
		t.Error("unissued handle accepted")
	}
	if _, err := j.download(ctx, Source{Download: ts.URL + "/dl/external"}); err == nil {
		t.Error("external redirect permitted")
	}
	m, err := j.download(ctx, Source{Download: ts.URL + "/dl/magnet"})
	if err != nil || m.Hash != exampleHash {
		t.Error("local redirect to magnet failed", err)
	}
}

func TestTorrentIdentity(t *testing.T) {
	// The info bytes are unchanged by tracker metadata or a comment
	// containing something that happens to look like a nested dictionary.
	info := "d6:lengthi7e4:name8:film.mkv6:pieces20:abcdefghijklmnopqrste"
	one, err := torrentHash([]byte("d4:info" + info + "e"))
	two, err2 := torrentHash([]byte("d7:comment7:4:infod4:info" + info + "7:urllistl3:abcee"))
	if err != nil || err2 != nil || one != two || canonicalHash(one) == "" {
		t.Fatal("metadata mismatch", one, two, err, err2)
	}
	for _, bad := range []string{"d4:info", "d4:info0:e", "d4:infodee", "d4:infod8:integersi-ee", "d4:infod99999999999999999999999999999:xee", "d4:info" + info + "4:info" + info + "e", "d4:info" + info + "ejunk", "d4:infod1:x" + strings.Repeat("l", 800) + strings.Repeat("e", 802)} {
		if _, err := torrentHash([]byte(bad)); err == nil {
			t.Errorf("accepted malformed torrent %q", bad[:min(40, len(bad))])
		}
	}
}
