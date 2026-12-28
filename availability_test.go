package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

func (j *Jackett) observed(hash string, title Title) (Tracks, *Evidence) {
	return j.sourceEvidence(Source{Hash: hash, public: true}, title)
}

func TestAvailabilityWithoutAdding(t *testing.T) {
	engine := &testEngine{entries: map[string]torrentStatus{
		exampleHash:             {Hash: exampleHash, Peers: 5, Files: videos("personal.mkv")},
		strings.Repeat("3", 40): {Hash: strings.Repeat("3", 40), Peers: 52},
	}}
	a := makeAppWithEngine(t, engine)
	id := token()
	a.search.remember(id, Source{Hash: exampleHash, Magnet: exampleMagnet}, Title{})
	other := token()
	a.search.remember(other, Source{Hash: strings.Repeat("2", 40), Download: "private"}, Title{})
	check := func(body string) *httptest.ResponseRecorder {
		root := "http://" + a.cfg.Listen
		req := httptest.NewRequest("POST", root+"/api/availability", strings.NewReader(body))
		req.Header.Set("Origin", root)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		a.routes().ServeHTTP(rec, req)
		return rec
	}
	res := check(fmt.Sprintf(`{"ids":[%q,%q]}`, id, other))
	var rows []availabilityRow
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &rows) != nil || len(rows) != 2 {
		t.Fatal(res.Body)
	}
	for _, v := range rows {
		if v.ID == id && (v.Evidence == nil || v.Evidence.Peers != 5 || !v.Evidence.Metadata) || v.ID == other && v.Evidence != nil {
			t.Fatalf("bad observation %+v", v)
		}
	}
	for _, token := range []string{"private", "personal", exampleHash, "magnet:"} {
		if strings.Contains(res.Body.String(), token) {
			t.Error("private data returned")
		}
	}
	for _, request := range []string{`{"ids":[]}`, `{"ids":["` + exampleHash + `"]}`, `{"url":"http://127.0.0.1/"}`, `{"ids":[` + strings.Repeat(`"bad",`, 15) + `"` + id + `"]}`} {
		if check(request).Code != 400 {
			t.Error("unbounded check", request)
		}
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if len(engine.entries) != 2 || len(engine.drops) > 0 {
		t.Fatal("check modified engine")
	}
}

func TestEvidenceExpiresAndFollowsFile(t *testing.T) {
	var j Jackett
	files := playlist(videos("Film.S01E01.mkv", "Film.S01E02.mkv"))
	m := &Media{FileID: files[0].ID, Width: 1920, Tracks: []Track{{Lang: "eng", Kind: "audio"}}}
	j.noteInspection(exampleHash, files, m)
	j.noteTorrent(torrentStatus{Hash: exampleHash, Peers: 19, Files: files})
	tracks, ev := j.observed(exampleHash, Title{Episode: 1, Season: 1, OriginalLang: "en"})
	if !tracks.Inspected || len(tracks.Audio) != 1 || tracks.Audio[0].Kind != "Original" || ev.Peers != 19 {
		t.Fatal(tracks, ev)
	}
	j.observations[exampleHash].recent.Seen -= 121000
	for _, title := range []Title{{Episode: 2, Season: 1}, {}, {Episode: 1, Season: 2}} {
		tr, ev := j.observed(exampleHash, title)
		if tr.Inspected || ev != nil {
			t.Fatal("stale or different episode", tr, ev)
		}
	}
}

func TestScrapeEligibility(t *testing.T) {
	endpoint := publicTrackers[0]
	magnet := exampleMagnet + "&tr=" + endpoint
	for _, s := range []Source{
		{Magnet: magnet}, {public: true, Magnet: magnet + "?passkey=private"},
		{public: true, Magnet: exampleMagnet + "&tr=udp://127.0.0.1:123/announce"},
		{public: true, Magnet: magnet + "/other"},
	} {
		if len(advertised(s)) != 0 {
			t.Error("unexpected probe endpoint")
		}
	}
	for _, ip := range []string{"127.0.0.1", "169.254.169.254", "10.87.0.2", "::1", "fc00::1", "::ffff:192.168.58.9", "100.65.0.1", "198.18.0.1", "192.0.2.1", "224.0.0.1", "255.255.255.255"} {
		if publicAddress(netip.MustParseAddr(ip)) {
			t.Error("allowed non-public destination", ip)
		}
	}
	for _, key := range []string{"8:announce%d:%s", "13:announce-listll%d:%see"} {
		for _, marker := range []string{"", "7:privatei0e", "7:privatei1e", "7:private1:x"} {
			data := []byte("d" + fmt.Sprintf(key, len(endpoint), endpoint) + "4:infod4:name1:x" + marker + "ee")
			allowed := marker == "" || marker == "7:privatei0e"
			if (len(publicAnnounces(data)) > 0) != allowed {
				t.Errorf("private flag %q", marker)
			}
		}
	}
}

