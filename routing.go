package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
)

// Each Jackett instance owns its cookies, API key and download tickets.
// Only public indexers present in both profiles may switch automatically.
type Route struct {
	Search   string `json:"route"`
	Download string `json:"download"`
	Last     string `json:"last,omitempty"`
}
type RouteTest struct {
	Route  string `json:"route"`
	Millis int64  `json:"ms"`
	Issue  string `json:"issue,omitempty"`
	At     int64  `json:"at"`
}

type Network struct {
	RuWeb        string `json:"ruWeb,omitempty"`
	ProxyJackett string `json:"proxyJackett,omitempty"`
	Catalogue    string `json:"catalogue"`
	Subtitles    string `json:"subtitles"`
	Engine       string `json:"engine"`
	ProxyOnline  bool   `json:"proxyOnline"`
	DirectIssue  string `json:"directIssue,omitempty"`
	ProxyIssue   string `json:"proxyIssue,omitempty"`
}

const direct = "direct"
const proxy = "proxy"
const auto = "auto"
const same = "same"
const disabled = "off"

func (d *Store) policies() (map[string]Route, error) {
	out := map[string]Route{}
	if d == nil {
		return out, nil
	}
	rows, err := d.Query("SELECT id,search,download,last FROM routing")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v Route
		var id string
		if err := rows.Scan(&id, &v.Search, &v.Download, &v.Last); err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, rows.Err()
}
func (d *Store) setRoute(id string, v Route) error {
	_, err := d.Exec(`INSERT INTO routing(id,search,download,last) VALUES(?,?,?,'')
        ON CONFLICT(id) DO UPDATE SET search=excluded.search,download=excluded.download`, id, v.Search, v.Download)
	return err
}
func (j *Jackett) rememberRoute(i Indexer, route string) {
	if j.store != nil && i.Automatic && route != i.Last && i.Search == auto {
		j.store.Exec(`INSERT INTO routing(id,search,download,last) VALUES(?,'','',?)
            ON CONFLICT(id) DO UPDATE SET last=excluded.last`, i.ID, route)
	}
}
func (i Indexer) allows(route string) bool {
	return route == direct && i.Direct || route == proxy && i.Proxy || route == auto && i.Automatic
}
func (i Indexer) order() []string {
	if i.Search != auto {
		return []string{i.Search}
	}
	if !i.Automatic {
		return nil
	}
	if i.Last == direct {
		return []string{direct, proxy}
	}
	return []string{proxy, direct}
}
func (j *Jackett) proxyEnabled() bool {
	return j.proxied != nil && (j.portable == nil || j.portable.proxy() != nil)
}
func (j *Jackett) client(route string) *Jackett {
	if route == proxy {
		return j.proxied
	}
	return j
}

func newJackett(c Config, db *Store) *Jackett {
	j := &Jackett{sampler: newSampler(c), ru: newRuBrowser(c), listings: newListings(c), base: c.Jackett, key: c.JackettKey, store: db, priority: c.SearchFirst}
	if c.ProxyJackett != "" {
		j.proxied = &Jackett{base: c.ProxyJackett, key: c.ProxyJackettKey}
	}
	j.portable = c.portable
	if c.PersonalRouting || c.portable != nil {
		j.guard = c.personalMode
	}
	return j
}

