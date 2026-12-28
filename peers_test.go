package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPeerLimits(t *testing.T) {
	valid := Source{Hash: exampleHash, Magnet: exampleMagnet, public: true}
	if target, ok := valid.sampleTarget(); !ok || target.Hash != exampleHash {
		t.Fatal("public hash not accepted")
	}
	for _, bad := range []Source{
		{Hash: exampleHash, Magnet: exampleMagnet},
		{Hash: exampleHash, Download: "private", public: true},
		{Hash: exampleHash, Magnet: exampleMagnet + "&tr=https://example.com/passkey/announce", public: true},
		{Hash: exampleHash, Magnet: exampleMagnet + "&tr=https://example.com/announce?key=h", public: true},
		{Hash: exampleHash, Magnet: exampleMagnet, Torrent: []byte("private"), public: true},
		{Hash: exampleHash, alternatives: []Source{valid}},
	} {
		if _, ok := bad.sampleTarget(); ok {
			t.Errorf("ineligible source sampled")
		}
	}
	if v, ok := (Source{Hash: exampleHash, Magnet: exampleMagnet + "&tr=udp://127.0.0.1:1000/announce", public: true}).sampleTarget(); !ok || len(v.Trackers) != 0 {
		t.Fatal(v, ok)
	}
}
func TestPeerService(t *testing.T) {
	a := testApp(t, privateConfig(t))
	j := a.search
	j.guard = func(context.Context) string { return direct }
	j.sampler = &peerSampler{gate: make(chan struct{}, 1), command: func() *exec.Cmd {
		return exec.Command("python3", "-I", "-c", "import json,sys\nfor line in sys.stdin:\n print(json.dumps([dict(hash=v['hash'],peers=3,seeds=2,senders=2,metadata=True,bytes=1000000 if v.get('speed') else 0,millis=500 if v.get('speed') else 0,files=[dict(id=1,path='movie.mkv',length=100000000)]) for v in json.loads(line)]),flush=True)")
	}}
	id := token()
	j.remember(id, Source{Hash: exampleHash, Magnet: exampleMagnet, public: true}, Title{})
	check := func(body string) *httptest.ResponseRecorder {
		root := "http://" + a.cfg.Listen
		req := httptest.NewRequest("POST", root+"/api/peers", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", root)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		return w
	}
	t.Cleanup(j.sampler.close)
	for _, req := range []string{`{"ids":[]}`, `{"ids":["fake"],"hash":"test"}`, `{"ids":["secret","secret2"],"speed":true}`, `{"ids":["fake"],"speed":true}`} {
		if res := check(req); res.Code != 400 {
			t.Fatalf("bad query %s / %d", req, res.Code)
		}
	}
	for _, speed := range []bool{false, true} {
		res := check(fmt.Sprintf(`{"ids":[%q],"speed":%t}`, id, speed))
		var got []peerResult
		if json.Unmarshal(res.Body.Bytes(), &got) != nil || len(got) != 1 || got[0].Sample == nil || got[0].Sample.Seeds != 2 || got[0].Sample.VideoSize != 100000000 || speed != (got[0].Sample.Rate == 2000000) {
			t.Fatalf("wrong results %v", res.Body)
		}
		if strings.Contains(res.Body.String(), exampleHash) || strings.Contains(res.Body.String(), "mkv") {
			t.Fatal("identity leak")
		}
	}
	j.mu.Lock()
	j.observations[exampleHash].sample.At = now() - 181000
	j.mu.Unlock()
	_, v := j.observed(exampleHash, Title{})
	if v == nil || v.Live == nil || v.Live.Peers != 0 || v.Live.At != 0 || v.Live.Rate != 2000000 {
		t.Error("stale live result")
	}
	j.guard = func(context.Context) string { return "unknown" }
	if res := check(fmt.Sprintf(`{"ids":[%q]}`, id)); res.Code != 400 {
		t.Error("unguarded scan")
	}
}
func TestResolvePublicTicketForPeers(t *testing.T) {
	endpoint := publicTrackers[0]
	data := []byte(fmt.Sprintf("d8:announce%d:%s4:infod4:name1:xee", len(endpoint), endpoint))
	hash, err := torrentHash(data)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write(data)
	}))
	defer server.Close()
	j := &Jackett{base: server.URL}
	src := Source{Download: server.URL + "/dl/one"}
	j.remember("account", src, Title{})
	if err := j.resolveForPeers(t.Context(), "account"); err == nil || calls.Load() != 0 {
		t.Fatal("contacted private ticket")
	}
	src.public = true
	j.remember("ticket", src, Title{})
	if _, _, ok := j.sampleFor("ticket", false); ok || calls.Load() != 0 {
		t.Fatal("ordinary browsing redeemed a ticket")
	}
	if err := j.resolveForPeers(t.Context(), "ticket"); err != nil {
		t.Fatal(err)
	}
	if v, _, ok := j.sampleFor("ticket", true); !ok || v.Hash != hash || len(v.Trackers) != 1 || v.Trackers[0] != endpoint || calls.Load() != 1 {
		t.Fatal(v, ok)
	}
	if v, err := j.lookup("ticket"); err != nil || len(v.Torrent) != len(data) {
		t.Fatal("failed to reuse verified ticket")
	}
	for _, tr := range []string{endpoint, "https://example.org/passkey/announce", "udp://tracker.example/announce?key=1"} {
		private := ""
		if tr == endpoint {
			private = "7:privatei1e"
		}
		payload := []byte(fmt.Sprintf("d8:announce%d:%s4:infod4:name1:x%see", len(tr), tr, private))
		digest, _ := torrentHash(payload)
		if _, ok := peerTarget(Source{public: true, Torrent: payload, Hash: digest}); ok {
			t.Error("allowed a private torrent")
		}
	}
}