func TestCheckBoundsAndZero(t *testing.T) {
	var j Jackett
	src := Source{Hash: exampleHash, Magnet: exampleMagnet}
	for _, u := range publicTrackers {
		src.Magnet += "&tr=" + u
	}
	calls := 0
	run := func(ctx context.Context, endpoint, hash string) (int, error) {
		calls++
		if _, ok := ctx.Deadline(); !ok || hash != exampleHash || !slices.Contains(publicTrackers, endpoint) {
			t.Fatal("probe parameters")
		}
		if calls < 3 {
			return 0, noScrape
		}
		return 0, nil
	}
	ctx := t.Context()
	j.remember("private", src, Title{})
	if _, err := j.check(ctx, "private", run); err == nil || calls != 0 {
		t.Error("checked private source")
	}
	src.public = true
	j.remember("public", src, Title{})
	v, err := j.check(ctx, "public", run)
	if err != nil || calls != 2 || v.Seeds != nil || v.Result != "unavailable" {
		t.Fatal(v, err, calls)
	}
	j.check(ctx, "public", run)
	if calls != 2 {
		t.Fatal("no negative cache")
	}
	j.observations[exampleHash].recent.Scraped -= 301000
	v, err = j.check(ctx, "public", run)
	if err != nil || calls != 3 || v.Seeds == nil || *v.Seeds != 0 || v.Result != "count" {
		t.Fatal(v, err, calls)
	}
}

type fakeUDP struct {
	sent    []byte
	damaged bool
}

func TestMetadataDoesNotRefreshOldPeers(t *testing.T) {
	var j Jackett
	data := []byte("d4:infod4:name1:xee")
	h, err := torrentHash(data)
	if err != nil {
		t.Fatal(err)
	}
	j.remember("row", Source{Hash: h, Torrent: data, public: true}, Title{})
	j.noteTorrent(torrentStatus{Hash: h, Peers: 6, Files: videos("Film.mkv")})
	j.observations[h].recent.Seen -= 121000
	v, err := j.check(t.Context(), "row", nil)
	if err != nil || v == nil || v.Peers != 0 || !v.Metadata {
		t.Fatal("metadata revived old peers", v, err)
	}
}

func (s *fakeUDP) Write(b []byte) (int, error) { s.sent = bytes.Clone(b); return len(b), nil }
func (s *fakeUDP) Read(b []byte) (int, error) {
	copy(b, s.sent[8:16])
	if len(s.sent) == 16 {
		if binary.BigEndian.Uint64(s.sent) != 0x41727101980 || binary.BigEndian.Uint32(b) != 0 {
			return 0, noScrape
		}
		binary.BigEndian.PutUint64(b[8:], 77)
		return 16, nil
	}
	if len(s.sent) != 36 || binary.BigEndian.Uint64(s.sent) != 77 || binary.BigEndian.Uint32(b) != 2 || hex.EncodeToString(s.sent[16:]) != exampleHash {
		return 0, noScrape
	}
	if s.damaged {
		b[7] ^= 1
	}
	binary.BigEndian.PutUint32(b[8:], 123)
	binary.BigEndian.PutUint32(b[12:], 456)
	return 20, nil
}
func TestUDPScrape(t *testing.T) {
	if n, e := udpScrape(&fakeUDP{}, exampleHash); e != nil || n != 123 {
		t.Fatal(n, e)
	}
	if _, e := udpScrape(&fakeUDP{damaged: true}, exampleHash); e == nil {
		t.Fatal("accepted mismatched transaction")
	}
}

func TestMultipleDownloadsPreserveIdentity(t *testing.T) {
	var server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/dl/unavailable":
			http.Error(w, "missing", 502)
		case "/dl/wrong":
			w.Header().Set("Location", "magnet:?xt=urn:btih:"+strings.Repeat("9", 40))
			w.WriteHeader(302)
		case "/dl/good":
			w.Header().Set("Location", exampleMagnet)
			w.WriteHeader(302)
		default:
			t.Error("wrong route")
		}
	}))
	defer server.Close()
	j := Jackett{base: server.URL}
	for _, p := range []string{"unavailable", "wrong", "good", "good"} {
		j.remember("one", Source{Hash: exampleHash, Name: "Signal", Download: server.URL + "/dl/" + p}, Title{})
	}
	s, _ := j.lookup("one")
	got, err := j.download(t.Context(), s)
	if len(s.alternatives) != 2 || err != nil || got.Magnet == "" || got.Hash != exampleHash || len(got.alternatives) != 0 {
		t.Fatal("failed fallback", err)
	}
	j.mu.Lock()
	h := j.handles["one"]
	h.expires = time.Now().Add(-1)
	j.handles["one"] = h
	j.mu.Unlock()
	if _, err := j.lookup("one"); err == nil {
		t.Fatal("expired handle accepted")
	}
}

func TestOneRecentMetadataReceipt(t *testing.T) {
	var j Jackett
	old := Source{Download: "ticket", public: true}
	j.remember("row", old, Title{})
	j.remember("other", old, Title{})
	j.resolved("row", Source{Hash: exampleHash, Magnet: exampleMagnet, public: true})
	j.resolved("row", Source{Hash: strings.Repeat("3", 40), Magnet: "mismatch"})
	got, err := j.lookup("row")
	if err != nil || got.Hash != exampleHash || got.Magnet != exampleMagnet {
		t.Fatal(got, err)
	}
	if other, _ := j.lookup("other"); other.Hash != "" || other.Magnet != "" {
		t.Fatal("crossed tickets")
	}
	j.lastFetch.expires = time.Now().Add(-1)
	j.prune()
	if original, _ := j.lookup("row"); original.Hash != exampleHash || original.Download != "ticket" || original.Magnet != "" || j.lastFetch != nil {
		t.Fatal("bad expiry")
	}
}
