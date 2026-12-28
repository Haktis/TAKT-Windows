package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPlaybackMeterCountsProgressAndCacheWaitOnly(t *testing.T) {
	var m playbackMeter
	at := time.Now()
	o := observation{initialized: true, waiting: true}
	update := func(sec int, pos float64) {
		m.observe(at.Add(time.Duration(sec)*time.Second), pos, o)
	}
	update(0, 130)
	o.restarted = true
	update(1, 130)
	update(2, 130)
	o.waiting = false
	update(3, 130)
	update(4, 131)
	update(5, 132)
	o.waiting = true
	update(5, 132)
	update(6, 132)
	update(7, 132)
	o.waiting = false
	update(8, 132)
	update(9, 133)
	o.paused = true
	update(10, 133)
	update(80, 133)
	o.paused = false
	update(81, 133)
	o.seeking = true
	update(82, 300)
	o.waiting = true
	o.seeking = false
	update(83, 300)
	update(84, 300)
	o.waiting = false
	update(85, 300)
	update(86, 301)
	update(87, 1000)
	update(88, 0)
	update(90, 2)
	// A suspend and a paused player must not extend observation freshness.
	update(450, 362)
	o.paused = true
	update(600, 362)
	if m.played != 6*time.Second || m.waited != 3*time.Second || !m.observed.Equal(at.Add(90*time.Second)) {
		t.Fatalf("included startup, seeks, pauses or sleep: %+v", m)
	}
}

func TestAccountEvidenceIgnoresPublicProbeForSameTorrent(t *testing.T) {
	var j Jackett
	j.storeSample(peerReply{Hash: exampleHash, PeerSample: PeerSample{WindowMs: 9000, Candidates: 9}})
	tracker := 1
	j.observations[exampleHash].recent = Evidence{Seeds: &tracker, Scraped: now(), Result: "count"}
	account := Source{Download: "ru-web:123", Hash: exampleHash, Name: "Feature"}
	_, v := j.sourceEvidence(account, Title{})
	if v != nil {
		t.Fatalf("public probe appeared on an unopened account ticket: %+v", v)
	}
	files := playlist(videos("Feature.mkv"))
	j.noteTorrent(torrentStatus{Hash: exampleHash, Peers: 7, Seeders: 4, Files: files})
	_, v = j.sourceEvidence(account, Title{})
	if v == nil || v.Live != nil || v.Seeds != nil || v.Peers != 7 || v.EngineSeeds != 4 || !v.Metadata || v.Playback != nil {
		t.Fatalf("wrong local evidence: %+v", v)
	}
	seen := v.Seen
	j.noteTorrent(torrentStatus{Hash: exampleHash})
	_, v = j.observed(exampleHash, Title{})
	if v == nil || v.Live == nil || v.Live.Peers != 0 || v.Seen != seen || v.Peers != 7 || v.EngineSeeds != 4 || v.Seeds == nil || *v.Seeds != 1 {
		t.Fatalf("public check or recent engine evidence was lost: %+v", v)
	}
	j.noteTorrent(torrentStatus{Hash: exampleHash, Peers: 5, Seeders: 9})
	_, v = j.sourceEvidence(account, Title{})
	if v == nil || v.Peers != 5 || v.EngineSeeds != 0 {
		t.Fatalf("invalid seed count accepted: %+v", v)
	}
	j.observations[exampleHash].recent.Seen -= 121000
	_, v = j.sourceEvidence(account, Title{})
	if v != nil {
		t.Fatalf("old local counts survived: %+v", v)
	}
}