func TestDiscBandwidthEstimate(t *testing.T) {
	row := &peerReply{Files: playlist([]File{
		{ID: 1, Path: "BDMV/STREAM/00001.m2ts", Length: 7000},
		{ID: 2, Path: "BDMV/STREAM/00002.m2ts", Length: 100},
		{ID: 3, Path: "BDMV/STREAM/00003.m2ts", Length: 570},
	})}
	if file, ok := row.selected(Title{Kind: "movie"}); !ok || file.ID != 1 {
		t.Fatal(file, ok)
	}
	if _, ok := row.selected(Title{Kind: "series", Episode: 2}); ok {
		t.Fatal("guessed an episode")
	}
	row.Files[1].Length = 6500
	if _, ok := row.selected(Title{Kind: "movie"}); ok {
		t.Fatal("guessed between two cuts")
	}
}

func TestSpeedIsSpecificToVideo(t *testing.T) {
	one := Title{Kind: "series", Season: 1, Episode: 1}
	two := Title{Kind: "series", Season: 1, Episode: 2}
	j := &Jackett{}
	j.storeSample(peerReply{
		PeerSample: PeerSample{Metadata: true, Seeds: 4, Peers: 5, Millis: 2000, Bytes: 8 << 20, Senders: 3},
		Hash:       exampleHash, testedFile: 2,
		Files: []File{{ID: 1, Path: "Signal S01E01.mkv", Length: 200 << 20}, {ID: 2, Path: "Signal S01E02.mkv", Length: 400 << 20}},
	})
	_, e1 := j.observed(exampleHash, one)
	_, e2 := j.observed(exampleHash, two)
	if e1 == nil || e2 == nil || e1.Live == nil || e2.Live == nil {
		t.Fatal("missing peer observations")
	}
	a, b := e1.Live, e2.Live
	if a.Seeds != 4 || a.Peers != 5 || a.VideoSize != 200<<20 || a.Millis != 0 || a.Rate != 0 || a.Bytes != 0 || a.Senders != 0 {
		t.Fatalf("reused a sibling's speed: %+v", a)
	}
	if b.Rate != 4<<20 || b.Millis != 2000 || b.Senders != 3 || b.VideoSize != 400<<20 {
		t.Fatalf("lost measured speed: %+v", b)
	}
	src := Source{Hash: exampleHash, Magnet: exampleMagnet, public: true}
	j.remember("one", src, one)
	j.remember("two", src, two)
	if req, hit, ok := j.sampleFor("one", true); !ok || hit != nil || req.File != 1 {
		t.Fatal(req, hit, ok)
	}
	if req, hit, ok := j.sampleFor("two", true); !ok || hit == nil || req.File != 2 {
		t.Fatal(req, hit, ok)
	}
}

