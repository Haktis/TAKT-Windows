package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestVerifiedHeaderAPI(t *testing.T) {
	a := testApp(t, privateConfig(t))
	j := a.search
	j.guard = func(context.Context) string { return direct }
	// Fail the worker on an unexpected mode, a second read, or the wrong
	// episode. Only synthetic metadata and stream tags cross the pipe.
	j.sampler = &peerSampler{gate: make(chan struct{}, 1), command: func() *exec.Cmd {
		return exec.Command("python3", "-I", "-c", `import json,sys
for phase,line in enumerate(sys.stdin):
 job,=json.loads(line)
 assert phase<=2 and not job.get("speed")
 assert bool(job.get("header")) == (phase==1)
 assert bool(job.get("deep")) == (phase==2)
 files=[dict(id=1,path="Series S01E01.mkv",length=12000000),dict(id=5,path="Series S01E02.mkv",length=23000000)]
 row=dict(hash=job["hash"],peers=9,seeds=7,peakSeeds=4,candidates=53,windowMs=9000,metadata=True,files=files,sidecars=["Series S01E02.fre.srt","Series S01E01.spa.ass"])
 if phase==1:
  assert job["file"]==5
  row.update(bytes=1048576,requested=1048576,probe=dict(streams=[
   dict(codec_type="video",codec_name="hevc",width=1920,height=1080),
   dict(codec_type="audio",codec_name="ac3",tags=dict(language="ja-JP")),
   dict(codec_type="subtitle",codec_name="subrip",tags=dict(language="rus"),disposition=dict(forced=1,hearing_impaired=1))]))
 elif phase==2:
  assert not job.get("file")
  row.update(peers=4,seeds=1,peakSeeds=1,windowMs=20000,metadata=False,files=[],sidecars=[])
 print(json.dumps([row]),flush=True)`)
	}}
	t.Cleanup(j.sampler.close)
	title := Title{Kind: "series", Season: 1, Episode: 2, OriginalLang: "ja"}
	j.remember("series", Source{Hash: exampleHash, Magnet: exampleMagnet, public: true}, title)
	j.remember("account", Source{Hash: exampleHash, Magnet: exampleMagnet}, title)
	check := func(body string, code int) peerResult {
		root := "http://" + a.cfg.Listen
		r := httptest.NewRequest("POST", root+"/api/peers", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", root)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("body=%s got %d %v", body, w.Code, w.Body)
		}
		if code != 200 {
			return peerResult{}
		}
		var rows []peerResult
		if json.Unmarshal(w.Body.Bytes(), &rows) != nil || len(rows) != 1 || rows[0].Sample == nil || rows[0].FileHints == nil {
			t.Fatalf("invalid result %v", w.Body)
		}
		for _, token := range []string{"S01E0", ".mkv", ".srt", exampleHash, "codec_type"} {
			if strings.Contains(w.Body.String(), token) {
				t.Fatalf("raw torrent data: %s", token)
			}
		}
		return rows[0]
	}
	for _, req := range []string{
		`{"ids":["account"],"header":true}`, `{"ids":["account"],"deep":true}`,
		`{"ids":["series","account"],"deep":true}`, `{"ids":["series","series"],"header":true}`,
		`{"ids":["series"],"header":true,"file":1}`, `{"ids":["series"],"header":true,"speed":true}`,
		`{"ids":["series"],"header":true,"deep":true}`,
	} {
		check(req, 400)
	}
	j.guard = func(context.Context) string { return "unknown" }
	check(`{"ids":["series"],"header":true}`, 400)
	j.guard = func(context.Context) string { return direct }
	res := check(`{"ids":["series"]}`, 200)
	if res.FileHints.HeaderBytes != 0 || res.Sample.Bytes != 0 || res.FileHints.Subs[0].Lang != "FRA" || len(res.FileHints.Subs) != 1 {
		t.Fatalf("bad file hints %+v", res)
	}
	for _, mode := range []string{"header", "header", "deep"} {
		result := check(fmt.Sprintf(`{"ids":["series"],%q:true}`, mode), 200)
		f, s := result.FileHints, result.Sample
		if mode == "deep" && (s.WindowMs != 20000 || s.Seeds != 1 || s.Peers != 4) || mode == "header" && (s.Seeds != 7 || s.Peers != 9 || s.WindowMs != 9000) {
			t.Fatalf("%s changed seed evidence: %+v", mode, s)
		}
		if f.Inspected || f.HeaderBytes != 1<<20 || s.Bytes != 0 || s.Millis != 0 || s.VideoSize != 23000000 || !containsAudio(f.Audio, "JPN", "Original") || f.Dimensions != "1920×1080" {
			t.Fatalf("wrong header %+v %+v", f, s)
		}
		if len(f.Subs) != 2 || f.Subs[0].Lang != "RUS" || f.Subs[1].Lang != "FRA" || !slices.Contains(f.Subs[0].Types, "Forced") || !slices.Contains(f.Subs[0].Types, "SDH") {
			t.Fatal(f.Subs)
		}
	}
	_, account := j.sourceEvidence(Source{Hash: exampleHash}, title)
	if account == nil || account.Live != nil || account.FileHints == nil || account.FileHints.HeaderBytes != 1<<20 || account.FileHints.Sampleable {
		t.Fatal("account release lost matching file hints or inherited a public probe")
	}
	title.Episode = 1
	_, e := j.observed(exampleHash, title)
	if e == nil || e.FileHints == nil || e.FileHints.HeaderBytes > 0 || e.FileHints.Subs[0].Lang != "SPA" {
		t.Fatalf("episode data leaked %+v", e)
	}
}

