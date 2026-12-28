package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"path"
	"slices"
	"time"
)

// Completed handshakes, never the number of addresses a tracker supplied.
// A seed is a connected peer advertising the full torrent. Rate is an
// observed payload average in bytes/s, only available after a speed test.
type PeerSample struct {
	Representative string `json:"representative,omitempty"`
	At             int64  `json:"at"`
	Peers          int    `json:"peers"`
	Seeds          int    `json:"seeds"`
	PeakSeeds      *int   `json:"peakSeeds,omitempty"`
	Candidates     int    `json:"candidates,omitempty"`
	WindowMs       int    `json:"windowMs,omitempty"`
	TrackerSeeds   *int   `json:"trackerSeeds,omitempty"`
	Metadata       bool   `json:"metadata,omitempty"`
	VideoSize      int64  `json:"videoSize,omitempty"`
	TestedAt       int64  `json:"testedAt,omitempty"`
	Rate           int64  `json:"rate,omitempty"`
	Bytes          int64  `json:"bytes,omitempty"`
	Millis         int64  `json:"millis,omitempty"`
	Senders        int    `json:"senders,omitempty"`
}
type peerRequest struct {
	Hash     string   `json:"hash"`
	Trackers []string `json:"trackers"`
	Speed    bool     `json:"speed,omitempty"`
	Deep     bool     `json:"deep,omitempty"`
	Header   bool     `json:"header,omitempty"`
	File     int      `json:"file,omitempty"`
}
type peerReply struct {
	PeerSample
	Hash               string
	Files              []File
	Sidecars           []string
	Probe              *probeInfo
	Requested          int64
	testedFile         int
	testedAt           int64
	Private, Ambiguous bool
}
type peerProcess struct {
	input   io.WriteCloser
	answers chan []peerReply
	last    time.Time
}
type peerSampler struct {
	// Each connection owns a worker's stdin and performs one exchange at a
	// time. Manual tests can run together without waiting on discovery.
	tests   chan *peerSampler
	gate    chan struct{}
	process *peerProcess
	command func() *exec.Cmd
}

var samplerFailed = errors.New("Live peer scan unavailable. Check direct routing and the sampler")
var noPeers = errors.New("No eligible public magnet for this check")

func samplerPool(command func() *exec.Cmd) *peerSampler {
	s := &peerSampler{gate: make(chan struct{}, 1), command: command}
	s.tests = make(chan *peerSampler, 4)
	for range cap(s.tests) {
		s.tests <- &peerSampler{gate: make(chan struct{}, 1), command: s.command}
	}
	return s
}

func (s *peerSampler) start() (*peerProcess, error) {
	cmd := s.command()
	in, e := cmd.StdinPipe()
	if e != nil {
		return nil, samplerFailed
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		in.Close()
		return nil, samplerFailed
	}
	if startChild(cmd) != nil {
		in.Close()
		out.Close()
		return nil, samplerFailed
	}
	p := &peerProcess{input: in, answers: make(chan []peerReply, 1)}
	go func() {
		defer close(p.answers)
		scan := bufio.NewScanner(out)
		scan.Buffer(make([]byte, 4096), 6<<20)
		for scan.Scan() {
			var batch []peerReply
			if json.Unmarshal(scan.Bytes(), &batch) != nil {
				break
			}
			p.answers <- batch
		}
		in.Close()
		out.Close()
		cmd.Wait()
	}()
	return p, nil
}
func (s *peerSampler) sample(ctx context.Context, jobs []peerRequest) ([]peerReply, error) {
	if s == nil {
		return nil, samplerFailed
	}
	select {
	case s.gate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.gate }()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	p := s.process
	if p != nil && time.Since(p.last) > 30*time.Second {
		p.input.Close()
		p = nil
		s.process = nil
	}
	if p == nil {
		var err error
		p, err = s.start()
		if err != nil {
			return nil, err
		}
		s.process = p
	}
	// No torrent URL, account credential, release name or user path is
	// included in this message. Closing stdin cancels outstanding handshakes.
	if err := json.NewEncoder(p.input).Encode(jobs); err == nil {
		select {
		case reply, ok := <-p.answers:
			if ok && len(reply) == len(jobs) {
				p.last = time.Now()
				return reply, nil
			}
		case <-ctx.Done():
		}
	}
	p.input.Close()
	s.process = nil
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, samplerFailed
}
func (s *peerSampler) close() {
	if s == nil {
		return
	}
	s.gate <- struct{}{}
	// Wait for borrowed workers and keep shutdown safe on a second call.
	workers := make([]*peerSampler, 0, cap(s.tests))
	for range cap(s.tests) {
		worker := <-s.tests
		worker.close()
		workers = append(workers, worker)
	}
	for _, worker := range workers {
		s.tests <- worker
	}
	defer func() { <-s.gate }()
	if s.process != nil {
		s.process.input.Close()
		s.process = nil
	}
}

