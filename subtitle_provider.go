package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"
)

// No tracker, magnet, filename, or user credentials are sent to the
// public add-on. Lookups happen only on explicit request from the inspector.
func (c Config) subtitleProvider() string {
	if c.Subtitles != "" && c.Subtitles != "auto" {
		return c.Subtitles
	}
	if c.SubKey != "" {
		return "opensubtitles"
	}
	if c.provider() == "off" {
		return "off"
	}
	return "stremio"
}

var publicSubURL = regexp.MustCompile(`^https://subs[0-9]{0,2}\.strem\.io/en/download/subencoding-stremio-utf8/src-api/file/[0-9]{1,14}$`)

func (c Config) publicSubtitles(ctx context.Context, t Title, lang string) ([]SubtitleMatch, error) {
	id := t.ID
	if m := movieDBID.FindStringSubmatch(id); m != nil {
		var external struct {
			IMDB string `json:"imdb_id"`
		}
		if err := c.tmdb(ctx, m[1]+"/"+m[2]+"/external_ids", "en", nil, &external); err != nil {
			return nil, err
		}
		id = external.IMDB
	}
	if !imdbID.MatchString(id) || !oneOf(t.Kind, "movie", "series") {
		return nil, errors.New("Choose a catalogue title for the subtitle lookup")
	}
	if t.Kind == "series" {
		if t.Episode < 1 || t.Season < 0 {
			return nil, errors.New("Select a season and episode first")
		}
		id += fmt.Sprintf(":%d:%d", t.Season, t.Episode)
	}
	var resp struct {
		Subtitles []struct {
			URL, Lang, SubtitleFileName, MovieReleaseName string
			FPS                                           int `json:"fpsMilli"`
			Season, Episode                               int
		}
	}
	endpoint := "https://opensubtitles-v3.strem.io/subtitles/" + t.Kind + "/" + id + ".json"
	if err := getRemote(ctx, c.subtitlesHTTP(), endpoint, &resp); err != nil {
		return nil, err
	}
	rows := []SubtitleMatch{}
	seen := map[string]bool{}
	for _, v := range resp.Subtitles {
		if !publicSubURL.MatchString(v.URL) || seen[v.URL] || languageCode(v.Lang) != languageCode(lang) {
			continue
		}
		if t.Kind == "series" && v.Episode > 0 && (v.Season != t.Season || v.Episode != t.Episode) {
			continue
		}
		seen[v.URL] = true
		name := clean(first(v.SubtitleFileName, v.MovieReleaseName, t.Name), 180)
		rows = append(rows, SubtitleMatch{Name: name, Lang: v.Lang, FPS: float64(v.FPS) / 1000, link: v.URL})
	}
	return rows, nil
}

// The browser gets short-lived match IDs. It cannot supply a download
// URL or spend a provider's download allowance on an arbitrary file ID.
type subtitleOffer struct {
	match   SubtitleMatch
	expires time.Time
}

func (a *App) issueOffers(rows []SubtitleMatch) []SubtitleMatch {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.downloads == nil {
		a.downloads = map[string]subtitleOffer{}
	}
	now := time.Now()
	for id, v := range a.downloads {
		if now.After(v.expires) {
			delete(a.downloads, id)
		}
	}
	for i, row := range rows {
		key := token()
		a.downloads[key] = subtitleOffer{row, now.Add(20 * time.Minute)}
		rows[i].Ticket = key
	}
	return rows
}
func (a *App) lookupOffer(key string) (SubtitleMatch, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	v, ok := a.downloads[key]
	return v.match, ok && time.Now().Before(v.expires)
}