func TestHeaderSafetyAndLanguage(t *testing.T) {
	for _, tc := range []struct{ lang, name, want string }{
		{"fr-CA", "", "FRA"}, {"ger", "", "DEU"}, {"cze", "", "CES"}, {"und", "русский дубляж", "RUS"}, {"und", "Commentary", ""}, {"und", "English/Japanese", ""}, {"zxx", "", ""}, {"nl", "", "NLD"}, {"pt-BR", "", "POR"},
	} {
		if got := streamLanguage(Track{Lang: tc.lang, Name: tc.name}); got != tc.want {
			t.Errorf("%v got %s", tc, got)
		}
	}
	j := &Jackett{}
	meta := peerReply{Hash: exampleHash, PeerSample: PeerSample{Metadata: true}, Files: []File{{ID: 1, Path: "film.mkv", Length: 200 << 20}}}
	j.storeSample(meta)
	v := meta
	v.Probe = &probeInfo{Streams: []streamInfo{{Type: "video", Codec: "h264"}, {Type: "audio", Codec: "aac"}}}
	for _, change := range []func(*peerReply){
		func(x *peerReply) { x.Private = true },
		func(x *peerReply) { x.Files = []File{{ID: 1, Path: "different.mkv", Length: 111}} },
		func(x *peerReply) { x.Requested = 17 << 20; x.Bytes = 17 << 20 },
		func(x *peerReply) { x.Bytes = 0 },
		func(x *peerReply) { x.Requested = 0 },
		func(x *peerReply) { x.Probe = &probeInfo{Streams: []streamInfo{{Type: "video", Codec: "h264"}}} },
	} {
		r := v
		r.Requested, r.Bytes = 1<<20, 1<<20
		change(&r)
		if j.rememberHeader(r, 1) {
			t.Fatalf("accepted unsafe or truncated result %+v", r)
		}
	}
	v.Requested, v.Bytes = 1<<20, (1<<20)+16384
	if !j.rememberHeader(v, 1) {
		t.Fatal("verified header with a redundant block discarded")
	}
	_, e := j.observed(exampleHash, Title{Kind: "movie"})
	if e.FileHints == nil || !e.FileHints.NoSubs || e.FileHints.hasAudio() {
		t.Fatalf("invented a language or lost explicit absence: %+v", e.FileHints)
	}
}

func TestShortSpeedSamplePreservesDiscovery(t *testing.T) {
	j := &Jackett{}
	title := Title{Kind: "movie"}
	v := peerReply{Hash: exampleHash, PeerSample: PeerSample{Metadata: true, Seeds: 15, Peers: 20, WindowMs: 9000}, Files: []File{{ID: 1, Path: "Film.mkv", Length: 11 << 30}}}
	j.storeSample(v)
	v.testedFile = 1
	v.PeerSample = PeerSample{Metadata: true, Seeds: 2, Peers: 2, WindowMs: 560, Bytes: 2 << 20, Millis: 500}
	j.storeSample(v)
	_, e := j.observed(exampleHash, title)
	if e.Live.Seeds != 15 || e.Live.WindowMs != 9000 || e.Live.Rate != 4<<20 {
		t.Fatal(e.Live)
	}
	j.storeSample(peerReply{Hash: exampleHash, PeerSample: PeerSample{Seeds: 4, Peers: 6, WindowMs: 20000}})
	_, e = j.observed(exampleHash, title)
	if e.Live.Seeds != 4 || e.Live.WindowMs != 20000 || e.Live.Rate != 4<<20 {
		t.Fatal(e.Live)
	}
	j.observations[exampleHash].sample.testedAt = now() - 301000
	_, e = j.observed(exampleHash, title)
	if e.Live.Rate != 0 || e.Live.Millis != 0 {
		t.Fatal(e.Live)
	}
}
