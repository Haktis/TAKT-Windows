package main

import (
	"context"
	"encoding/xml"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Indexer struct {
	Route     `xml:"-"`
	Direct    bool       `xml:"-" json:"direct"`
	Proxy     bool       `xml:"-" json:"proxy"`
	Automatic bool       `xml:"-" json:"automatic"`
	Test      *RouteTest `xml:"-" json:"test,omitempty"`
	blocked   bool
	Type      string `xml:"type" json:"-"`
	ID        string `xml:"id,attr" json:"id"`
	Name      string `xml:"title" json:"name"`
	Language  string `xml:"language" json:"language"`
}
type jackettResult struct {
	Details, Description                      string
	topic                                     string
	Title, Tracker, InfoHash, Link, MagnetURI string
	Seeders, Peers                            *int
	Size                                      int64
	Category                                  []int
	Languages, Subs                           []string
}
type Report struct {
	Via     string `json:"via,omitempty"`
	Tracker string `json:"tracker"`
	Seeds   *int   `json:"seeds"`
	Peers   *int   `json:"peers,omitempty"`
}
type Release struct {
	Episode    bool   `json:"episode,omitempty"`
	Live       bool   `json:"live,omitempty"`
	Scrapable  bool   `json:"scrapable,omitempty"`
	Sampleable bool   `json:"sampleable,omitempty"`
	Detail     string `json:"detail,omitempty"`
	Duration   int    `json:"duration,omitempty"`
	From       string `json:"from,omitempty"`
	NoSubs     bool   `json:"noSubs,omitempty"`
	Checkable  bool   `json:"checkable,omitempty"`
	Tracks
	Range        []string  `json:"range,omitempty"`
	Reports      []Report  `json:"reports,omitempty"`
	Evidence     *Evidence `json:"evidence,omitempty"`
	originalLang string

	Edition   string   `json:"edition,omitempty"`
	Caution   string   `json:"caution,omitempty"`
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Trackers  []string `json:"trackers"`
	Size      int64    `json:"size"`
	Seeds     *int     `json:"seeds"`
	Quality   string   `json:"quality"`
	Encode    string   `json:"encode"`
	Format    string   `json:"format"`
	Languages []string `json:"languages"`
	Reasons   []string `json:"reasons"`
	Score     int      `json:"score"`
}
type Search struct {
	Query string `json:"query"`
	Title Title  `json:"title"`
	Cut   string `json:"cut"`
}
type Batch struct {
	Unavailable []string   `json:"unavailable,omitempty"`
	Total       int        `json:"total"`
	Done        int        `json:"done"`
	Failed      int        `json:"failed"`
	Tracker     string     `json:"tracker,omitempty"`
	Error       string     `json:"error,omitempty"`
	Releases    []*Release `json:"releases,omitempty"`
}
type handle struct {
	refs    []listingRef
	probe   *peerRequest
	src     Source
	title   Title
	expires time.Time
}
type receipt struct {
	id      string
	src     Source
	expires time.Time
}

// A signed-in search returns a topic number instead of a hash. This link is
// for recent local observations only. Never turn it into a download identity
// or give it to the public sampler.
type verifiedTopic struct {
	hash, name string
	size       int64
	expires    time.Time
}
type Jackett struct {
	portable     *portableSettings
	sampler      *peerSampler
	listings     *listingCache
	ru           *ruBrowser
	store        *Store
	proxied      *Jackett
	guard        func(context.Context) string
	priority     []string
	health       map[string]*RouteTest
	base, key    string
	mu           sync.Mutex
	handles      map[string]handle
	lastFetch    *receipt
	observations map[string]*sourceObservation
	topics       map[string]verifiedTopic
	checking     bool
	scraping     bool
}

func (j *Jackett) remember(id string, s Source, title Title, refs ...listingRef) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handles == nil {
		j.handles = make(map[string]handle)
	}
	h, ok := j.handles[id]
	if !ok {
		h = handle{src: s, title: Title{Kind: title.Kind, Season: title.Season, Episode: title.Episode, OriginalLang: title.OriginalLang}, expires: time.Now().Add(4 * time.Hour)}
	} else if s.Hash != "" && h.src.Hash == s.Hash {
		// Keep each distinct origin private and preserve its own tracker list.
		same := func(v Source) bool { return v.Download == s.Download && v.Magnet == s.Magnet }
		if !same(h.src) && !slices.ContainsFunc(h.src.alternatives, same) {
			h.src.alternatives = append(slices.Clone(h.src.alternatives), s)
		}
	}
	for _, ref := range refs {
		if ref.site != "" && !slices.Contains(h.refs, ref) {
			h.refs = append(slices.Clone(h.refs), ref)
		}
	}
	j.handles[id] = h
}
func (j *Jackett) lookup(id string) (Source, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if h, ok := j.handles[id]; ok && time.Now().Before(h.expires) {
		if f := j.lastFetch; f != nil && f.id == id && time.Now().Before(f.expires) && f.src.Hash == h.src.Hash {
			return f.src, nil
		}
		return h.src, nil
	}
	return Source{}, errors.New("Release expired. Run the search again")
}

