package main

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Tracker counts describe the whole swarm. Peers here are connections the
// local engine actually saw. Neither metric guarantees a complete stream.
type Evidence struct {
	FileHints   *listing          `json:"fileHints,omitempty"`
	Live        *PeerSample       `json:"live,omitempty"`
	Peers       int               `json:"peers,omitempty"`
	EngineSeeds int               `json:"engineSeeds,omitempty"`
	Playback    *PlaybackEvidence `json:"playback,omitempty"`
	Seen        int64             `json:"seen,omitempty"`
	Metadata    bool              `json:"metadata,omitempty"`
	Seeds       *int              `json:"seeds,omitempty"`
	Leechers    *int              `json:"leechers,omitempty"`
	Scraped     int64             `json:"scraped,omitempty"`
	// "unavailable" means the check was inconclusive, never zero seeders.
	Result string `json:"result,omitempty"`
}

type sourceObservation struct {
	sample  *peerReply
	updated time.Time
	recent  Evidence
	files   []File
	checked map[int]*Media
	headers map[int]fileHeader
	played  map[int]PlaybackEvidence
}

func (j *Jackett) observationLocked(hash string) *sourceObservation {
	if j.observations == nil {
		j.observations = make(map[string]*sourceObservation)
	}
	o := j.observations[hash]
	if o == nil {
		o = &sourceObservation{}
		j.observations[hash] = o
	}
	o.updated = time.Now()
	return o
}

// TorrServer omits connected_seeders at zero. Never count partial
// peers, pending addresses or absent fields as known full seeds.
func (t torrentStatus) fullSeeds() int {
	if t.Seeders > 0 && t.Seeders <= t.Peers {
		return t.Seeders
	}
	return 0
}

func (j *Jackett) noteTorrent(t torrentStatus) {
	hash := canonicalHash(t.Hash)
	if hash == "" {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	v := &j.observationLocked(hash).recent
	// A fully buffered torrent can drop all connections before the
	// player closes. Keep the last positive observation on its own TTL.
	if t.Peers <= 0 && v.Peers > 0 && now()-v.Seen <= 120000 {
		return
	}
	v.Peers = max(0, t.Peers)
	v.EngineSeeds = t.fullSeeds()
	v.Metadata = len(t.Files) > 0
	v.Seen = now()
}

func (j *Jackett) noteInspection(hash string, files []File, m *Media) {
	if hash == "" || m == nil || m.Warning != "" || m.Width <= 0 {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	o := j.observationLocked(hash)
	o.files = files
	if o.checked == nil {
		o.checked = make(map[int]*Media)
	}
	o.checked[m.FileID] = m
}

// A pack can have different tracks and availability in every episode.
// Reuse per-file results only when the picker identifies a single target.
func (j *Jackett) sourceEvidence(src Source, title Title) (Tracks, *Evidence) {
	j.mu.Lock()
	defer j.mu.Unlock()
	hash := src.Hash
	if hash == "" && !src.public {
		if topic, ok := j.topics[src.Download]; ok && topic.name == src.Name && topic.size == src.listedSize && time.Now().Before(topic.expires) {
			hash = topic.hash
		}
	}
	o := j.observations[hash]
	if o == nil {
		return Tracks{}, nil
	}
	var tracks Tracks
	v := o.recent
	if len(o.checked) > 0 || len(o.played) > 0 {
		if id, _, err := choose(o.files, title, nil); err == nil && id > 0 {
			if src.Hash != "" && o.checked[id] != nil {
				tracks = inspectedTracks(o.checked[id], title.OriginalLang)
			}
			if p, ok := o.played[id]; ok && now()-p.At <= playbackTTL.Milliseconds() {
				v.Playback = &p
			}
		}
	}
	if now()-v.Seen > 120000 {
		v.Seen = 0
		v.Peers = 0
		v.EngineSeeds = 0
		v.Metadata = false
	}
	// A signed-in release can resolve to the same hash as a public
	// magnet. The public sampler cannot use the account's announce URL.
	if !src.public || now()-v.Scraped > 300000 {
		v.Scraped = 0
		v.Seeds = nil
		v.Leechers = nil
		v.Result = ""
	}
	if src.public {
		v.Live = o.sample.evidence(title)
	}
	// File headers describe immutable content. Keep those hints when the
	// hash matches exactly, independently of how the peers were reached.
	if src.Hash != "" && !tracks.Inspected {
		v.FileHints = o.fileHints(title)
	}
	if v.Seen == 0 && v.Scraped == 0 && v.Live == nil && v.FileHints == nil && v.Playback == nil {
		return tracks, nil
	}
	return tracks, &v
}

type availabilityRow struct {
	ID string `json:"id"`
	Tracks
	Evidence *Evidence `json:"evidence"`
}

// Looking at a row must never add a torrent to the engine. A single
// loopback list request covers all visible rows without waking idle hashes.
func (a *App) availability(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if !readBody(w, r, &req) {
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 15 {
		bad(w, errors.New("Select up to 15 releases"))
		return
	}
	handles := make(map[string]handle)
	wanted := make(map[string]bool)
	a.search.mu.Lock()
	for _, id := range req.IDs {
		if h, ok := a.search.handles[id]; ok && time.Now().Before(h.expires) {
			handles[id] = h
			if h.src.Hash != "" {
				wanted[h.src.Hash] = true
			}
		}
	}
	a.search.mu.Unlock()
	if len(handles) == 0 {
		bad(w, errors.New("Release expired. Run the search again"))
		return
	}
	if state, _ := a.snapshot(); len(wanted) > 0 && !state.Active {
		ctx, cancel := context.WithTimeout(r.Context(), 1300*time.Millisecond)
		defer cancel()
		var torrents []torrentStatus
		if a.engine.request(ctx, "/torrents", map[string]string{"action": "list"}, &torrents) == nil {
			for _, item := range torrents {
				if hash := canonicalHash(item.Hash); wanted[hash] {
					a.search.noteTorrent(item)
				}
			}
		}
	}
	out := make([]availabilityRow, 0, len(handles))
	for id, h := range handles {
		tracks, evidence := a.search.sourceEvidence(h.src, h.title)
		out = append(out, availabilityRow{ID: id, Tracks: tracks, Evidence: evidence})
	}
	send(w, out)
}
