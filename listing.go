package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/text/encoding/charmap"
)

// Use only release references supplied by the correct public indexer.
// Reconstruct the path from the topic number. Never follow a link from
// the browser, a redirect or one of the comments below a tracker post.
type listingRef struct {
	site, id, via string
	fallback      bool
	hash          string
}
type listing struct {
	HeaderBytes int64 `json:"headerBytes,omitempty"`
	Sampleable  bool  `json:"sampleable,omitempty"`
	Tracks
	From     string `json:"from,omitempty"`
	Duration int    `json:"duration,omitempty"`
	Codec    string `json:"codec,omitempty"`
	NoSubs   bool   `json:"noSubs,omitempty"`
}

func (v listing) hasAudio() bool {
	return slices.ContainsFunc(v.Audio, func(a AudioHint) bool { return a.Lang != "" })
}
func (v listing) hasSubs() bool {
	return v.NoSubs || slices.ContainsFunc(v.Subs, func(s SubHint) bool { return s.Lang != "" })
}

// Two indexers may describe different parts of the same public hash.
// Fill holes without mixing the attributes of unrelated streams.
func (v *listing) supplement(w listing) {
	used := false
	if !v.hasAudio() && (w.hasAudio() || len(v.Audio) == 0 && len(w.Audio) > 0) {
		v.Audio = w.Audio
		v.Multi = w.Multi
		used = true
	}
	if !v.hasSubs() && (w.hasSubs() || len(v.Subs) == 0 && len(w.Subs) > 0) {
		v.Subs = w.Subs
		v.NoSubs = w.NoSubs
		used = true
	}
	if v.Duration == 0 {
		v.Duration = w.Duration
	}
	if v.Codec == "" {
		v.Codec = w.Codec
	}
	if used && w.From != "" && !slices.Contains(strings.Split(v.From, " + "), w.From) {
		if v.From != "" {
			v.From += " + "
		}
		v.From += w.From
	}
}

var (
	rutorPath      = regexp.MustCompile(`^/torrent/([1-9][0-9]{0,9})(?:/[^/]*)?$`)
	joinedHeader   = regexp.MustCompile(`(?i)([^\s])(перевод|оригинальная аудиодорожка|субтитры|аудио(?:[ #№-]*[0-9]{1,2})?|продолжительность|видео|режисс[её]р|в ролях|озвучка|язык озвучки)\s*:`)
	infoHeader     = regexp.MustCompile(`(?i)^(оригинальная аудиодорожка|языки? (?:озвучки|аудио|звука|перевода|субтитров)|аудио(?:дорожк[аи])?|аудио[ -]дорожк[аи]|звуков(?:ая|ые) дорожк[аи]|звук|audio(?: tracks?)?|субтитры?|сабы|subs?|subtitles?|озвучка|перевод|продолжительность|длительность|время|runtime|duration|видео|video)(?:[\s\-№#.]*(?:\d{1,2}|[ivx]{1,3}))?(?:\s*\([^)]{1,40}\))?\s*(?::|[-–—])\s*(.*)$`)
	durationRE     = regexp.MustCompile(`(?:^|[^0-9])(\d{1,2}):([0-5]\d):([0-5]\d)(?:$|[^0-9])`)
	minutesRE      = regexp.MustCompile(`(?i)^(?:(\d{1,2})\s*(?:h|ч)[^0-9]{0,8})?(\d{1,3})\s*(?:m|мин)`)
	absentRE       = regexp.MustCompile(`(?i)^(?:отсутству|нет(?:$|[ .,!])|none|no\b|без субтитр|не предусмотрен)`)
	dubbedRE       = regexp.MustCompile(`(?i)дублирован|дубляж|закадров|многоголос|двухголос|одноголос|авторский|любительский|профессиональный`)
	formatREInPage = regexp.MustCompile(`(?i)\b(?:HEVC|H\.?26[45]|[Xx]26[45]|AVC|AV1|VP9)\b`)
)