// Some Jackett tickets have no hash until the metadata arrives. Attach
// the verified identity for subsequent inspection and keep only the last
// checked payload, so inspecting it does not redeem its ticket twice.
func (j *Jackett) resolved(id string, s Source) {
	if id == "" || s.Hash == "" {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	h, ok := j.handles[id]
	if !ok || (h.src.Hash != "" && h.src.Hash != s.Hash) || time.Now().After(h.expires) {
		return
	}
	h.src.Hash = s.Hash
	j.handles[id] = h
	if !h.src.public && h.src.listedSize > 0 && strings.HasPrefix(h.src.Download, "ru-web:") &&
		topicID.MatchString(strings.TrimPrefix(h.src.Download, "ru-web:")) {
		if j.topics == nil {
			j.topics = make(map[string]verifiedTopic)
		}
		j.topics[h.src.Download] = verifiedTopic{s.Hash, h.src.Name, h.src.listedSize, h.expires}
	}
	if h.src.public && h.src.Download != "" && (len(s.Torrent) > 0 || s.Magnet != "") {
		j.lastFetch = &receipt{id: id, src: s, expires: time.Now().Add(5 * time.Minute)}
	}
}
func (j *Jackett) prune() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.lastFetch != nil && time.Now().After(j.lastFetch.expires) {
		j.lastFetch = nil
	}
	for k, v := range j.observations {
		if time.Since(v.updated) > 4*time.Hour {
			delete(j.observations, k)
			continue
		}
		for id, p := range v.played {
			if now()-p.At > playbackTTL.Milliseconds() {
				delete(v.played, id)
			}
		}
	}
	for k, h := range j.handles {
		if time.Now().After(h.expires) {
			delete(j.handles, k)
		}
	}
	for k, topic := range j.topics {
		if time.Now().After(topic.expires) {
			delete(j.topics, k)
		}
	}
}

var safeIndexer = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

