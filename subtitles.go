package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/text/encoding/charmap"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const subtitleLimit = 3 << 20

var (
	attachmentID = regexp.MustCompile(`^[0-9a-f]{32}\.(ass|ssa|srt|vtt)$`)
	timecodeRE   = regexp.MustCompile(`(?m)^([0-9:. ,]+?)[ \t]+-->[ \t]+([0-9:.,]+)[^\r\n]*\n[ \t]*\S`)
	assDialogue  = regexp.MustCompile(`(?mi)^Dialogue:[ \t]*[^,\n]*,[ \t]*([0-9:.]+),[ \t]*([0-9:.]+),(?:[^,\n]*,){6}[ \t]*\S`)
	langToken    = regexp.MustCompile(`(?i)(?:^|[. _(\[\-])(rus|ru|eng|en|jpn|ja|jap|ukr|deu|fra|zho|spa|kor)(?:[. _)\]\-]|$)`)
)

func subtitleTime(value string) float64 {
	values := strings.Split(strings.TrimSpace(value), ":")
	if len(values) < 2 || len(values) > 3 {
		return -1
	}
	seconds := 0.0
	for i, part := range values {
		n, err := strconv.ParseFloat(strings.ReplaceAll(part, ",", "."), 64)
		if err != nil || n < 0 || i > 0 && n >= 60 {
			return -1
		}
		seconds = seconds*60 + n
	}
	return seconds
}
func hasCue(pattern *regexp.Regexp, b []byte) bool {
	for _, m := range pattern.FindAllSubmatch(b, -1) {
		if at := subtitleTime(string(m[1])); at >= 0 && subtitleTime(string(m[2])) > at {
			return true
		}
	}
	return false
}
func (c Config) attachment(id string) string {
	if !attachmentID.MatchString(id) {
		return ""
	}
	return filepath.Join(c.Data, "subtitles", id)
}
func (c Config) importSub(r io.Reader, name, lang string) (Track, error) {
	b, err := limited(r, subtitleLimit)
	if err != nil {
		return Track{}, errors.New("Subtitle exceeds 3 MiB")
	}
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(b) {
		b, _ = charmap.Windows1251.NewDecoder().Bytes(b)
	}
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	b = bytes.ReplaceAll(b, []byte("\r"), []byte("\n"))
	if lang == "" {
		if token := langToken.FindStringSubmatch(filepath.Base(name)); token != nil {
			lang = languageCode(token[1])
		}
	}
	fmtName := ""
	switch {
	case hasCue(assDialogue, b):
		fmtName = "ass"
		if strings.HasSuffix(strings.ToLower(name), ".ssa") {
			fmtName = "ssa"
		}
	case hasCue(timecodeRE, b):
		fmtName = "srt"
		if bytes.HasPrefix(b, []byte("WEBVTT")) {
			fmtName = "vtt"
		}
	}
	if fmtName == "" || bytes.IndexByte(b, 0) >= 0 {
		return Track{}, errors.New("No readable cues found. Use an ASS, SSA, SRT or WebVTT subtitle")
	}
	// Tag the normalized text, so re-importing the same subtitle never
	// creates a second selectable track. Publish complete files atomically.
	sum := sha256.Sum256(b)
	id := hex.EncodeToString(sum[:16]) + "." + fmtName
	dest := c.attachment(id)
	if _, err := os.Stat(dest); err != nil {
		tmp, err := os.CreateTemp(filepath.Dir(dest), ".sub-*")
		if err != nil {
			return Track{}, errors.New("Cannot save the subtitle")
		}
		defer os.Remove(tmp.Name())
		_, writeErr := tmp.Write(b)
		if err = tmp.Close(); err != nil || writeErr != nil || os.Rename(tmp.Name(), dest) != nil {
			return Track{}, errors.New("Cannot save the subtitle")
		}
	}
	return Track{Cue: "Timed text", Origin: "import", Kind: "sub", Codec: fmtName, Name: clean(filepath.Base(name), 180), Lang: clean(lang, 12), Attachment: id}, nil
}

type SubtitleMatch struct {
	Ticket  string `json:"ticket,omitempty"`
	link    string
	ID      int     `json:"id"`
	Name    string  `json:"name"`
	Lang    string  `json:"lang"`
	FPS     float64 `json:"fps"`
	Hearing bool    `json:"hearing"`
}