func listingFor(idx Indexer, row jackettResult, via string) listingRef {
	if idx.ID == ruWebID && topicID.MatchString(row.topic) {
		return listingRef{site: ruWebID, id: row.topic, via: proxy}
	}
	if idx.Type != "public" {
		return listingRef{}
	}
	u, e := url.Parse(row.Details)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.RawPath != "" && u.RawPath != u.Path {
		return listingRef{}
	}
	fallback := idx.Automatic && idx.Search == auto && idx.Direct && idx.Proxy && !idx.blocked
	switch idx.ID {
	case "rutor":
		if m := rutorPath.FindStringSubmatch(u.Path); len(m) > 0 && u.Host == "rutor.info" && u.RawQuery == "" {
			return listingRef{site: idx.ID, id: m[1], via: via, fallback: fallback}
		}
	case "noname-club":
		topic := u.Query().Get("t")
		if u.Host == "nnmclub.to" && u.Path == "/forum/viewtopic.php" && topicID.MatchString(topic) && u.RawQuery == "t="+topic {
			return listingRef{site: idx.ID, id: topic, via: via, fallback: fallback}
		}
	}
	return publicListing(idx.ID, u, via, fallback, row.InfoHash)
}

func (ref listingRef) address() string {
	switch ref.site {
	case "rutor":
		if topicID.MatchString(ref.id) {
			return "https://rutor.info/torrent/" + ref.id + "/"
		}
	case "noname-club":
		if topicID.MatchString(ref.id) {
			return "https://nnmclub.to/forum/viewtopic.php?t=" + ref.id
		}
	default:
		return ref.publicAddress()
	}
	return ""
}
func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func pageBody(body []byte, ref listingRef) (string, string) {
	if ref.site == "thepiratebay" {
		return bayDescription(body, ref)
	}
	if !utf8.Valid(body) {
		body, _ = charmap.Windows1251.NewDecoder().Bytes(body)
	}
	doc, e := html.Parse(strings.NewReader(string(body)))
	if e != nil {
		return "", ""
	}
	var root *html.Node
	var hash string
	if ref.site == "yts" {
		return ytsDescription(doc, ref.hash)
	}
	// NoNaMe returns a Jackett ticket with no hash. Its topic page
	// publishes a single magnet next to the file. Only that hash is
	// needed for peer discovery, never copy passkeys or torrent links.
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if root == nil && (ref.site == "noname-club" && slices.Contains(strings.Fields(attr(n, "class")), "postbody") ||
			ref.site == "nyaasi" && attr(n, "id") == "torrent-description" ||
			ref.site == "therarbg" && hasClass(n, "desc") ||
			ref.site == "rutor" && attr(n, "id") == "details") {
			root = n
		}
		if (ref.site == "nyaasi" || ref.site == "therarbg") && n.Data == "a" && hash == "" && strings.HasPrefix(attr(n, "href"), "magnet:?") {
			if src, err := magnetSource(attr(n, "href")); err == nil {
				hash = src.Hash
			}
		}
		if n.Data == "a" && ref.site == "noname-club" && strings.HasPrefix(attr(n, "href"), "magnet:?") {
			if src, err := magnetSource(attr(n, "href")); err == nil {
				src.public = true
				if _, ok := peerTarget(src); !ok {
					hash = "multiple"
					continue
				}
				if hash != "" && src.Hash != hash {
					hash = "multiple"
				} else {
					hash = src.Hash
				}
			}
		}
	}
	if root == nil || ref.hash != "" && hash != ref.hash {
		return "", ""
	}
	var buf strings.Builder
	var visit func(*html.Node, int)
	visit = func(n *html.Node, depth int) {
		if buf.Len() > 96000 || depth > 80 {
			return
		}
		if n.Type == html.TextNode {
			buf.WriteString(n.Data)
			return
		}
		if n.Type != html.ElementNode || oneOf(n.Data, "noscript", "script", "style", "iframe", "blockquote", "form", "object") {
			return
		}
		if strings.Contains(attr(n, "class"), "quote") {
			return
		}
		if oneOf(n.Data, "br", "li", "p", "div", "tr", "hr", "pre") {
			buf.WriteByte('\n')
		}
		if n.Data == "td" || n.Data == "th" {
			buf.WriteByte(' ')
		}
		if n.Data == "img" {
			if lang := releaseLanguage(attr(n, "alt")); lang != "" {
				buf.WriteString(" " + lang + " ")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c, depth+1)
		}
		if oneOf(n.Data, "li", "p", "div", "tr") {
			buf.WriteByte('\n')
		}
	}
	visit(root, 0)
	return buf.String(), canonicalHash(hash)
}

func seconds(s string) int {
	if m := durationRE.FindStringSubmatch(s); m != nil {
		return integer(m[1])*3600 + integer(m[2])*60 + integer(m[3])
	}
	if m := minutesRE.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		return integer(m[1])*3600 + integer(m[2])*60
	}
	return 0
}

