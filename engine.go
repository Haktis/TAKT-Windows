package main

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const torrentLimit = 8 << 20

var hashPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

func canonicalHash(s string) string {
	if len(s) == 32 {
		if raw, err := base32.StdEncoding.DecodeString(strings.ToUpper(s)); err == nil {
			s = hex.EncodeToString(raw)
		}
	}
	s = strings.ToLower(s)
	if hashPattern.MatchString(s) {
		return s
	}
	return ""
}
func magnetSource(raw string) (Source, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	invalid := errors.New("Paste a magnet with a valid BitTorrent info hash")
	if err != nil || u.Scheme != "magnet" || len(raw) > 65536 {
		return Source{}, invalid
	}
	q := u.Query()
	var hash string
	for _, xt := range q["xt"] {
		if strings.HasPrefix(strings.ToLower(xt), "urn:btih:") {
			hash = canonicalHash(xt[9:])
			break
		}
	}
	if hash == "" {
		return Source{}, invalid
	}
	name := clean(q.Get("dn"), 300)
	out := url.Values{"xt": {"urn:btih:" + hash}}
	if name != "" {
		out.Set("dn", name)
	}
	for _, tr := range q["tr"] {
		t, er := url.Parse(tr)
		if er == nil && t.Hostname() != "" && oneOf(t.Scheme, "https", "http", "udp") && len(out["tr"]) < 120 {
			out.Add("tr", tr)
		}
	}
	return Source{Hash: hash, Name: name, Magnet: "magnet:?" + out.Encode()}, nil
}

type torrentStatus struct {
	Hash      string `json:"hash"`
	Name      string `json:"name"`
	Data      string `json:"data"`
	Peers     int    `json:"active_peers"`
	Seeders   int    `json:"connected_seeders,omitempty"`
	Useful    int64  `json:"bytes_read_useful_data,omitempty"`
	Files     []File `json:"file_stats"`
	Preloaded int64  `json:"preloaded_bytes"`
	Target    int64  `json:"preload_size"`
}
type Engine struct{ base string }

func (e Engine) request(ctx context.Context, route string, payload any, dst any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", e.base+route, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return fetchJSON(localHTTP, req, dst)
}
func (e Engine) get(ctx context.Context, hash string) (torrentStatus, error) {
	var t torrentStatus
	err := e.request(ctx, "/torrents", map[string]string{"action": "get", "hash": hash}, &t)
	return t, err
}
func (e Engine) add(ctx context.Context, s Source, owner string) (torrentStatus, error) {
	var t torrentStatus
	if len(s.Torrent) > 0 {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		w.WriteField("data", owner)
		part, _ := w.CreateFormFile("file", "source.torrent")
		part.Write(s.Torrent)
		w.Close()
		req, _ := http.NewRequestWithContext(ctx, "POST", e.base+"/torrent/upload", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		err := fetchJSON(localHTTP, req, &t)
		return t, err
	}
	err := e.request(ctx, "/torrents", map[string]any{"action": "add", "link": s.Magnet, "data": owner, "save_to_db": false}, &t)
	return t, err
}
func (e Engine) drop(hash, owner string) torrentStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Never drop a pre-existing, persisted, or replaced torrent.
	if current, err := e.get(ctx, hash); err == nil && current.Data == owner {
		e.request(ctx, "/torrents", map[string]string{"action": "drop", "hash": hash}, nil)
		return current
	}
	return torrentStatus{}
}
func (e Engine) playURL(hash string, id int) string {
	return fmt.Sprintf("%s/play/%s/%d", e.base, hash, id)
}
func (e Engine) external(ctx context.Context, hash string, id int) []Track {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/subs/%s/%d", e.base, hash, id), nil)
	var list []struct {
		Index                     int
		Title, Name, Lang, Format string
	}
	if fetchJSON(localHTTP, req, &list) != nil {
		return nil
	}
	var tracks []Track
	for _, t := range list {
		if t.Index > 0 && oneOf(strings.ToLower(t.Format), "ass", "ssa", "srt", "vtt") {
			tracks = append(tracks, Track{Kind: "sub", Origin: "sidecar", ID: t.Index, Lang: t.Lang, Name: first(t.Title, t.Name), Codec: t.Format})
		}
	}
	return tracks
}
func (e Engine) subURL(hash string, id, index int) string {
	return fmt.Sprintf("%s/subs/%s/%d?track=%d&format=original", e.base, hash, id, index)
}

// Only an explicit CLI request may change an independently operated engine.
func (e Engine) configureCache(ctx context.Context, gib int) error {
	settings := map[string]any{}
	if err := e.request(ctx, "/settings", map[string]string{"action": "get"}, &settings); err != nil {
		return err
	}
	settings["CacheSize"] = int64(gib) << 30
	return e.request(ctx, "/settings", map[string]any{"action": "set", "sets": settings}, nil)
}
