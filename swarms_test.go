package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"testing"
)

type scrapeWire struct {
	fakeUDP
	short bool
}

func (w *scrapeWire) Read(b []byte) (int, error) {
	if len(w.sent) == 16 {
		return w.fakeUDP.Read(b)
	}
	if len(w.sent) != 16+20*maxScrape || binary.BigEndian.Uint64(w.sent) != 77 || binary.BigEndian.Uint32(w.sent[8:]) != 2 {
		return 0, noScrape
	}
	copy(b, w.sent[8:16])
	for i := range maxScrape {
		if int(w.sent[16+20*i+19]) != i {
			return 0, noScrape
		}
		binary.BigEndian.PutUint32(b[8+i*12:], uint32(i))
		binary.BigEndian.PutUint32(b[16+i*12:], uint32(100+i))
	}
	n := 8 + 12*maxScrape
	if w.short {
		n--
	}
	return n, nil
}

func TestScrapeBatchWire(t *testing.T) {
	hashes := make([]string, maxScrape)
	for i := range hashes {
		hashes[i] = fmt.Sprintf("%040x", i)
	}
	result, err := udpScrapeMany(&scrapeWire{}, hashes)
	if err != nil || len(result) != maxScrape {
		t.Fatal(err)
	}
	for i, v := range result {
		if v != (swarmCount{i, 100 + i}) {
			t.Fatal(i, v)
		}
	}
	if _, err := udpScrapeMany(&scrapeWire{short: true}, hashes); err == nil {
		t.Fatal("truncated reply")
	}
	if _, err := udpScrapeMany(&scrapeWire{}, append(hashes, exampleHash)); err == nil {
		t.Fatal("oversized batch")
	}
}

func TestScrapeBatchIsolation(t *testing.T) {
	j := Jackett{guard: func(context.Context) string { return direct }}
	src := Source{Hash: exampleHash, Magnet: exampleMagnet + "&tr=" + publicTrackers[0] + "&tr=" + publicTrackers[1]}
	j.remember("account", src, Title{})
	src.public = true
	j.remember("account", src, Title{})
	j.remember("public", src, Title{})
	j.remember("duplicate", src, Title{})
	j.remember("ticket", Source{public: true, Download: "unresolved"}, Title{})
	j.remember("passkey", Source{public: true, Hash: exampleHash, Magnet: src.Magnet + "&tr=https://example.com/pass/announce"}, Title{})
	ids := []string{"account", "public", "duplicate", "ticket", "passkey", "expired"}
	calls := 0
	run := func(ctx context.Context, g scrapeGroups) (scrapeResults, error) {
		calls++
		if len(g) != 2 {
			t.Fatal(g)
		}
		for _, v := range g {
			if !slices.Equal(v, []string{exampleHash}) {
				t.Fatal(g)
			}
		}
		return collectScrapes(ctx, g, func(_ context.Context, ep string, _ []string) ([]swarmCount, error) {
			if ep == publicTrackers[0] {
				return []swarmCount{{0, 80}}, nil
			}
			return []swarmCount{{484, 22}}, nil
		}), nil
	}
	for range 2 {
		rows, err := j.scrapeBatch(t.Context(), ids, run)
		if err != nil || len(rows) != 2 || calls != 1 {
			t.Fatal(err, rows, calls)
		}
		for _, r := range rows {
			if !slices.Contains(ids[1:3], r.ID) || *r.Evidence.Seeds != 484 || *r.Evidence.Leechers != 22 {
				t.Fatal(r)
			}
		}
	}
	j.observations[exampleHash].recent.Scraped -= 301000
	j.guard = func(context.Context) string { return "blocked" }
	if _, err := j.scrapeBatch(t.Context(), ids, run); err != noDirect || calls != 1 {
		t.Fatal(err, calls)
	}
	j.guard = func(context.Context) string { return direct }
	ctx, cancel := context.WithCancel(t.Context())
	_, err := j.scrapeBatch(ctx, ids, func(context.Context, scrapeGroups) (scrapeResults, error) { cancel(); return nil, nil })
	if err == nil {
		t.Fatal("accepted cancelled batch")
	}
	for range 2 {
		rows, err := j.scrapeBatch(t.Context(), ids, func(context.Context, scrapeGroups) (scrapeResults, error) { calls++; return nil, nil })
		if err != nil || calls != 2 || len(rows) != 2 || rows[0].Evidence.Seeds != nil || rows[0].Evidence.Result != "unavailable" {
			t.Fatal(rows, err, calls)
		}
	}
}

func TestSpeedWindow(t *testing.T) {
	v := peerReply{PeerSample: PeerSample{At: now() - 181000, Peers: 5, Seeds: 4, Millis: 1000, Rate: 1000}, testedFile: 1, testedAt: now() - 181000, Files: videos("Film.mkv")}
	e := v.evidence(Title{Kind: "movie"})
	if e == nil || e.Rate != 1000 || e.Seeds != 0 || e.At != 0 || e.TestedAt != v.testedAt {
		t.Fatal(e)
	}
	v.testedAt -= 120000
	if v.evidence(Title{Kind: "movie"}) != nil {
		t.Fatal("speed outlived TTL")
	}
}