func detailLang(raw string) string {
	switch strings.ToLower(raw) {
	case "рус", "русс":
		return "RUS"
	case "анг", "англ":
		return "ENG"
	case "ru", "en", "uk", "de", "fr", "es", "it", "ja", "pt", "jp":
		return strings.ToUpper(languageCode(raw))
	}
	if lang := extraLanguages[strings.ToLower(raw)]; lang != "" {
		return lang
	}
	return releaseLanguage(raw)
}

func (info *listing) subLine(value string) {
	if absentRE.MatchString(value) {
		info.NoSubs = true
		return
	}
	// A qualifier on a particular subtitle language ends at the next
	// language. Parenthesised commas do not start a new language.
	var sub SubHint
	push := func() {
		if sub.Lang != "" || sub.Format != "" || len(sub.Types) > 0 {
			info.addSub(sub)
		}
	}
	for _, word := range words(value) {
		if lang := detailLang(word); lang != "" {
			if sub.Lang != "" {
				push()
				sub = SubHint{}
			}
			sub.Lang = lang
		} else if kind := subType(strings.ToLower(word)); kind != "" {
			addUnique(&sub.Types, kind)
		} else if format := subFormat(word); format != "" {
			sub.Format = format
		}
	}
	push()
}

func audioRoles(value string) []AudioHint {
	var roles []AudioHint
	for _, word := range words(value) {
		kind, variant := audioKind(word, false)
		if kind == "" {
			continue
		}
		if kind == "Voice-over" && len(roles) > 0 && roles[len(roles)-1].Kind == kind {
			if variant != "" {
				roles[len(roles)-1].Variant = variant
			}
			continue
		}
		addUnique(&roles, AudioHint{Kind: kind, Variant: variant, Studio: studio(value)})
	}
	return roles
}
func (info *listing) audioLine(value string, original string) {
	var langs []string
	for _, word := range words(value) {
		if lang := detailLang(word); lang != "" {
			addUnique(&langs, lang)
		}
	}
	if len(langs) == 0 {
		return
	}
	info.appendAudio(langs, audioRoles(value), original)
}
func trackListing(text, original, site string) listing {
	original = strings.ToUpper(languageCode(original))
	var info listing
	var translation, prev string
	text = plainListing(text)
	text = joinedHeader.ReplaceAllString(text, "$1\n$2:")
	info.readSections(text, original)
	var unlabelledDub bool
	var hasSound bool
	for _, line := range strings.Split(text, "\n") {
		line = clean(line, 900)
		if line == "" {
			continue
		}
		if len(info.Audio) >= 40 || len(info.Subs) >= 60 {
			break
		}
		m := infoHeader.FindStringSubmatch(line)
		var field, value string
		if m == nil {
			if prev == "" {
				continue
			}
			field, value = prev, line
		} else {
			field, value = strings.ToLower(m[1]), m[2]
		}
		prev = ""
		if value == "" {
			prev = field
			continue
		}
		switch {
		case strings.Contains(field, "субтит") || strings.HasPrefix(field, "sub") || field == "сабы":
			info.subLine(value)
		case field == "оригинальная аудиодорожка":
			for _, w := range words(value) {
				if lang := detailLang(w); lang != "" {
					addUnique(&info.Audio, AudioHint{Lang: lang, Kind: "Original"})
					break
				}
			}
		case oneOf(field, "перевод", "озвучка", "язык перевода"):
			if translation == "" && !absentRE.MatchString(value) {
				translation = value
			}
		case oneOf(field, "время", "продолжительность", "длительность", "runtime", "duration"):
			if info.Duration == 0 {
				info.Duration = seconds(value)
			}
		case oneOf(field, "video", "видео"):
			if info.Codec == "" {
				info.Codec = strings.ToUpper(formatREInPage.FindString(value))
			}
		default:
			hasSound = hasSound || soundSpec.MatchString(value)
			if slices.ContainsFunc(audioRoles(value), func(a AudioHint) bool { return a.Kind == "Dub" }) && !slices.ContainsFunc(words(value), func(w string) bool { return detailLang(w) != "" }) {
				unlabelledDub = true
			}
			info.audioLine(value, original)
		}
	}
	if len(info.Subs) > 0 {
		info.NoSubs = false
	}
	// Russian release templates use Перевод for a localized translation.
	// Attach its type only to an explicitly identified Russian track.
	if translation != "" && oneOf(site, "rutor", "noname-club", ruWebID) && dubbedRE.MatchString(translation) {
		hasRus := slices.ContainsFunc(info.Audio, func(a AudioHint) bool { return a.Lang == "RUS" })
		roles := audioRoles(translation)
		// A second independent cue, an unlabelled DUB soundtrack, can
		// corroborate the Russian localized-release template. Mark the inference.
		if !hasRus && original != "RUS" && (len(info.Audio) == 0 && hasSound || unlabelledDub && original != "" && site == "rutor") &&
			!slices.ContainsFunc(words(translation), func(w string) bool { l := detailLang(w); return l != "" && l != "RUS" }) {
			for _, r := range roles {
				if r.Kind == "Original" || len(info.Audio) > 0 && !(unlabelledDub && r.Kind == "Dub") {
					continue
				}
				r.Lang = "RUS"
				r.Inferred = true
				addUnique(&info.Audio, r)
			}
		}
		if hasRus && original != "RUS" {
			for _, r := range roles {
				if r.Kind != "Original" {
					r.Lang = "RUS"
					addUnique(&info.Audio, r)
				}
			}
		}
	}
	info.compact()
	if len(info.Audio)+len(info.Subs) > 0 || info.NoSubs {
		info.From = map[string]string{"rutor": "RuTor", "noname-club": "NoNaMe Club", ruWebID: "RuTracker.org", "thepiratebay": "The Pirate Bay", "nyaasi": "Nyaa", "therarbg": "TheRARBG", "yts": "YTS"}[site]
		if info.From == "" {
			info.From = "Description"
		}
	}
	return info
}