func (j *Jackett) readIndexers(ctx context.Context) ([]Indexer, error) {
	if j.key == "" {
		return nil, errors.New("Set jackettKey in TAKT’s local configuration to search trackers")
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", j.base+"/api/v2.0/indexers/all/results/torznab/api?t=indexers&configured=true&apikey="+url.QueryEscape(j.key), nil)
	resp, err := localHTTP.Do(req)
	if err != nil {
		return nil, errors.New("Jackett is unavailable. Check the local service")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("Jackett refused the request. Check the API key")
	}
	var x struct {
		Items []Indexer `xml:"indexer"`
	}
	b, err := limited(resp.Body, 12<<20)
	if err != nil || xml.Unmarshal(b, &x) != nil {
		return nil, errors.New("Cannot read the Jackett indexer list")
	}
	var out []Indexer
	for _, v := range x.Items {
		if safeIndexer.MatchString(v.ID) && v.ID != "." && v.ID != ".." {
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, nil
}
func (j *Jackett) query(ctx context.Context, idx Indexer, q string) ([]jackettResult, error) {
	u := j.base + "/api/v2.0/indexers/" + idx.ID + "/results?" + url.Values{"apikey": {j.key}, "Query": {q}}.Encode()
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	var out struct {
		Results  []jackettResult
		Indexers []struct {
			Status any
			Error  string
		}
	}
	client := localHTTP
	if idx.ID == "rutracker" {
		// Its login helper can occupy the full 55 s timeout.
		longer := *localHTTP
		longer.Timeout = 66 * time.Second
		client = &longer
	}
	if err := fetchJSON(client, req, &out); err != nil {
		switch err {
		case unreachable, serviceStatus(502), serviceStatus(503), serviceStatus(504):
			return nil, transportFailure
		}
		return nil, err
	}
	if len(out.Indexers) > 0 && (out.Indexers[0].Error != "" || out.Indexers[0].Status == "Error") {
		return nil, classify(out.Indexers[0].Error)
	}
	return out.Results, nil
}

// Only accept Jackett's own download endpoint. A browser cannot provide
// download URLs, filenames, or mpv arguments.
func (j *Jackett) safeLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && u.Scheme+"://"+u.Host == j.base && strings.HasPrefix(u.Path, "/dl/") && !strings.Contains(u.Path, "..")
}

// Torznab also returns tracker-specific IDs. Preserve unknown/general
// categories, but skip explicit non-video categories and adult results.
func videoCategory(categories []int) bool {
	video, other := false, false
	for _, c := range categories {
		switch c / 1000 {
		case 6:
			return false
		case 2, 5:
			video = true
		case 1, 3, 4, 7:
			other = true
		}
	}
	return video || !other
}
func (j *Jackett) source(row jackettResult) (Source, bool) {
	if !videoCategory(row.Category) {
		return Source{}, false
	}
	if topicID.MatchString(row.topic) {
		return Source{Name: clean(row.Title, 500), Download: "ru-web:" + row.topic, listedSize: row.Size}, row.Title != ""
	}
	var s Source
	if m, err := magnetSource(first(row.MagnetURI, row.Link)); err == nil {
		s = m
	}
	if j.safeLink(row.Link) {
		s.Download = row.Link
	}
	known := canonicalHash(row.InfoHash)
	if s.Hash == "" {
		s.Hash = known
	} else if known != "" && s.Hash != known {
		return Source{}, false
	}
	if s.Magnet == "" && s.Download == "" && s.Hash != "" {
		s.Magnet = "magnet:?xt=urn:btih:" + s.Hash
	}
	s.Name = clean(row.Title, 500)
	return s, s.Name != "" && (s.Download != "" || s.Magnet != "")
}
func (j *Jackett) download(ctx context.Context, s Source) (Source, error) {
	// Every alternate was issued by Jackett for the same known hash. Never
	// rewrite download URLs or combine tracker lists from different origins.
	alternatives := s.alternatives
	s.alternatives = nil
	if len(alternatives) == 0 || s.Hash == "" || s.retrieval != nil && !s.public {
		return j.retrieve(ctx, s)
	}
	var err error
	for _, candidate := range append([]Source{s}, alternatives...) {
		if ctx.Err() != nil {
			return s, ctx.Err()
		}
		if candidate.Hash != s.Hash || candidate.public != s.public {
			continue
		}
		attempt, cancel := context.WithTimeout(ctx, 15*time.Second)
		var resolved Source
		resolved, err = j.retrieve(attempt, candidate)
		cancel()
		if err == nil {
			resolved.Name = s.Name
			return resolved, nil
		}
	}
	return s, err
}

func (j *Jackett) fetchSource(ctx context.Context, s Source) (Source, error) {
	if s.Magnet != "" || len(s.Torrent) > 0 {
		return s, nil
	}
	if !j.safeLink(s.Download) {
		return s, errors.New("No usable torrent or magnet")
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", s.Download, nil)
	resp, err := localHTTP.Do(req)
	if err != nil {
		return s, transportFailure
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 3 {
		if m, err := magnetSource(resp.Header.Get("Location")); err == nil && (s.Hash == "" || s.Hash == m.Hash) {
			m.Name = s.Name
			m.public = s.public
			return m, nil
		}
		return s, errors.New("Unsupported external redirect from Jackett")
	}
	switch resp.StatusCode {
	case 502, 503, 504:
		return s, transportFailure
	case 500:
		// Different Jackett versions wrap transport errors in HTTP 500.
		// Inspect only enough to identify an explicit failure, never log it.
		details, _ := limited(resp.Body, 64<<10)
		if cause := classify(string(details)); cause == transportFailure || cause == slowRoute {
			return s, transportFailure
		} else {
			return s, cause
		}
	}
	b, err := limited(resp.Body, torrentLimit)
	if resp.StatusCode != 200 || err != nil || len(b) < 20 || b[0] != 'd' {
		return s, errors.New("Jackett did not return torrent metadata")
	}
	hash, err := torrentHash(b)
	if err != nil {
		return s, err
	}
	if s.Hash != "" && s.Hash != hash {
		return s, errors.New("Jackett returned a different torrent")
	}
	s.Hash = hash
	s.Torrent = b
	s.Download = ""
	return s, nil
}

var (
	stereoRE       = regexp.MustCompile(`(?i)(?:\b3d\b|half[ ._-]?(?:sbs|ou)|side.by.side|\bhsbs\b|\bhoub?\b)`)
	notVideoRE     = regexp.MustCompile(`(?i)\b(?:audiobook|wallpapers?|soundtrack|ost|trailer|screenplay|gameplay|subtitles.only)\b|аудиокнига|саундтрек|трейлер`)
	titleGap       = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	epRangeRE      = regexp.MustCompile(`(?i)s\d{1,2}[ ._-]*e(\d{1,4})\s*[-–]\s*(?:s\d\d)?e?(\d{1,4})`)
	seasonsRE      = regexp.MustCompile(`(?i)(?:^|[^a-zа-я0-9])(?:seasons?|s|сезон[ыа]?)[ .:_-]*(\d{1,2})\s*[-–]\s*s?(\d{1,2})(?:\D|$)`)
	russianRangeRE = regexp.MustCompile(`(?i)(?:серии|episodes?)\s*[:.]?\s*(\d{1,4})\s*[-–]\s*(\d{1,4})(?:\D|$)`)
	yearRE         = regexp.MustCompile(`[\[( ]((?:19|20)\d{2})[\]) ]`)
	codecRE        = regexp.MustCompile(`(?i)\b(?:[hx]\.?26[45]|hevc|avc|av1|vp9)\b`)
	formatRE       = regexp.MustCompile(`(?i)(?:bd[ ._-]?)?remux|uhd bd|blu[ ._-]?ray|bdrip|web[ ._-]?dl|webrip|hdtv|dvdrip|camrip|telesync`)
	packRE         = regexp.MustCompile(`(?i)(?:complete|season|сезон|серии|\d{1,3}\s*(?:-|из|–)\s*\d{1,3}(?:[^\d]|$)|\bs\d\d\b)`)
	ratioRE        = regexp.MustCompile(`(?i)\b(?:2[.,](?:35|39|40)|21[:x]9|ultrawide)\b`)
	editionRE      = regexp.MustCompile(`(?i)extended|theatrical|director.?s?[ ._-]cut|final[ ._-]cut|unrated|режисс[её]рск|расширенн|театральн`)
)

func languageCode(s string) string {
	x := strings.ToLower(strings.TrimSpace(s))
	switch x {
	case "ru", "rus", "russian", "русский", "русск":
		return "rus"
	case "en", "eng", "english", "английск":
		return "eng"
	case "ja", "jp", "jpn", "jap", "japanese", "японск":
		return "jpn"
	case "zh", "chi", "zho":
		return "zho"
	case "de", "ger", "deu":
		return "deu"
	case "fr", "fra", "fre":
		return "fra"
	case "ua", "uk", "ukr":
		return "ukr"
	case "es", "esp":
		return "spa"
	case "it":
		return "ita"
	case "pt":
		return "por"
	case "sub", "subs", "субтитр":
		return "sub"
	}
	if lang := releaseLangs[x]; lang != "" {
		return strings.ToLower(lang)
	}
	return x
}

// Some sites give Jackett track language lists outside the title. Admit
// recognized codes and names only, keeping subtitle languages separate.
func (row jackettResult) tracks(originalLang string) Tracks {
	text := row.Title
	for _, group := range []struct {
		tag   string
		names []string
	}{{"Audio", row.Languages}, {"Subs", row.Subs}} {
		var labels []string
		for _, raw := range group.names {
			for _, word := range words(clean(raw, 60)) {
				if lang := releaseLanguage(strings.ToUpper(languageCode(word))); lang != "" {
					addUnique(&labels, lang)
				}
			}
		}
		if len(labels) > 0 {
			text += " | " + group.tag + " " + strings.Join(labels, " ")
		}
	}
	return releaseTracks(text, originalLang)
}

// Descriptions often list only audio or only subtitles. Keep the other
// field from earlier sources of this hash, including structured Jackett tags.
func (r *Release) addTrackDetails(row jackettResult, site string, newName bool) {
	if newName || len(row.Languages)+len(row.Subs) > 0 {
		extra := row.tracks(r.originalLang)
		current := listing{Tracks: r.Tracks, NoSubs: r.NoSubs}
		if r.From == "" || !current.hasAudio() {
			for _, a := range extra.Audio {
				addUnique(&r.Audio, a)
			}
			r.Multi = r.Multi || extra.Multi
		}
		if r.From == "" || !current.hasSubs() {
			for _, sub := range extra.Subs {
				r.addSub(sub)
			}
		}
		r.compact()
	}
	if row.Description == "" || row.Description == row.Title || len(row.Description) >= 64000 {
		return
	}
	info := trackListing(row.Description, r.originalLang, site)
	if info.From != "" {
		info.supplement(listing{Tracks: r.Tracks, NoSubs: r.NoSubs})
		r.Tracks = info.Tracks
		r.From = info.From
		r.NoSubs = info.NoSubs
	}
	if info.Duration > 0 {
		r.Duration = info.Duration
	}
}

func edition(name string) string {
	tag := strings.ToLower(editionRE.FindString(name))
	switch {
	case strings.HasPrefix(tag, "director"), strings.HasPrefix(tag, "режисс"):
		return "Director’s cut"
	case strings.HasPrefix(tag, "theatrical"), strings.HasPrefix(tag, "театральн"):
		return "Theatrical"
	case strings.HasPrefix(tag, "extended"), strings.HasPrefix(tag, "расширенн"):
		return "Extended"
	case strings.HasPrefix(tag, "final"):
		return "Final cut"
	case tag == "unrated":
		return "Unrated"
	}
	return ""
}

func eligible(name string, s Search) bool {
	t := s.Title
	if t.Kind == "movie" && t.Year != "" {
		if m := yearRE.FindStringSubmatch(strings.NewReplacer(".", " ", "_", " ").Replace(name)); m != nil && m[1] != t.Year && !strings.Contains(t.Name, m[1]) && !strings.Contains(t.Original, m[1]) {
			return false
		}
	}
	if t.Episode > 0 {
		if m := seasonsRE.FindStringSubmatch(name); m != nil {
			if t.Season < integer(m[1]) || t.Season > integer(m[2]) {
				return false
			}
		} else if m := explicitEP.FindStringSubmatch(name); m != nil {
			if integer(m[1]) != t.Season {
				return false
			}
			if epr := epRangeRE.FindStringSubmatch(name); epr != nil {
				if t.Episode < integer(epr[1]) || t.Episode > integer(epr[2]) {
					return false
				}
			} else if integer(m[2]) != t.Episode {
				return false
			}
		} else if m := crossEP.FindStringSubmatch(name); m != nil && !(m[2] == "9" && (m[1] == "16" || m[1] == "21")) && !(m[1] == "4" && m[2] == "3") {
			if integer(m[1]) != t.Season || integer(m[2]) != t.Episode {
				return false
			}
		} else if m := seasonRE.FindStringSubmatch(name); m != nil && integer(m[1]) != t.Season {
			return false
		} else if m := russianRangeRE.FindStringSubmatch(name); m != nil {
			if t.Episode < integer(m[1]) || t.Episode > integer(m[2]) {
				return false
			}
		} else if m := epWord.FindStringSubmatch(name); m != nil && integer(m[1]) != t.Episode && !packRE.MatchString(name) {
			return false
		}
	}
	if s.Cut != "" && edition(name) != "" && edition(name) != edition(s.Cut) {
		return false
	}
	return true
}

// Only confident, ordinary video matches qualify for unattended Play.
func caution(name string, query Search, p Preferences) string {
	if query.Title.Kind == "movie" && (explicitEP.MatchString(name) || seasonsRE.MatchString(name)) {
		return "May be an episode"
	}
	if query.Cut != "" && edition(name) != edition(query.Cut) {
		return "Requested cut unconfirmed"
	}
	if stereoRE.MatchString(name) {
		return "3D presentation"
	}
	if notVideoRE.MatchString(name) {
		return "Possible extra or non-video release"
	}
	if p.Dub != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(p.Dub)) {
		return "Preferred dub unconfirmed"
	}
	if query.Title.Name == "" || query.Query != "" {
		return ""
	}
	words := func(s string) string {
		return " " + strings.TrimSpace(titleGap.ReplaceAllString(strings.ToLower(s), " ")) + " "
	}
	for _, title := range []string{query.Title.Name, query.Title.Original} {
		if title != "" && strings.Contains(words(name), words(title)) {
			return ""
		}
	}
	return "Check the title before playing"
}
func score(r *Release, p Preferences, series bool) {
	name := r.Name
	lower := strings.ToLower(name)
	r.Score = 0
	r.Edition = edition(name)
	r.Reasons = nil
	r.Languages = nil
	boost := func(value int, reason string) { r.Score += value; r.Reasons = append(r.Reasons, reason) }
	if !r.Inspected && !r.NoSubs && r.Audio == nil && r.Subs == nil {
		r.Tracks = releaseTracks(name, r.originalLang)
	}
	for _, audio := range r.Audio {
		if audio.Lang != "" {
			addUnique(&r.Languages, audio.Lang)
		}
	}
	if p.Dub != "" && strings.Contains(lower, strings.ToLower(p.Dub)) {
		boost(2000, "Preferred dub")
	}
	if p.Audio != "" && slices.Contains(r.Languages, strings.ToUpper(languageCode(p.Audio))) {
		boost(1000, "Preferred language listed")
	}
	if p.Sub != "" && p.Sub != "off" && slices.ContainsFunc(r.Subs, func(sub SubHint) bool { return strings.EqualFold(sub.Lang, languageCode(p.Sub)) }) {
		boost(160, "Preferred subtitles")
	}
	if p.Group != "" && strings.Contains(lower, strings.ToLower(p.Group)) {
		boost(580, "Preferred group")
	}
	if p.Packs && series && packRE.MatchString(name) && (!explicitEP.MatchString(name) || epRangeRE.MatchString(name)) {
		boost(500, "Season pack listed")
	}
	r.Quality = resolution(name)
	if measured := r.MeasuredQuality; measured != "" && strings.TrimRight(r.Quality, "pi") != strings.TrimRight(measured, "pi") {
		r.Quality = measured
	}
	r.Range = dynamicRange(name)
	if r.Quality != "" {
		if p.Resolution != "" && r.Quality == p.Resolution+"p" {
			boost(350, "Preferred resolution")
		}
		boost(min(integer(strings.TrimRight(r.Quality, "pi"))/10, 280), r.Quality)
	}
	r.Encode = strings.ToUpper(codecRE.FindString(name))
	r.Format = strings.ToUpper(formatRE.FindString(name))
	switch {
	case strings.Contains(r.Format, "REMUX"):
		boost(95, "Remux")
	case strings.Contains(r.Format, "BLU") || r.Format == "BDRIP":
		boost(55, "Blu-ray")
	case r.Format == "CAMRIP" || r.Format == "TELESYNC":
		r.Score -= 500
	}
	if p.Wide && ratioRE.MatchString(name) {
		boost(58, "Wide frame listed")
	}
	if r.Seeds != nil && !r.Live {
		n := max(*r.Seeds, 0)
		if n > 0 {
			boost(int(22*math.Log1p(float64(n))), strconv.Itoa(n)+" reported seeds")
		} else {
			r.Score -= 300
		}
	}
	if r.Caution != "" {
		r.Score -= 5000
	}
	if len(r.Reasons) == 0 {
		r.Reasons = []string{"Limited release metadata"}
	}
}

func (j *Jackett) search(ctx context.Context, s Search, p Preferences, emit func(Batch) error) error {
	idx, err := j.indexers(ctx)
	if err != nil {
		return err
	}
	if len(idx) == 0 {
		return errors.New("Configure at least one tracker in Jackett")
	}
	idx = slices.DeleteFunc(idx, func(i Indexer) bool { return i.Search == disabled })
	if len(idx) == 0 {
		return errors.New("All indexers are off. Enable one in Settings → Network")
	}
	j.prune()
	query := clean(first(s.Query, s.Title.Name), 180)
	if query == "" || (s.Title.Name == "" && len([]rune(query)) < 2) {
		return errors.New("Enter at least two characters")
	}
	batch := Batch{Total: len(idx)}
	if err = emit(batch); err != nil {
		return err
	}
	type reply struct {
		route, term string
		idx         Indexer
		rows        []jackettResult
		err         error
	}
	result := make(chan reply, len(idx))
	tasks := make(chan Indexer, len(idx))
	j.schedule(idx)
	for _, v := range idx {
		tasks <- v
	}
	close(tasks)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for range min(7, len(idx)) {
		go func() {
			for i := range tasks {
				if ctx.Err() != nil {
					return
				}
				q, alt := query, clean(s.Title.Original, 180)
				if s.Query != "" || strings.EqualFold(q, alt) {
					alt = ""
				}
				if strings.HasPrefix(i.Language, "ru") {
					if name := clean(s.Title.SearchName, 180); s.Query == "" && name != "" && !strings.EqualFold(name, q) {
						q, alt = name, q
					}
				} else if alt != "" {
					q, alt = alt, q
				}
				rows, term, test, e := j.routedQuery(ctx, i, q, alt)
				var route string
				if test != nil {
					route = test.Route
				}
				result <- reply{route: route, term: term, idx: i, rows: rows, err: e}
			}
		}()
	}
	merged := map[string]*Release{}
	for range idx {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case got := <-result:
			batch.Done++
			batch.Tracker = got.idx.Name
			batch.Releases = nil
			if got.err != nil {
				batch.Unavailable = append(batch.Unavailable, got.idx.Name)
				batch.Failed++
			}
			changed := map[string]*Release{}
			for _, row := range got.rows {
				if !eligible(row.Title, s) {
					continue
				}
				src, ok := j.client(got.route).source(row)
				if !ok {
					continue
				}
				if row.Seeders != nil && *row.Seeders < 0 {
					row.Seeders = nil
				}
				src.public = got.idx.Type == "public"
				if src.Download != "" {
					src.retrieval = &retrieval{indexer: got.idx, term: got.term, route: got.route}
				}
				key := first(src.Hash, src.Download)
				r, exists := merged[key]
				if !exists {
					r = &Release{ID: token(), Name: src.Name, Size: row.Size, Seeds: row.Seeders, originalLang: s.Title.OriginalLang}
					r.Checkable = src.public && (src.Magnet == "" || len(advertised(src)) > 0)
					r.Tracks, r.Evidence = j.sourceEvidence(src, s.Title)
					merged[key] = r
				} else if row.Seeders != nil && (r.Seeds == nil || *row.Seeders > *r.Seeds) {
					r.Seeds = row.Seeders
				}
				row.InfoHash = src.Hash
				ref := listingFor(got.idx, row, got.route)
				j.remember(r.ID, src, s.Title, ref)
				r.Episode = s.Title.Kind == "series"
				r.Live = j.sampler != nil
				if r.Live {
					r.Seeds = nil // the UI previews individual reports, never scores them as measured
					// The first source owns the handle. A later duplicate
					// from a public site cannot expose an account release.
					j.mu.Lock()
					owner := j.handles[r.ID].src
					j.mu.Unlock()
					_, r.Sampleable = owner.sampleTarget()
					r.Scrapable = len(scrapeEndpoints(owner)) > 0
					r.Checkable = owner.public && owner.Magnet == "" && owner.Download != ""
				}
				if r.Duration == 0 {
					r.Duration = seconds(s.Title.Runtime)
				}
				if ref.site != "" && !r.Inspected {
					r.Detail = ref.site
				}
				if !r.Inspected {
					row.Title = src.Name
					r.addTrackDetails(row, got.idx.ID, !exists || r.Name != src.Name)
				}
				if r.Size <= 0 && row.Size > 0 {
					r.Size = row.Size
				}
				if row.Peers != nil && *row.Peers < 0 {
					row.Peers = nil
				}
				if !slices.Contains(r.Trackers, got.idx.Name) {
					r.Trackers = append(r.Trackers, got.idx.Name)
					r.Reports = append(r.Reports, Report{got.route, got.idx.Name, row.Seeders, row.Peers})
				}
				r.Caution = caution(r.Name, s, p)
				score(r, p, s.Title.Kind == "series")
				changed[key] = r
			}
			for _, r := range changed {
				batch.Releases = append(batch.Releases, r)
			}
			slices.SortFunc(batch.Releases, func(a, b *Release) int { return b.Score - a.Score })
			if err = emit(batch); err != nil {
				return err
			}
		}
	}
	return nil
}