// Check every tracker before using a public hash, including endpoints
// outside the sampler's allowlist. Reject account URLs and passkey paths.
func plainEndpoints(trackers []string) bool {
	for _, tr := range trackers {
		v, err := url.Parse(tr)
		if err != nil || v.Hostname() == "" || !oneOf(v.Scheme, "http", "https", "udp") ||
			v.User != nil || v.RawQuery != "" || v.Fragment != "" ||
			!oneOf(v.Path, "", "/", "/announce", "/announce/") {
			return false
		}
	}
	return true
}

// Accept only public magnets, a hash published on a public listing or
// validated public metainfo. Web seeds, arbitrary trackers and peer URLs
// never cross into the sampler.
func peerTarget(s Source) (peerRequest, bool) {
	if !s.public || canonicalHash(s.Hash) == "" {
		return peerRequest{}, false
	}
	switch {
	case len(s.Torrent) > 0:
		hash, err := torrentHash(s.Torrent)
		trackers := publicAnnounces(s.Torrent)
		if err != nil || hash != s.Hash || s.Magnet != "" || len(trackers) == 0 || !plainEndpoints(trackers) {
			return peerRequest{}, false
		}
	case s.Magnet != "":
		u, e := url.Parse(s.Magnet)
		if e != nil || u.Scheme != "magnet" || !plainEndpoints(u.Query()["tr"]) {
			return peerRequest{}, false
		}
	case !s.listedHash:
		return peerRequest{}, false
	}
	targets := advertised(s)
	return peerRequest{Hash: s.Hash, Trackers: targets[:min(4, len(targets))]}, true
}
func (s Source) sampleTarget() (peerRequest, bool) {
	if !s.public {
		return peerRequest{}, false
	}
	if req, ok := peerTarget(s); ok {
		return req, true
	}
	for _, candidate := range s.alternatives {
		if s.Hash == candidate.Hash {
			if r, ok := peerTarget(candidate); ok {
				return r, true
			}
		}
	}
	return peerRequest{}, false
}

