package main

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Some Cinemeta records supply the TMDB number but omit the tagline.
// Resolve only a catalogue ID, on the configured catalogue route. This
// optional request runs separately from detail and episode selection.
func (c Config) tagline(ctx context.Context, id, kind, lang string) string {
	n, err := strconv.ParseUint(id, 10, 40)
	if err != nil || n == 0 || !oneOf(kind, "movie", "series") || c.provider() == "off" {
		return ""
	}
	if kind == "series" {
		kind = "tv"
	}
	route := kind + "/" + strconv.FormatUint(n, 10)
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if c.TMDBKey != "" {
		var m tmdbMeta
		if c.tmdb(ctx, route, lang, nil, &m) == nil && m.Tagline != "" {
			return clean(m.Tagline, 240)
		}
		if lang == "ru" && c.tmdb(ctx, route, "en", nil, &m) == nil {
			return clean(m.Tagline, 240)
		}
		return ""
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://www.themoviedb.org/"+route, nil)
	req.Header.Set("Accept", "text/html")
	if lang == "ru" {
		req.Header.Set("Accept-Language", "ru,en;q=0.8")
	}
	resp, err := c.catalogueHTTP().Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	return readTagline(resp.Body)
}

func readTagline(body io.Reader) string {
	z := html.NewTokenizer(io.LimitReader(body, 1<<20))
	var title strings.Builder
	inside := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken:
			name, more := z.TagName()
			if string(name) != "h3" {
				continue
			}
			for more {
				k, v, next := z.TagAttr()
				if string(k) == "class" && strings.Contains(" "+string(v)+" ", " tagline ") {
					inside = true
				}
				more = next
			}
		case html.TextToken:
			if inside {
				title.Write(z.Text())
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if inside && string(name) == "h3" {
				return clean(strings.Join(strings.Fields(title.String()), " "), 240)
			}
		}
	}
}