func TestEarlySpeedRequestUsesMetadata(t *testing.T) {
	j := &Jackett{sampler: &peerSampler{gate: make(chan struct{}, 1), command: func() *exec.Cmd {
		return exec.Command("python3", "-I", "-c", `import json,sys
for line in sys.stdin:
 v,=json.loads(line)
 assert not v.get("speed") and not v.get("file")
 print(json.dumps([dict(hash=v['hash'],peers=3,seeds=2,metadata=True,files=[dict(id=1,path="Film S01E01.mkv",length=12000000),dict(id=3,path="Film S01E02.mkv",length=23000000)])]),flush=True)`)
	}}}
	defer j.sampler.close()
	src := Source{Hash: exampleHash, Magnet: exampleMagnet, public: true}
	j.remember("two", src, Title{Kind: "series", Season: 1, Episode: 2})
	j.remember("missing", src, Title{Kind: "series", Season: 1, Episode: 4})
	target, _, _ := j.sampleFor("two", true)
	req, err := j.sampleFile(t.Context(), "two", target, j.sampler)
	if err != nil || !req.Speed || req.File != 3 {
		t.Fatal(req, err)
	}
	if req, err := j.sampleFile(t.Context(), "missing", target, j.sampler); err == nil || req.File != 0 {
		t.Fatal("sampled a different episode")
	}
}

func TestParallelSpeedAndVerifiedTracks(t *testing.T) {
	a := testApp(t, privateConfig(t))
	j := a.search
	j.guard = func(context.Context) string { return direct }
	// All four workers must reach the barrier before any one can finish.
	called, release := make(chan struct{}, 4), make(chan struct{})
	j.sampler = samplerPool(func() *exec.Cmd {
		called <- struct{}{}
		<-release
		return exec.Command("python3", "-I", "-c", `import sys,json
for line in sys.stdin:
 v,=json.loads(line)
 assert v.get('speed') and v.get('file')==2
 files=[dict(id=i,path="Pack/E%02d.mkv"%i,length=104857600) for i in [1,2]]
 probe=dict(streams=[dict(codec_type="video",codec_name="hevc",width=1920,height=1080),dict(codec_type="audio",codec_name="aac",tags=dict(language="jpn")),dict(codec_type="subtitle",codec_name="ass",tags=dict(language="rus"))])
 print(json.dumps([dict(hash=v["hash"],metadata=True,files=files,peers=3,seeds=2,millis=500,bytes=2097152,requested=1048576,probe=probe)]),flush=True)`)
	})
	results := make(chan *httptest.ResponseRecorder, 4)
	for n := range 4 {
		hash := fmt.Sprintf("%040x", n+10)
		id := fmt.Sprintf("check%d", n)
		j.remember(id, Source{Hash: hash, Magnet: "magnet:?xt=urn:btih:" + hash, public: true}, Title{Kind: "series", Season: 2, Episode: 2})
		j.storeSample(peerReply{Hash: hash, PeerSample: PeerSample{Metadata: true}, Files: []File{{ID: 1, Path: "Pack/E01.mkv", Length: 100 << 20}, {ID: 2, Path: "Pack/E02.mkv", Length: 100 << 20}}})
		go func() {
			root := "http://" + a.cfg.Listen
			req := httptest.NewRequest("POST", root+"/api/peers", strings.NewReader(fmt.Sprintf(`{"ids":[%q],"speed":true}`, id)))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", root)
			w := httptest.NewRecorder()
			a.routes().ServeHTTP(w, req)
			results <- w
		}()
	}
	for range 4 {
		select {
		case <-called:
		case <-time.After(4 * time.Second):
			close(release)
			t.Fatal("manual checks are serialized")
		}
	}
	close(release)
	for range 4 {
		res := <-results
		var rows []peerResult
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &rows) != nil || len(rows) != 1 || rows[0].Sample == nil || rows[0].Sample.Rate != 4<<20 || rows[0].Sample.Representative != "E02.mkv" || rows[0].FileHints != nil {
			t.Fatalf("bad preview: %v", res.Body)
		}
	}
	hash := fmt.Sprintf("%040x", 10)
	m := j.prefetched(hash, File{ID: 5, Path: "E02.mkv", Length: 100 << 20})
	if m == nil || m.FileID != 5 || len(m.Tracks) != 2 || m.Tracks[0].Lang != "jpn" || m.Tracks[1].Lang != "rus" {
		t.Fatal(m)
	}
	if j.prefetched(hash, File{ID: 2, Path: "Pack/E01.mkv", Length: 100 << 20}) != nil || j.prefetched(hash, File{ID: 2, Path: "Pack/E02.mkv", Length: 500}) != nil {
		t.Fatal("reused a sibling's tracks")
	}
}
