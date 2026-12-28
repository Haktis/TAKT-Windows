package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const cinemaURL = "https://v3-cinemeta.strem.io"

var (
	imdbID     = regexp.MustCompile(`^tt\d{5,12}$`)
	movieDBID  = regexp.MustCompile(`^tmdb-(movie|tv)-(\d{1,12})$`)
	posterName = regexp.MustCompile(`^/[A-Za-z0-9_-]+\.(jpg|png)$`)
	cyrillic   = regexp.MustCompile(`\p{Cyrillic}`)
	yearOnly   = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
)

type Detail struct {
	TMDB     string    `json:"tmdb,omitempty"`
	Title    Title     `json:"title"`
	Seasons  []int     `json:"seasons,omitempty"`
	Episodes []Episode `json:"episodes,omitempty"`
}
type cinemaMeta struct {
	TMDB                                                                json.RawMessage `json:"moviedb_id"`
	ID, Type, Name, ReleaseInfo, Runtime, Country, Description, Tagline string
	Genres                                                              []string
	Videos                                                              []struct {
		Season  int
		Number  int
		Episode int
		Name    string
	}
}

func (m cinemaMeta) title() Title {
	return Title{ID: m.ID, Kind: m.Type, Name: m.Name, Year: yearOnly.FindString(m.ReleaseInfo), Poster: m.ID, Backdrop: m.ID, Tagline: m.Tagline, Overview: m.Description, Runtime: m.Runtime, Genres: m.Genres}
}
func getRemote(ctx context.Context, client *http.Client, u string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return errors.New("Invalid catalogue request")
	}
	return fetchJSON(client, req, dst)
}
func (c Config) cinemaList(ctx context.Context, kind, query string, page int) ([]Title, error) {
	route := "/catalog/" + kind + "/top"
	if query != "" {
		route += "/search=" + url.PathEscape(query)
	} else {
		extra := []string{}
		if kind == "anime" {
			route = "/catalog/series/top"
			extra = append(extra, "genre=Animation")
		}
		if page > 1 {
			extra = append(extra, fmt.Sprintf("skip=%d", (page-1)*50))
		}
		if len(extra) > 0 {
			route += "/" + strings.Join(extra, "&")
		}
	}
	var raw struct{ Metas []cinemaMeta }
	if err := getRemote(ctx, c.catalogueHTTP(), cinemaURL+route+".json", &raw); err != nil {
		return nil, err
	}
	out := []Title{}
	for _, m := range raw.Metas {
		if !imdbID.MatchString(m.ID) || !oneOf(m.Type, "movie", "series") {
			continue
		}
		if kind == "anime" && !strings.Contains(m.Country, "Japan") {
			continue
		}
		out = append(out, m.title())
	}
	return out, nil
}

type tmdbMeta struct {
	ID                    int
	Name, Title, Overview string
	OriginalName          string `json:"original_name"`
	OriginalLang          string `json:"original_language"`
	OriginalTitle         string `json:"original_title"`
	Type                  string `json:"media_type"`
	FirstAired            string `json:"first_air_date"`
	Released              string `json:"release_date"`
	Poster                string `json:"poster_path"`
	Backdrop              string `json:"backdrop_path"`
	Tagline               string
	Runtime               int
	Genres                []struct{ Name string }
	Seasons               []struct {
		Number int `json:"season_number"`
	}
}