func TestPlaybackEvidenceIsFileSpecificAndExpires(t *testing.T) {
	var j Jackett
	files := playlist(videos("Series.S01E01.mkv", "Series.S01E02.mkv"))
	item := &Item{Files: files, File: files[0], Duration: 1554.6}
	title := Title{Kind: "series", Season: 1, Episode: 1}
	m := playbackMeter{played: 800 * time.Millisecond, observed: time.Now()}
	j.notePlayback(exampleHash, item, m)
	if len(j.observations) != 0 {
		t.Fatal("opening briefly qualified as playback")
	}
	m.played = 36 * time.Second
	m.waited = 4200 * time.Millisecond
	j.notePlayback(exampleHash, item, m)
	j.noteTorrent(torrentStatus{Hash: exampleHash, Peers: 4, Seeders: 2})
	o := j.observations[exampleHash]
	o.recent.Seen -= 121000
	_, v := j.observed(exampleHash, title)
	if v == nil || v.Playback == nil || v.EngineSeeds != 0 || v.Peers != 0 {
		t.Fatalf("wrong playback lifetime: %+v", v)
	}
	p := v.Playback
	if p.PlayedMS != 36000 || p.WaitMS != 4200 || p.Duration != 1555 || p.VideoSize != item.File.Length {
		t.Fatalf("bad playback summary: %+v", p)
	}
	for _, other := range []Title{{}, {Season: 1, Episode: 2}, {Season: 2, Episode: 1}} {
		if _, v := j.observed(exampleHash, other); v != nil {
			t.Fatalf("propagated playback into a sibling or ambiguous file: %+v", v)
		}
	}
	copy := *p
	copy.At -= playbackTTL.Milliseconds() + 1000
	o.played[item.File.ID] = copy
	m.observed = time.Now().Add(-playbackTTL - time.Second)
	j.notePlayback(exampleHash, item, m)
	if _, v := j.observed(exampleHash, title); v != nil {
		t.Fatalf("closing a paused player revived old playback: %+v", v)
	}
}

func TestFreshRuSearchUsesOnlyLocalEvidenceForExactTopic(t *testing.T) {
	var j Jackett
	original, ok := j.source(jackettResult{topic: "457", Title: "Film UHD", Size: 60800})
	if !ok {
		t.Fatal("missing topic")
	}
	title := Title{Kind: "movie"}
	j.remember("first", original, title)
	j.resolved("first", Source{Hash: exampleHash})
	files := playlist(videos("Film.mkv"))
	j.notePlayback(exampleHash, &Item{Files: files, File: files[0]}, playbackMeter{played: 11 * time.Second, observed: time.Now()})
	j.storeSample(peerReply{Hash: exampleHash, PeerSample: PeerSample{Peers: 9, Seeds: 5}})
	j.remember("new", original, title)
	_, v := j.sourceEvidence(original, title)
	if v == nil || v.Playback == nil || v.Live != nil {
		t.Fatalf("lost local playback on a repeated search: %+v", v)
	}
	payload, _ := json.Marshal(v)
	for _, secret := range []string{"ru-web:", exampleHash, "Film.mkv", original.Name} {
		if strings.Contains(string(payload), secret) {
			t.Fatal("private release identity returned")
		}
	}
	if src, err := j.lookup("new"); err != nil || src.Hash != "" || src.public || src.Download != original.Download {
		t.Fatal("evidence changed the download identity")
	}
	if _, _, ok := j.sampleFor("new", false); ok {
		t.Fatal("exposed account hash")
	}
	for _, change := range []func(*Source){
		func(s *Source) { s.Name += " Extended" },
		func(s *Source) { s.listedSize++ },
		func(s *Source) { s.Download = "ru-web:458" },
		func(s *Source) { s.public = true },
		func(s *Source) { s.Hash = strings.Repeat("4", 40) },
	} {
		s := original
		change(&s)
		if _, v := j.sourceEvidence(s, title); v != nil {
			t.Fatal("matched an unrelated result")
		}
	}
	topic := j.topics[original.Download]
	topic.expires = time.Now().Add(-time.Second)
	j.topics[original.Download] = topic
	j.prune()
	if len(j.topics) != 0 {
		t.Fatal("stale topic identity")
	}
}