func (v *peerReply) selected(t Title) (File, bool) {
	if v == nil {
		return File{}, false
	}
	if id, _, err := choose(v.Files, t, nil); err == nil && id > 0 {
		return findFile(v.Files, id)
	}
	// A disc can carry dozens of short clips beside one feature. Use
	// the dominant stream only for estimating a movie's bandwidth. This
	// never selects a playback file or guesses the size of an episode.
	if t.Kind == "movie" && t.Episode == 0 {
		var main File
		var total int64
		for _, f := range v.Files {
			if f.Length <= 0 || f.Length > 1<<52 {
				return File{}, false
			}
			total += f.Length
			if !f.Extra && !explicitEP.MatchString(f.Path) && f.Length > main.Length {
				main = f
			}
		}
		if main.Length > total*2/3 {
			return main, true
		}
	}
	return File{}, false
}
func (v *peerReply) evidence(t Title) *PeerSample {
	if v == nil || v.Private {
		return nil
	}
	result := v.PeerSample
	f, selected := v.selected(t)
	if selected {
		result.VideoSize = f.Length
	}
	// Peer counts describe a swarm, but only the selected video's pieces
	// were tested. Other episodes may have entirely different availability.
	if !selected || f.ID != v.testedFile || now()-v.testedAt >= 300000 {
		result.Millis, result.Rate, result.Bytes, result.Senders = 0, 0, 0, 0
	}
	result.TestedAt = 0
	if result.Millis > 0 {
		result.TestedAt = v.testedAt
	}
	if now()-v.At >= 180000 {
		if result.Millis == 0 {
			return nil
		}
		return &PeerSample{TestedAt: result.TestedAt, VideoSize: result.VideoSize, Rate: result.Rate, Bytes: result.Bytes, Millis: result.Millis, Senders: result.Senders}
	}
	return &result
}
func (j *Jackett) sampleFor(id string, speed bool) (peerRequest, *PeerSample, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	h, ok := j.handles[id]
	if !ok || time.Now().After(h.expires) {
		return peerRequest{}, nil, false
	}
	target, ok := h.src.sampleTarget()
	if !ok && h.src.public && h.probe != nil && h.probe.Hash == h.src.Hash {
		target, ok = *h.probe, true
	}
	if !ok {
		return peerRequest{}, nil, false
	}
	target.Speed = speed
	if o := j.observations[target.Hash]; o != nil && o.sample != nil {
		if o.sample.Private {
			return peerRequest{}, nil, false
		}
		recent := o.sample.evidence(h.title)
		if speed {
			if f, ok := o.sample.selected(h.title); ok {
				target.File = f.ID
			}
			if recent != nil && recent.Millis > 0 && now()-o.sample.testedAt < 15000 {
				return target, recent, true
			}
		} else if recent != nil {
			return target, recent, true
		}
	}
	return target, nil, true
}
func (j *Jackett) storeSample(row peerReply) {
	if canonicalHash(row.Hash) == "" || row.Peers < 0 || row.Seeds < 0 || row.Seeds > row.Peers ||
		row.PeakSeeds != nil && (*row.PeakSeeds < 0 || *row.PeakSeeds > row.Seeds) ||
		row.Bytes > 24<<20 || row.Bytes < 0 || row.Millis < 0 {
		return
	}
	row.At = now()
	row.Files = playlist(row.Files)
	if row.Millis > 0 {
		if _, ok := findFile(row.Files, row.testedFile); !ok {
			return
		}
		row.Rate = 1000 * row.Bytes / row.Millis
		row.testedAt = row.At
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	o := j.observationLocked(row.Hash)
	// Discovery may fail to retrieve metadata on a later pass. Files are
	// immutable for the same public hash, so preserve its known manifest.
	if !row.Private && !row.Metadata && o.sample != nil && !o.sample.Private && o.sample.Metadata {
		row.Files, row.Sidecars, row.Metadata = o.sample.Files, o.sample.Sidecars, true
	}
	// A fast speed test can finish in a fraction of a second. Keep an
	// existing longer discovery window and its original expiry. A manual
	// recheck always replaces the counts, even when fewer peers respond.
	if prior := o.sample; prior != nil && !prior.Private && !row.Private {
		if row.Millis > 0 && row.At-prior.At < 60000 && prior.WindowMs > row.WindowMs && prior.Seeds >= row.Seeds && prior.Peers >= row.Peers {
			row.At, row.Peers, row.Seeds = prior.At, prior.Peers, prior.Seeds
			row.WindowMs, row.PeakSeeds = prior.WindowMs, prior.PeakSeeds
			row.Candidates, row.TrackerSeeds = prior.Candidates, prior.TrackerSeeds
		} else if row.Millis == 0 && row.At-prior.testedAt < 300000 {
			row.testedFile, row.testedAt = prior.testedFile, prior.testedAt
			row.Rate, row.Bytes, row.Senders, row.Millis = prior.Rate, prior.Bytes, prior.Senders, prior.Millis
		}
	}
	o.sample = &row
}

// If the user requests data before discovery finishes, identify the video
// from metadata first. Never sample the first file of a multi-file torrent
// on the assumption that it is the requested episode or the feature.
func (j *Jackett) sampleFile(ctx context.Context, id string, target peerRequest, worker *peerSampler) (peerRequest, error) {
	_, current, ok := j.sampleFor(id, false)
	if !ok {
		return peerRequest{}, noPeers
	}
	if current == nil || !current.Metadata {
		target.Speed, target.Header, target.File = false, false, 0
		rows, err := worker.sample(ctx, []peerRequest{target})
		if err != nil || len(rows) != 1 || rows[0].Hash != target.Hash {
			return peerRequest{}, samplerFailed
		}
		j.storeSample(rows[0])
		if rows[0].Private || !rows[0].Metadata {
			return peerRequest{}, errors.New("No playable public metadata received")
		}
	}
	chosen, _, ok := j.sampleFor(id, true)
	if !ok || chosen.Hash != target.Hash || chosen.File < 1 {
		return peerRequest{}, ambiguousVideo
	}
	return chosen, nil
}

var ambiguousVideo = errors.New("No unique video for this selection")

// For an ambiguous pack the user can still check its swarm. Prefer the
// requested episode number, then a regular episode in the requested season.
// This fallback never decides what to play or which track hints to show.
func (j *Jackett) representative(id, hash string) (File, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	h, ok := j.handles[id]
	o := j.observations[hash]
	if !ok || time.Now().After(h.expires) || !h.src.public || h.src.Hash != hash || o == nil || o.sample == nil || o.sample.Private {
		return File{}, false
	}
	best := -1
	var chosen File
	for _, f := range o.sample.Files {
		if f.Extra || f.Length <= 0 {
			continue
		}
		score := 0
		if f.Episode > 0 {
			score++
		}
		if f.Season != 0 && f.Season == h.title.Season {
			score += 2
		}
		if f.Episode != 0 && f.Episode == h.title.Episode {
			score += 4
		}
		if score > best || score == best && f.Episode == 0 && f.Length > chosen.Length {
			chosen, best = f, score
		}
	}
	return chosen, best >= 0
}

type peerResult struct {
	ID        string      `json:"id"`
	Sample    *PeerSample `json:"sample,omitempty"`
	FileHints *listing    `json:"fileHints,omitempty"`
}

// Only an explicit single-row check can redeem a Jackett download ticket.
// Carry forward the verified hash and allowed endpoints, not torrent bytes.
func (j *Jackett) resolveForPeers(ctx context.Context, id string) error {
	src, err := j.lookup(id)
	if err != nil {
		return err
	}
	if !src.public {
		return noPeers
	}
	if src.Magnet == "" && len(src.Torrent) == 0 {
		src, err = j.retrieve(ctx, src)
		if err != nil {
			return err
		}
	}
	target, ok := peerTarget(src)
	if !ok {
		return errors.New("No verified public swarm for this torrent")
	}
	j.resolved(id, src)
	j.mu.Lock()
	defer j.mu.Unlock()
	h, ok := j.handles[id]
	if !ok || !h.src.public || h.src.Hash != target.Hash || time.Now().After(h.expires) {
		return noPeers
	}
	h.probe = &target
	j.handles[id] = h
	return nil
}

func (a *App) scanPeers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs     []string `json:"ids"`
		Speed   bool     `json:"speed"`
		Header  bool     `json:"header"`
		Deep    bool     `json:"deep"`
		Resolve bool     `json:"resolve"`
	}
	if !readBody(w, r, &req) {
		return
	}
	modes := 0
	for _, enabled := range []bool{req.Speed, req.Resolve, req.Deep, req.Header} {
		if enabled {
			modes++
		}
	}
	if len(req.IDs) < 1 || len(req.IDs) > 6 || modes > 1 || modes == 1 && len(req.IDs) != 1 {
		bad(w, errors.New("Choose up to six public magnets or a single source check"))
		return
	}
	j := a.search
	if j.sampler == nil {
		bad(w, samplerFailed)
		return
	}
	state, change := a.snapshot()
	if !oneOf(state.State, "idle", "ended", "failed") {
		bad(w, errors.New("Wait until playback stops"))
		return
	}
	// A manual check may wait behind the current discovery batch.
	timeout := 45 * time.Second
	if req.Header {
		timeout = 75 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	go func() {
		select {
		case <-change:
			cancel()
		case <-ctx.Done():
		}
	}()
	if req.Resolve {
		meta, stop := context.WithTimeout(ctx, 12*time.Second)
		err := j.resolveForPeers(meta, req.IDs[0])
		stop()
		if err != nil {
			bad(w, err)
			return
		}
	}
	worker := j.sampler
	if (req.Speed || req.Resolve) && worker.tests != nil {
		select {
		case worker = <-j.sampler.tests:
			defer func() { j.sampler.tests <- worker }()
		case <-ctx.Done():
			bad(w, ctx.Err())
			return
		}
	}
	var preview File
	var previewSample *PeerSample
	var jobs []peerRequest
	for _, id := range req.IDs {
		target, hit, ok := j.sampleFor(id, req.Speed)
		if !ok || hit != nil && (hit.At > 0 || req.Speed) && !req.Deep && !req.Header || slices.ContainsFunc(jobs, func(p peerRequest) bool { return p.Hash == target.Hash }) {
			continue
		}
		if req.Header {
			if hints := j.fileHintsFor(id); hints != nil && hints.HeaderBytes > 0 {
				continue
			}
		}
		jobs = append(jobs, target)
	}
	if len(jobs) > 0 {
		if j.guard == nil || j.guard(ctx) != direct {
			bad(w, noDirect)
			return
		}
		if (req.Speed || req.Header) && jobs[0].File == 0 {
			chosen, err := j.sampleFile(ctx, req.IDs[0], jobs[0], worker)
			if req.Speed && errors.Is(err, ambiguousVideo) {
				if f, ok := j.representative(req.IDs[0], jobs[0].Hash); ok {
					preview = f
					chosen, err = jobs[0], nil
					chosen.File = f.ID
				}
			}
			if err != nil {
				bad(w, err)
				return
			}
			jobs[0] = chosen
		}
		jobs[0].Speed, jobs[0].Header, jobs[0].Deep = req.Speed, req.Header, req.Deep
		rows, err := worker.sample(ctx, jobs)
		if err != nil {
			bad(w, samplerFailed)
			return
		}
		for _, v := range rows {
			if !slices.ContainsFunc(jobs, func(p peerRequest) bool { return p.Hash == v.Hash }) {
				continue
			}
			if req.Speed {
				v.testedFile = jobs[0].File
			}
			if req.Header && !v.Private {
				if v.Ambiguous {
					bad(w, errors.New("This file or its piece size is unsupported by the 16 MiB header check"))
					return
				}
				if !j.rememberHeader(v, jobs[0].File) {
					bad(w, errors.New("No complete video header received. Track hints kept"))
					return
				}
				// Don't replace a longer discovery pass with the few peers
				// needed to read the header or report this as playback speed.
				continue
			}
			j.storeSample(v)
			if req.Speed && !v.Private {
				j.rememberHeader(v, v.testedFile)
				if preview.ID != 0 && v.Millis > 0 && v.Bytes >= 0 && v.Bytes <= 24<<20 {
					sample := v.PeerSample
					sample.At = now()
					sample.TestedAt = sample.At
					sample.VideoSize = preview.Length
					sample.Rate = 1000 * sample.Bytes / sample.Millis
					sample.Representative = clean(path.Base(preview.Path), 200)
					previewSample = &sample
				}
			}
			if req.Speed && v.Ambiguous {
				bad(w, errors.New("No complete pieces of this video fit the 24 MiB sample"))
				return
			}
			if req.Speed && v.Millis == 0 {
				bad(w, errors.New("Could not measure a transfer. No playable metadata received"))
				return
			}
		}
	}
	var out []peerResult
	for _, id := range req.IDs {
		if _, sample, ok := j.sampleFor(id, false); ok {
			hints := j.fileHintsFor(id)
			if previewSample != nil {
				sample = previewSample
			}
			if sample != nil || req.Header && hints != nil && hints.HeaderBytes > 0 {
				out = append(out, peerResult{ID: id, Sample: sample, FileHints: hints})
			}
		}
	}
	if len(out) == 0 && modes > 0 {
		bad(w, noPeers)
		return
	}
	send(w, out)
}