// Keep the dashboard alphabetical. In the search queue put preferred
// sources and previous successes ahead of untested or slow sites. Every
// configured indexer still gets a turn, regardless of earlier failures.
func (j *Jackett) schedule(list []Indexer) {
	cutoff := now() - 10*time.Minute.Milliseconds()
	rank := func(i Indexer) int {
		if i.ID == ruWebID {
			return -1 - len(j.priority)
		}
		if pos := slices.Index(j.priority, i.ID); pos >= 0 {
			return pos - len(j.priority)
		}
		if i.Test != nil && i.Test.At > cutoff {
			if i.Test.Issue != "" {
				return 2
			}
			return 0
		}
		if i.Last != "" {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(list, func(a, b Indexer) int { return rank(a) - rank(b) })
}

func (j *Jackett) discover(ctx context.Context) ([]Indexer, Network, error) {
	var n Network
	n.Engine = "system"
	withProxy := j.proxyEnabled()
	if withProxy {
		n.ProxyJackett = j.proxied.base
	}
	type result struct {
		list  []Indexer
		err   error
		route string
	}
	parts := make(chan result, 2)
	read := func(c *Jackett, route string) {
		// The first search can arrive while a bundled Jackett process is
		// loading definitions. Never retry a search or a provider request.
		if j.portable != nil {
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			j.portable.waitForListener(ctx, c.base)
			cancel()
		}
		list, err := c.readIndexers(ctx)
		parts <- result{list, err, route}
	}
	go read(j, direct)
	count := 1
	if withProxy {
		count++
		go read(j.proxied, proxy)
	}
	if j.guard != nil {
		n.Engine = j.guard(ctx)
	}
	pairs := make(map[string]Indexer)
	var lastErr error
	for range count {
		v := <-parts
		if v.err != nil {
			lastErr = v.err
			if v.route == direct {
				n.DirectIssue = v.err.Error()
			} else {
				n.ProxyIssue = v.err.Error()
			}
			continue
		}
		for _, raw := range v.list {
			if raw.ID == ruWebID {
				continue
			}
			i, exists := pairs[raw.ID]
			if !exists {
				i = raw
			} else if i.Type != "public" || raw.Type != "public" {
				i.Type = "account"
			}
			if v.route == direct {
				i.Direct = true
			} else {
				i.Proxy = true
			}
			pairs[i.ID] = i
		}
	}
	n.RuWeb = j.ru.state()
	if n.RuWeb == "connected" {
		pairs[ruWebID] = Indexer{ID: ruWebID, Name: "RuTracker.org", Language: "ru-RU", Type: "private", Proxy: true}
	}
	if len(pairs) == 0 && lastErr != nil {
		return nil, n, lastErr
	}
	policies, err := j.store.policies()
	if err != nil {
		return nil, n, errors.New("Cannot read saved network routes")
	}
	if oneOf(n.Engine, "blocked", "unknown") {
		n.DirectIssue = "Direct route unavailable. Check the global proxy switch"
	}
	out := make([]Indexer, 0, len(pairs))
	for _, idx := range pairs {
		idx.Automatic = idx.Proxy && idx.Direct && idx.Type == "public"
		idx.Route = policies[idx.ID]
		if idx.Search == "" || idx.Search == auto && !idx.Automatic {
			switch {
			case idx.Automatic:
				idx.Search = auto
			case idx.Direct:
				idx.Search = direct
			default:
				idx.Search = proxy
			}
		}
		if idx.Download == "" && idx.Automatic && idx.Search == auto {
			idx.Download = auto
		}
		if idx.Download == "" || idx.Download == auto && !idx.Automatic {
			idx.Download = same
		}
		idx.blocked = oneOf(n.Engine, "blocked", "unknown")
		j.mu.Lock()
		idx.Test = j.health[idx.ID]
		j.mu.Unlock()
		out = append(out, idx)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, n, nil
}
func (j *Jackett) indexers(ctx context.Context) ([]Indexer, error) {
	idx, _, err := j.discover(ctx)
	return idx, err
}

var transportFailure = errors.New("Connection failed")
var routeUnavailable = errors.New("Route unavailable")
var noDirect = errors.New("Direct playback unavailable. Check the global proxy in Settings → Network")
var challengeRequired = errors.New("Verification required")
var slowRoute = errors.New("Timed out")

// Only report known categories. Raw Jackett exceptions can contain private
// tracker paths or API tokens. A challenge is not a network timeout.
func classify(raw string) error {
	// The common HTTP middleware includes FlareSolverrSharp frames even
	// on a TCP reset. Classify the exception text above the call stack.
	message, _, _ := strings.Cut(raw, "\n   at ")
	lower := strings.ToLower(message)
	has := func(keys ...string) bool {
		for _, s := range keys {
			if strings.Contains(lower, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("flaresolverr was unable", "error solving the challenge", "flaresolverrexception", "flaresolverr timeout", "captcha", "cloudflare challenge", "verification required"):
		return challengeRequired
	case has("unauthorized", "login", "password", "authentication", "forbidden", "401", "403"):
		return errors.New("Check access or login")
	case has("rate limit", "too many requests", "429"):
		return errors.New("Rate limited")
	case has("timeout", "timed out", "task was canceled", "task was cancelled"):
		return slowRoute
	case has("connection reset", "connection refused", "no such host", "network is unreachable", "temporary failure", "name or service not known", "connection attempt failed", "proxy tunnel", "connection aborted", "unexpected eof"):
		return transportFailure
	}
	return errors.New("Indexer unavailable")
}
func (j *Jackett) runQuery(ctx context.Context, i Indexer, route, q, alt string, budget time.Duration) ([]jackettResult, string, error) {
	if i.ID == ruWebID && i.allows(route) && route == proxy {
		c, cancel := context.WithTimeout(ctx, budget)
		defer cancel()
		rows, err := j.ru.query(c, q)
		if err == nil && len(rows) == 0 && alt != "" {
			q = alt
			rows, err = j.ru.query(c, q)
		}
		if c.Err() == context.DeadlineExceeded {
			err = slowRoute
		}
		return rows, q, err
	}
	if !i.allows(route) || route == direct && i.blocked || j.client(route) == nil {
		return nil, q, routeUnavailable
	}
	c, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	rows, err := j.client(route).query(c, i, q)
	if err == nil && len(rows) == 0 && alt != "" {
		q = alt
		rows, err = j.client(route).query(c, i, q)
	}
	if c.Err() == context.DeadlineExceeded {
		err = slowRoute
	}
	return rows, q, err
}
func (j *Jackett) routedQuery(ctx context.Context, i Indexer, q, alt string) ([]jackettResult, string, *RouteTest, error) {
	var err error
	var test *RouteTest
	for _, route := range i.order() {
		if ctx.Err() != nil {
			return nil, "", nil, ctx.Err()
		}
		start := time.Now()
		budget := 13 * time.Second
		if i.Search == auto {
			budget = 8 * time.Second
		}
		if i.ID == ruWebID {
			budget = 27 * time.Second
		}
		if i.ID == "rutracker" {
			budget = 65 * time.Second
		}
		var rows []jackettResult
		var term string
		rows, term, err = j.runQuery(ctx, i, route, q, alt, budget)
		if ctx.Err() != nil {
			return nil, "", nil, ctx.Err()
		}
		test = j.recordTest(i.ID, route, start, err)
		if err == nil {
			j.rememberRoute(i, route)
			return rows, term, test, nil
		}
		if err != slowRoute && err != transportFailure && err != routeUnavailable {
			break
		}
	}
	if err == nil {
		err = routeUnavailable
	}
	return nil, "", test, err
}

func (j *Jackett) recordTest(id, route string, start time.Time, err error) *RouteTest {
	t := &RouteTest{Route: route, Millis: time.Since(start).Milliseconds(), At: now()}
	if err != nil {
		t.Issue = err.Error()
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.health == nil {
		j.health = map[string]*RouteTest{}
	}
	j.health[id] = t
	return t
}

func (a *App) routeAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Route, Download string }
	if !readBody(w, r, &req) {
		return
	}
	list, err := a.search.indexers(r.Context())
	if err != nil {
		bad(w, err)
		return
	}
	pos := slices.IndexFunc(list, func(i Indexer) bool { return i.ID == req.ID })
	if pos < 0 {
		bad(w, errors.New("Indexer no longer configured"))
		return
	}
	i := list[pos]
	save := r.URL.Path == "/api/route"
	if !(save && req.Route == disabled) && !i.allows(req.Route) {
		bad(w, routeUnavailable)
		return
	}
	if save {
		keepFetch := req.Route == disabled && req.Download == i.Download
		if !keepFetch && req.Download != same && (!i.Automatic || !i.allows(req.Download)) {
			bad(w, errors.New("Separate fetch routes require a public indexer in both profiles"))
			return
		}
		i.Search = req.Route
		i.Download = req.Download
		reply(w, i, a.db.setRoute(i.ID, i.Route))
		return
	}
	if i.Search == disabled {
		bad(w, errors.New("Enable this indexer in Network before testing"))
		return
	}
	// A read-only latest releases request exercises the actual search
	// endpoint. Jackett can serve cached results, so label this as a query.
	i.Search = req.Route
	_, _, v, err := a.search.routedQuery(r.Context(), i, "", "")
	if v != nil {
		send(w, v)
	} else if err != nil {
		bad(w, err)
	} else {
		bad(w, routeUnavailable)
	}
}

func (c Config) networkStatus(ctx context.Context, n *Network) {
	n.Catalogue = "system"
	var u *url.URL
	if c.portable != nil {
		u = c.portable.proxy()
		n.Catalogue = direct
	} else if c.Proxy != "" {
		u, _ = url.Parse(c.Proxy)
	}
	if u != nil {
		n.Catalogue = proxy
		conn, err := (&net.Dialer{Timeout: 700 * time.Millisecond}).DialContext(ctx, "tcp", u.Host)
		if err == nil {
			conn.Close()
			n.ProxyOnline = true
		}
	}
	n.Subtitles = n.Catalogue
	if c.SubtitleRoute == "system" {
		n.Subtitles = "system"
	}
}

// Jackett download links are scoped to one process. A different route
// requires finding a fresh ticket for the identical known info hash.
type retrieval struct {
	indexer Indexer
	term    string
	route   string
}

func (j *Jackett) retrieve(ctx context.Context, s Source) (Source, error) {
	spec := s.retrieval
	s.retrieval = nil
	if s.Magnet != "" || len(s.Torrent) > 0 {
		return s, nil
	}
	if spec == nil {
		return j.fetchSource(ctx, s)
	}
	idx := spec.indexer
	if idx.ID == ruWebID && spec.route == proxy {
		return j.ru.fetch(ctx, s)
	}
	primary := j.client(spec.route)
	if primary == nil {
		return s, routeUnavailable
	}
	policy := idx.Download
	if policy == same || policy == spec.route || policy == "" {
		return primary.fetchSource(ctx, s)
	}
	// A user-pinned route must not silently switch to the one remaining
	// profile if a local service goes offline after saving the preference.
	if !idx.Automatic || !idx.allows(policy) {
		return s, routeUnavailable
	}
	if policy == auto {
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		got, err := primary.fetchSource(c, s)
		cancel()
		if err == nil || s.Hash == "" || ctx.Err() != nil || err != transportFailure {
			return got, err
		}
		policy = direct
		if spec.route == direct {
			policy = proxy
		}
	}
	if s.Hash == "" {
		return s, errors.New("No hash to verify a different fetch route. Choose Same in Network")
	}
	rows, _, err := j.runQuery(ctx, idx, policy, spec.term, "", 9*time.Second)
	if err != nil {
		return s, err
	}
	client := j.client(policy)
	for _, row := range rows {
		other, ok := client.source(row)
		if ok && other.Hash == s.Hash {
			other.Name = s.Name
			other.public = true
			return client.fetchSource(ctx, other)
		}
	}
	return s, errors.New("The other route did not return this exact torrent")
}