func (c Config) subsAPI(ctx context.Context, route string, payload any, dst any) error {
	if c.SubKey == "" {
		return errors.New("Online subtitles need an OpenSubtitles API key. You can import a subtitle file instead")
	}
	method := "GET"
	var body io.Reader
	if payload != nil {
		method = "POST"
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.opensubtitles.com/api/v1/"+route, body)
	if err != nil {
		return errors.New("Invalid subtitle request")
	}
	req.Header.Set("Api-Key", c.SubKey)
	req.Header.Set("User-Agent", "TAKT v1.0")
	req.Header.Set("Content-Type", "application/json")
	if c.SubToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.SubToken)
	}
	return fetchJSON(c.subtitlesHTTP(), req, dst)
}
func (c Config) findSub(ctx context.Context, t Title, lang string) ([]SubtitleMatch, error) {
	switch c.subtitleProvider() {
	case "off":
		return nil, errors.New("Online subtitles are turned off. Import a local file instead")
	case "stremio":
		return c.publicSubtitles(ctx, t, lang)
	}
	q := url.Values{"languages": {lang}, "order_by": {"download_count"}, "order_direction": {"desc"}}
	if imdbID.MatchString(t.ID) {
		key := "imdb_id"
		if t.Kind == "series" {
			key = "parent_imdb_id"
		}
		q.Set(key, t.ID[2:])
	} else if parts := movieDBID.FindStringSubmatch(t.ID); parts != nil {
		key := "tmdb_id"
		if t.Kind == "series" {
			key = "parent_tmdb_id"
		}
		q.Set(key, parts[2])
	} else {
		q.Set("query", clean(t.Name, 140))
	}
	if t.Episode > 0 {
		q.Set("season_number", fmt.Sprint(t.Season))
		q.Set("episode_number", fmt.Sprint(t.Episode))
	}
	var resp struct {
		Data []struct {
			Attributes struct {
				Language, Release string
				Hearing           bool    `json:"hearing_impaired"`
				FPS               float64 `json:"fps"`
				Files             []struct {
					ID   int    `json:"file_id"`
					Name string `json:"file_name"`
				}
			}
		}
	}
	if err := c.subsAPI(ctx, "subtitles?"+q.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	out := []SubtitleMatch{}
	for _, row := range resp.Data {
		a := row.Attributes
		for _, f := range a.Files {
			out = append(out, SubtitleMatch{ID: f.ID, Name: first(f.Name, a.Release), Lang: a.Language, FPS: a.FPS, Hearing: a.Hearing})
		}
	}
	return out, nil
}
func (c Config) onlineSub(ctx context.Context, m SubtitleMatch) (Track, error) {
	if c.subtitleProvider() == "stremio" && publicSubURL.MatchString(m.link) {
		return c.fetchSubtitle(ctx, m.link, m.Name, m.Lang)
	}
	if c.subtitleProvider() != "opensubtitles" {
		return Track{}, errors.New("Search for subtitles again")
	}
	var file struct {
		Link string
		Name string `json:"file_name"`
	}
	if err := c.subsAPI(ctx, "download", map[string]int{"file_id": m.ID}, &file); err != nil {
		return Track{}, err
	}
	u, err := url.Parse(file.Link)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || !(strings.HasSuffix(u.Hostname(), ".opensubtitles.com") || strings.HasSuffix(u.Hostname(), ".opensubtitles.org")) {
		return Track{}, errors.New("Unexpected subtitle download host")
	}
	return c.fetchSubtitle(ctx, u.String(), first(file.Name, m.Name), m.Lang)
}
func (c Config) fetchSubtitle(ctx context.Context, link, name, lang string) (Track, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", link, nil)
	req.Header.Set("User-Agent", "TAKT/1.0")
	resp, err := c.subtitlesHTTP().Do(req)
	if err != nil {
		return Track{}, errors.New("Subtitle download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Track{}, errors.New("Subtitle link expired. Search again")
	}
	return c.importSub(resp.Body, name, lang)
}

// The native file picker runs outside mpv. Only a validated, private copy
// of the chosen text reaches the player, with the same checks as a browser upload.
type subtitleChoice struct {
	track Track
	err   error
}

func (c Config) openSubtitle(name string) subtitleChoice {
	st, err := os.Stat(name)
	if err != nil || !filepath.IsAbs(name) || !st.Mode().IsRegular() || st.Size() > subtitleLimit {
		return subtitleChoice{err: errors.New("Choose a subtitle up to 3 MiB")}
	}
	f, err := os.Open(name)
	if err != nil {
		return subtitleChoice{err: errors.New("Cannot open subtitle")}
	}
	defer f.Close()
	track, err := c.importSub(f, filepath.Base(name), "")
	return subtitleChoice{track, err}
}