type listingCache struct {
	guard   func(context.Context) string
	mu      sync.Mutex
	items   map[listingRef]listingEntry
	gates   map[string]chan struct{}
	clients map[string]*http.Client
}
type listingEntry struct {
	text, hash string
	expires    time.Time
}

func newListings(c Config) *listingCache {
	store := &listingCache{

		items: make(map[listingRef]listingEntry), gates: make(map[string]chan struct{}),
		clients: map[string]*http.Client{direct: providerClient(nil)},
	}
	if c.PersonalRouting {
		store.guard = c.personalMode
	}
	if c.portable != nil {
		store.clients[proxy] = c.portable.client(true)
	} else if c.Proxy != "" {
		u, _ := url.Parse(c.Proxy)
		store.clients[proxy] = providerClient(u)
	}
	for _, client := range store.clients {
		client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
			if len(via) != 1 || via[0].URL.Host != "rutor.info" || r.URL.Host != "rutor.info" || r.URL.Scheme != "https" || r.URL.User != nil || r.URL.RawQuery != "" || !strings.HasPrefix(r.URL.Path, via[0].URL.Path) {
				return http.ErrUseLastResponse
			}
			return nil
		}
	}
	return store
}

var noDetails = errors.New("No track information returned")

// A direct topic lookup can use a separate route without rerouting
// the app. Only fixed public sites and validated identifiers are
// accepted. The worker never loads app configuration or account state.
type topicRequest struct{ Site, ID, Hash string }
type topicResult struct {
	Text, Hash string
	Retry      bool
}

func serveTopic(input io.Reader, output io.Writer) error {
	var q topicRequest
	if json.NewDecoder(io.LimitReader(input, 1024)).Decode(&q) != nil {
		return noDetails
	}
	ref := listingRef{site: q.Site, id: q.ID, via: direct, hash: q.Hash}
	if ref.address() == "" {
		return noDetails
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	page, err := newListings(Config{}).publicPage(ctx, ref)
	return json.NewEncoder(output).Encode(topicResult{page.text, page.hash, err == transportFailure || ctx.Err() == context.DeadlineExceeded})
}

func directTopic(ctx context.Context, ref listingRef) (listingEntry, error) {
	exe, err := os.Executable()
	if err != nil || ref.address() == "" || ref.via != direct {
		return listingEntry{}, noDetails
	}
	cmd := topicCommand(ctx,exe)
	body, _ := json.Marshal(topicRequest{ref.site, ref.id, ref.hash})
	cmd.Stdin = bytes.NewReader(body)
	data, err := cmd.Output()
	var result topicResult
	if err != nil || json.Unmarshal(data, &result) != nil {
		return listingEntry{}, noDetails
	}
	if result.Retry {
		return listingEntry{}, transportFailure
	}
	if result.Text == "" {
		return listingEntry{}, noDetails
	}
	return listingEntry{text: result.Text, hash: canonicalHash(result.Hash)}, nil
}

func (c *listingCache) publicPage(ctx context.Context, ref listingRef) (listingEntry, error) {
	client := c.clients[ref.via]
	if client == nil || ref.address() == "" {
		return listingEntry{}, noDetails
	}
	if c.guard != nil && ref.via == direct {
		if c.guard(ctx) != direct {
			return listingEntry{}, noDirect
		}
		return directTopic(ctx, ref)
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", ref.address(), nil)
	req.Header.Set("User-Agent", "TAKT/1.0")
	res, err := client.Do(req)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) || errors.Is(err, io.EOF) || errors.Is(err, context.DeadlineExceeded) {
			return listingEntry{}, transportFailure
		}
		return listingEntry{}, noDetails
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 502, 503, 504:
		return listingEntry{}, transportFailure
	case http.StatusOK:
		body, err := limited(res.Body, 1400000)
		if err == nil {
			text, hash := pageBody(body, ref)
			if text != "" {
				return listingEntry{text: text, hash: hash}, nil
			}
		}
	}
	return listingEntry{}, noDetails
}