func (m tmdbMeta) title(kind string) Title {
	t := Title{ID: fmt.Sprintf("tmdb-%s-%d", kind, m.ID), Name: first(m.Name, m.Title), Original: first(m.OriginalTitle, m.OriginalName), OriginalLang: m.OriginalLang, Kind: kind, Year: yearOnly.FindString(first(m.Released, m.FirstAired)), Overview: m.Overview, Poster: m.Poster, Backdrop: m.Backdrop, Tagline: m.Tagline}
	if t.Kind == "tv" {
		t.Kind = "series"
	}
	if m.Runtime > 0 {
		t.Runtime = fmt.Sprintf("%d min", m.Runtime)
	}
	for _, v := range m.Genres {
		t.Genres = append(t.Genres, v.Name)
	}
	return t
}
func (c Config) tmdb(ctx context.Context, route, lang string, v url.Values, dst any) error {
	if c.TMDBKey == "" {
		return errors.New("TMDB key missing. Direct releases and magnets are still available")
	}
	if v == nil {
		v = url.Values{}
	}
	if lang == "ru" {
		v.Set("language", "ru-RU")
	} else {
		v.Set("language", "en-US")
	}
	if !strings.Contains(c.TMDBKey, ".") {
		v.Set("api_key", c.TMDBKey)
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.themoviedb.org/3/"+route+"?"+v.Encode(), nil)
	if !v.Has("api_key") {
		req.Header.Set("Authorization", "Bearer "+c.TMDBKey)
	}
	return fetchJSON(c.catalogueHTTP(), req, dst)
}

func catalogKey(s string) string {
	s = strings.ToLower(norm.NFKC.String(s))
	s = strings.ReplaceAll(s, "ё", "е")
	return strings.TrimSpace(titleGap.ReplaceAllString(s, " "))
}

// Keep provider relevance as the tie-breaker, including for aliases the
// provider matched but didn't return. SearchName is a copy of the user's
// query for tracker searches and is never evidence of a title match.
func rankCatalog(rows []Title, query string) {
	q := catalogKey(query)
	if q == "" || len(rows) < 2 {
		return
	}
	words := strings.Fields(q)
	compact := strings.ReplaceAll(q, " ", "")
	const (
		partial = iota
		allWords
		completion
		phrase
		prefix
		withoutArticle
		withYear
		exact
	)
	type match struct{ level, hits, extra int }
	compare := func(a, b match) int {
		return cmp.Or(cmp.Compare(b.level, a.level), cmp.Compare(b.hits, a.hits), cmp.Compare(a.extra, b.extra))
	}
	score := func(name, year string) match {
		key := catalogKey(name)
		if key == "" {
			return match{}
		}
		padded := " " + key + " "
		switch {
		case key == q || strings.ReplaceAll(key, " ", "") == compact:
			return match{level: exact}
		case year != "" && key+" "+year == q:
			return match{level: withYear}
		case key == "the "+q:
			return match{level: withoutArticle}
		case strings.HasPrefix(key, q+" "):
			return match{level: prefix}
		case strings.Contains(padded, " "+q+" "):
			return match{level: phrase}
		case strings.HasPrefix(key, q):
			// While typing, prefer the closest completion of the final word.
			tail, _, _ := strings.Cut(key[len(q):], " ")
			return match{level: completion, extra: utf8.RuneCountInString(tail)}
		}
		hits := 0
		for _, word := range words {
			if strings.Contains(padded, " "+word+" ") {
				hits++
			}
		}
		if hits == len(words) {
			return match{level: allWords}
		}
		return match{level: partial, hits: hits}
	}
	type result struct {
		title Title
		match match
	}
	ranked := make([]result, len(rows))
	for i, t := range rows {
		best := score(t.Name, t.Year)
		if t.Original != "" {
			if original := score(t.Original, t.Year); compare(original, best) < 0 {
				best = original
			}
		}
		ranked[i] = result{t, best}
	}
	slices.SortStableFunc(ranked, func(a, b result) int { return compare(a.match, b.match) })
	for i, r := range ranked {
		rows[i] = r.title
	}
}

func (c Config) catalog(ctx context.Context, kind, q, lang string, page int) ([]Title, error) {
	if c.provider() == "off" {
		return nil, errors.New("Catalogue is disabled. Choose Releases to search trackers directly")
	}
	if !oneOf(kind, "movie", "series", "anime") {
		return nil, errors.New("Unknown category")
	}
	if id := exactIMDb(q); id != "" {
		return c.byIMDb(ctx, id, lang)
	}
	page = min(500, max(1, page))
	if c.provider() == "cinemeta" {
		if q == "" {
			return c.cinemaList(ctx, kind, "", page)
		}
		type part struct {
			list []Title
			err  error
			kind string
		}
		results := make(chan part, 2)
		for _, k := range []string{"movie", "series"} {
			go func() {
				l, err := c.cinemaList(ctx, k, q, page)
				results <- part{l, err, k}
			}()
		}
		a, b := <-results, <-results
		if a.err != nil && b.err != nil {
			return nil, a.err
		}
		if a.kind != "movie" {
			a, b = b, a
		}
		both := []Title{}
		for i := range max(len(a.list), len(b.list)) {
			if i < len(a.list) {
				both = append(both, a.list[i])
			}
			if i < len(b.list) {
				both = append(both, b.list[i])
			}
		}
		rankCatalog(both, q)
		// Cinemeta often matches Russian text but only returns an English
		// display name. Preserve the user's spelling for Russian indexers.
		if cyrillic.MatchString(q) {
			for i := range both {
				if !cyrillic.MatchString(both[i].Name) {
					both[i].SearchName = q
				}
			}
		}
		return both, nil
	}
	v := url.Values{"page": {strconv.Itoa(page)}, "include_adult": {"false"}}
	var raw struct{ Results []tmdbMeta }
	anime := kind == "anime"
	if kind == "series" || anime {
		kind = "tv"
	}
	route := kind + "/popular"
	if anime {
		route = "discover/tv"
		v.Set("with_genres", "16")
		v.Set("with_original_language", "ja")
	}
	if q != "" {
		route = "search/multi"
		v.Set("query", q)
	}
	if err := c.tmdb(ctx, route, lang, v, &raw); err != nil {
		return nil, err
	}
	out := []Title{}
	for _, m := range raw.Results {
		typ := first(m.Type, kind)
		if typ == "movie" || typ == "tv" {
			out = append(out, m.title(typ))
		}
	}
	if q != "" {
		rankCatalog(out, q)
	}
	return out, nil
}
func (c Config) detail(ctx context.Context, id, kind, lang string, season int) (Detail, error) {
	var d Detail
	if c.provider() == "off" {
		return d, errors.New("Catalogue disabled")
	}
	if imdbID.MatchString(id) && oneOf(kind, "movie", "series") {
		var raw struct{ Meta cinemaMeta }
		if err := getRemote(ctx, c.catalogueHTTP(), cinemaURL+"/meta/"+kind+"/"+id+".json", &raw); err != nil {
			return d, err
		}
		d.Title = raw.Meta.title()
		// A malformed optional external ID must not discard the entire listing.
		if n, err := strconv.ParseUint(strings.Trim(string(raw.Meta.TMDB), `"`), 10, 40); err == nil && n != 0 {
			d.TMDB = strconv.FormatUint(n, 10)
		}
		seen := map[int]bool{}
		for _, v := range raw.Meta.Videos {
			n := max(v.Episode, v.Number)
			if n <= 0 {
				continue
			}
			if !seen[v.Season] {
				seen[v.Season] = true
				d.Seasons = append(d.Seasons, v.Season)
			}
			d.Episodes = append(d.Episodes, Episode{v.Season, n, v.Name})
		}
		return d, nil
	}
	m := movieDBID.FindStringSubmatch(id)
	if m == nil {
		return d, errors.New("No catalogue record for this item")
	}
	route := m[1] + "/" + m[2]
	var movie tmdbMeta
	if err := c.tmdb(ctx, route, lang, nil, &movie); err != nil {
		return d, err
	}
	d.Title = movie.title(m[1])
	if lang == "ru" && movie.Tagline == "" {
		d.TMDB = m[2]
	}
	for _, s := range movie.Seasons {
		d.Seasons = append(d.Seasons, s.Number)
	}
	if m[1] == "tv" && season >= 0 && season < 1000 {
		var raw struct {
			Episodes []struct {
				Number int `json:"episode_number"`
				Name   string
			}
		}
		if err := c.tmdb(ctx, route+"/season/"+strconv.Itoa(season), lang, nil, &raw); err != nil {
			return d, err
		}
		for _, v := range raw.Episodes {
			d.Episodes = append(d.Episodes, Episode{season, v.Number, v.Name})
		}
	}
	return d, nil
}
func posterURL(id string) string {
	if path, ok := strings.CutPrefix(id, "backdrop:"); ok {
		if imdbID.MatchString(path) {
			return "https://images.metahub.space/background/medium/" + path + "/img"
		}
		if posterName.MatchString(path) {
			return "https://image.tmdb.org/t/p/w780" + path
		}
		return ""
	}
	if imdbID.MatchString(id) {
		return "https://images.metahub.space/poster/medium/" + id + "/img"
	}
	if posterName.MatchString(id) {
		return "https://image.tmdb.org/t/p/w500" + id
	}
	return ""
}

// Resolve pasted identifiers through the selected metadata provider.
// Never follow a user-supplied link.
var imdbLink = regexp.MustCompile(`(?i)^https?://(?:(?:www|m)\.)?imdb\.com/title/(tt[0-9]{5,12})(?:[/?#].*)?$`)

func exactIMDb(q string) string {
	if m := imdbLink.FindStringSubmatch(q); m != nil {
		return strings.ToLower(m[1])
	}
	if id := strings.ToLower(q); imdbID.MatchString(id) {
		return id
	}
	return ""
}
func (c Config) byIMDb(ctx context.Context, id, lang string) ([]Title, error) {
	if c.provider() == "tmdb" {
		var found struct {
			Movies []tmdbMeta `json:"movie_results"`
			Series []tmdbMeta `json:"tv_results"`
		}
		err := c.tmdb(ctx, "find/"+id, lang, url.Values{"external_source": {"imdb_id"}}, &found)
		if err != nil {
			return nil, err
		}
		rows := []Title{}
		for _, v := range found.Movies {
			rows = append(rows, v.title("movie"))
		}
		for _, v := range found.Series {
			rows = append(rows, v.title("tv"))
		}
		return rows, nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan Title, 2)
	for _, kind := range []string{"movie", "series"} {
		go func() {
			var raw struct{ Meta cinemaMeta }
			if err := getRemote(ctx, c.catalogueHTTP(), cinemaURL+"/meta/"+kind+"/"+id+".json", &raw); err != nil {
				ch <- Title{}
				return
			}
			ch <- raw.Meta.title()
		}()
	}
	for range 2 {
		if t := <-ch; t.ID == id && t.Name != "" && oneOf(t.Kind, "movie", "series") {
			return []Title{t}, nil
		}
	}
	return nil, errors.New("No film or series found for this IMDb ID")
}
