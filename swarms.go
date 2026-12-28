package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"
)

// 1216 bytes per request, below a typical unfragmented UDP payload.
const maxScrape = 60

type swarmCount struct{ Seeds, Leechers int }
type scrapeGroups map[string][]string
type scrapeResults map[string]swarmCount

// No ticket redemption or fallback trackers. A private owner stays private
// even when a later public listing names the same hash.
func scrapeEndpoints(src Source) []string {
	if !src.public || src.Hash == "" {
		return nil
	}
	for _, candidate := range append([]Source{src}, src.alternatives...) {
		if candidate.Hash != src.Hash {
			continue
		}
		if target, ok := peerTarget(candidate); ok && len(target.Trackers) > 0 {
			return target.Trackers[:min(2, len(target.Trackers))]
		}
	}
	return nil
}

// One bounded request per endpoint. Counts from overlapping swarms cannot
// be added. Keep both fields from the strongest responding tracker.
func collectScrapes(ctx context.Context, groups scrapeGroups, probe func(context.Context, string, []string) ([]swarmCount, error)) scrapeResults {
	results := make(chan scrapeResults, len(groups))
	for endpoint, hashes := range groups {
		go func() {
			batch := make(scrapeResults)
			if counts, err := probe(ctx, endpoint, hashes); err == nil && len(counts) == len(hashes) {
				for i, hash := range hashes {
					batch[hash] = counts[i]
				}
			}
			results <- batch
		}()
	}
	out := make(scrapeResults)
	for range groups {
		for hash, v := range <-results {
			if old, ok := out[hash]; !ok || v.Seeds > old.Seeds || v.Seeds == old.Seeds && v.Leechers > old.Leechers {
				out[hash] = v
			}
		}
	}
	return out
}

func serveScrapes(in io.Reader, out io.Writer) error {
	var groups scrapeGroups
	if json.NewDecoder(io.LimitReader(in, 32768)).Decode(&groups) != nil || len(groups) == 0 || len(groups) > len(publicTrackers) {
		return noScrape
	}
	for endpoint, hashes := range groups {
		if !oneOf(endpoint, publicTrackers...) || len(hashes) == 0 || len(hashes) > maxScrape {
			return noScrape
		}
		for _, hash := range hashes {
			if canonicalHash(hash) == "" {
				return noScrape
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1700*time.Millisecond)
	defer cancel()
	return json.NewEncoder(out).Encode(collectScrapes(ctx, groups, trackerCounts))
}

func directScrapes(ctx context.Context, groups scrapeGroups) (scrapeResults, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	input, err := json.Marshal(groups)
	if err != nil {
		return nil, err
	}
	cmd := directCommand(ctx, exe, "--scrape-public")
	cmd.Stdin = bytes.NewReader(input)
	b, err := cmd.Output()
	var data scrapeResults
	if err != nil || json.Unmarshal(b, &data) != nil {
		return nil, noScrape
	}
	return data, nil
}

func (j *Jackett) scrapeBatch(ctx context.Context, ids []string, run func(context.Context, scrapeGroups) (scrapeResults, error)) ([]availabilityRow, error) {
	if len(ids) == 0 || len(ids) > maxScrape {
		return nil, errors.New("Choose up to 60 releases")
	}
	j.mu.Lock()
	if j.scraping {
		j.mu.Unlock()
		return nil, errors.New("Tracker refresh already running")
	}
	j.scraping = true
	j.mu.Unlock()
	defer func() { j.mu.Lock(); j.scraping = false; j.mu.Unlock() }()
	groups := make(scrapeGroups)
	pending := make(map[string]bool)
	sources := make(map[string]Source)
	for _, id := range ids {
		src, err := j.lookup(id)
		if err != nil {
			continue
		}
		endpoints := scrapeEndpoints(src)
		if len(endpoints) == 0 {
			continue
		}
		j.mu.Lock()
		o := j.observations[src.Hash]
		private := o != nil && o.sample != nil && o.sample.Private
		cached := o != nil && now()-o.recent.Scraped < 300000
		j.mu.Unlock()
		if private {
			continue
		}
		sources[id] = src
		if cached || pending[src.Hash] {
			continue
		}
		pending[src.Hash] = true
		for _, endpoint := range endpoints {
			groups[endpoint] = append(groups[endpoint], src.Hash)
		}
	}
	if len(groups) > 0 {
		if j.guard == nil || j.guard(ctx) != direct {
			return nil, noDirect
		}
		counts, err := run(ctx, groups)
		if err != nil {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		j.mu.Lock()
		for hash := range pending {
			o := j.observationLocked(hash)
			v := &o.recent
			if now()-v.Scraped < 300000 || o.sample != nil && o.sample.Private {
				continue
			}
			v.Scraped = now()
			v.Seeds, v.Leechers, v.Result = nil, nil, "unavailable"
			if count, ok := counts[hash]; ok {
				v.Seeds, v.Leechers, v.Result = &count.Seeds, &count.Leechers, "count"
			}
		}
		j.mu.Unlock()
	}
	out := make([]availabilityRow, 0, len(sources))
	for id, src := range sources {
		_, v := j.sourceEvidence(src, Title{})
		if v != nil && v.Scraped > 0 {
			out = append(out, availabilityRow{ID: id, Evidence: &Evidence{Seeds: v.Seeds, Leechers: v.Leechers, Scraped: v.Scraped, Result: v.Result}})
		}
	}
	return out, nil
}

func (a *App) swarms(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if !readBody(w, r, &req) {
		return
	}
	state, change := a.snapshot()
	if a.search.sampler == nil || !oneOf(state.State, "idle", "ended", "failed") {
		bad(w, noScrape)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	go func() {
		select {
		case <-change:
			cancel()
		case <-ctx.Done():
		}
	}()
	rows, err := a.search.scrapeBatch(ctx, req.IDs, directScrapes)
	reply(w, rows, err)
}