// An Auto search can use a cached Jackett result even when the route
// no longer works for the topic. Retry only a connectivity failure.
func (c *listingCache) read(ctx context.Context, ref listingRef) (listingEntry, error) {
	if !ref.fallback {
		return c.publicPage(ctx, ref)
	}
	first, cancel := context.WithTimeout(ctx, 6*time.Second)
	page, err := c.publicPage(first, ref)
	timedOut := first.Err() == context.DeadlineExceeded
	cancel()
	if ctx.Err() != nil || (err != transportFailure && err != noDirect && !timedOut) {
		return page, err
	}
	if ref.via == direct {
		ref.via = proxy
	} else {
		ref.via = direct
	}
	return c.publicPage(ctx, ref)
}

func (c *listingCache) load(ctx context.Context, ref listingRef, b *ruBrowser) (listingEntry, error) {
	c.mu.Lock()
	gate := c.gates[ref.site]
	if gate == nil {
		gate = make(chan struct{}, 1)
		c.gates[ref.site] = gate
	}
	c.mu.Unlock()
	select {
	case gate <- struct{}{}:
	case <-ctx.Done():
		return listingEntry{}, ctx.Err()
	}
	c.mu.Lock()
	cached, ok := c.items[ref]
	c.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		<-gate
		if cached.text == "" {
			return cached, noDetails
		}
		return cached, nil
	}
	// At most one page per provider at a time, with a pause between requests.
	defer time.AfterFunc(700*time.Millisecond, func() { <-gate })
	var result listingEntry
	var err error
	if ref.site == ruWebID {
		var v ruResponse
		v, err = b.request(ctx, "details", "", ref.id)
		result.text = v.Text
	} else {
		result, err = c.read(ctx, ref)
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	result.expires = time.Now().Add(4 * time.Hour)
	if err != nil || result.text == "" {
		result.expires = time.Now().Add(45 * time.Second)
		err = noDetails
	}
	c.mu.Lock()
	if len(c.items) >= 512 {
		var key listingRef
		var oldest time.Time
		for k, item := range c.items {
			if oldest.IsZero() || item.expires.Before(oldest) {
				oldest = item.expires
				key = k
			}
		}
		delete(c.items, key)
	}
	if ref.site != ruWebID {
		c.items[ref] = result
	}
	c.mu.Unlock()
	return result, err
}

func (a *App) releaseInfo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if !readBody(w, r, &req) {
		return
	}
	j := a.search
	j.mu.Lock()
	h, ok := j.handles[req.ID]
	j.mu.Unlock()
	if !ok || time.Now().After(h.expires) || len(h.refs) == 0 || j.listings == nil {
		bad(w, noDetails)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 13*time.Second)
	defer cancel()
	var out listing
	for _, ref := range h.refs[:min(len(h.refs), 3)] {
		page, err := j.listings.load(ctx, ref, j.ru)
		if err != nil || (h.src.Hash != "" && page.hash != "" && h.src.Hash != page.hash) {
			continue
		}
		out.supplement(trackListing(page.text, h.title.OriginalLang, ref.site))
		// An NNM forum ticket can be missing its BTIH. Keep the separately
		// published public hash for sampling; require the downloaded metadata
		// to match it before playback.
		if page.hash != "" && h.src.public && ref.site == "noname-club" {
			j.mu.Lock()
			current, exists := j.handles[req.ID]
			if exists && (current.src.Hash == "" || current.src.Hash == page.hash) && current.src.Download == h.src.Download && current.src.Magnet == "" {
				current.src.Hash = page.hash
				current.src.listedHash = true
				j.handles[req.ID] = current
				out.Sampleable = true
			}
			j.mu.Unlock()
		}
		if out.hasAudio() && out.hasSubs() {
			break
		}
	}
	send(w, out)
}
