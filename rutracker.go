package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"
)

// This optional account indexer is separate from both Jackett profiles.
// Its first-party browser owns the login, cookies and verification UI.
// Only a typed operation and a term or numeric topic ID cross the pipe.
const ruWebID = "rutracker-web"

type ruBrowser struct {
	dir, root, proxy string
	gate             chan struct{}
	run              func(context.Context, string, string, string) (ruResponse, error)
}
type ruRow struct {
	Title, Category, Topic string
	Size                   int64
	Seeds, Peers           *int
}
type ruResponse struct {
	OK      bool
	Error   string
	Rows    []ruRow
	Torrent []byte
	Text    string
}

var (
	topicID      = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
	errRuLogin   = errors.New("Sign in to RuTracker.org in Settings → Network")
	errRuBrowser = errors.New("The dedicated RuTracker browser could not start")
)

func (b *ruBrowser) state() string {
	if b == nil {
		return ""
	}
	if _, e := os.Stat(filepath.Join(b.root, "enabled")); e == nil {
		return "connected"
	}
	return "disconnected"
}
func (b *ruBrowser) lock(ctx context.Context) error {
	select {
	case b.gate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (b *ruBrowser) release() { <-b.gate }
func (b *ruBrowser) account(ctx context.Context, action string) error {
	if b == nil {
		return errRuBrowser
	}
	if !oneOf(action, "connect", "disconnect") {
		return errors.New("Unknown sign-in action")
	}
	if err := b.lock(ctx); err != nil {
		return err
	}
	defer b.release()
	marker := filepath.Join(b.root, "enabled")
	if action == "disconnect" {
		// All files here belong to the separate, app-created profile only.
		if e := os.Remove(marker); e != nil && !os.IsNotExist(e) {
			return errors.New("Cannot disconnect the browser")
		}
		if e := os.RemoveAll(filepath.Join(b.root, "profile")); e != nil {
			return errors.New("Cannot clear the browser profile")
		}
		return nil
	}
	if os.MkdirAll(b.root, 0700) != nil {
		return errRuBrowser
	}
	if _, err := b.run(ctx, "login", "", ""); err != nil {
		return err
	}
	// A session-only sign-in can disappear as the window closes. Validate
	// from a fresh process before ever adding this indexer to a search.
	if _, err := b.run(ctx, "verify", "", ""); err != nil {
		if err == errRuLogin {
			_ = os.Remove(marker)
			return errors.New("Sign-in was not retained. Select Remember me on RuTracker and try again")
		}
		return err
	}
	if err := os.WriteFile(marker, []byte("1\n"), 0600); err != nil {
		return errors.New("Cannot enable RuTracker search")
	}
	return nil
}
func (a *App) ruAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if !readBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 11*time.Minute)
	defer cancel()
	b := a.search.ru
	if err := b.account(ctx, req.Action); err != nil {
		bad(w, err)
		return
	}
	send(w, map[string]string{"state": b.state()})
}
func topicTerm(q string) string {
	q = clean(q, 180)
	if s, err := charmap.Windows1251.NewEncoder().String(q); err == nil {
		q = s
	}
	return url.QueryEscape(q)
}
func (b *ruBrowser) request(ctx context.Context, action, q, topic string) (ruResponse, error) {
	if b == nil {
		return ruResponse{}, errRuLogin
	}
	if topic != "" && !topicID.MatchString(topic) {
		return ruResponse{}, errors.New("Invalid topic")
	}
	if err := b.lock(ctx); err != nil {
		return ruResponse{}, err
	}
	defer b.release()
	if b.state() != "connected" {
		return ruResponse{}, errRuLogin
	}
	out, err := b.run(ctx, action, topicTerm(q), topic)
	if err == errRuLogin {
		_ = os.Remove(filepath.Join(b.root, "enabled"))
	}
	return out, err
}

var ruNonVideo = regexp.MustCompile(`(?i)аудиокниг|литератур|саундтрек|\bsoundtrack|раздачи книг|игры для|игр[ыа] на|видеоуроки|ноты и|эротик|порно|\bxxx\b|музыка в|\bflac\b|\bmp3\b`)
var ruVideo = regexp.MustCompile(`(?i)фильм|кино|сериал|телешоу|телепередач|мульт|аниме|дорамы|спорт|телевизи|видео|документал|артхаус|комеди|триллер|фантастик|драмы|приключения|анимаци|\b(?:\d{3,4}[ip]|dvd\d|BD\d{2})\b`)

func (b *ruBrowser) query(ctx context.Context, q string) ([]jackettResult, error) {
	out, err := b.request(ctx, "search", q, "")
	if err != nil {
		return nil, err
	}
	var rows []jackettResult
	for _, row := range out.Rows {
		if !topicID.MatchString(row.Topic) || row.Title == "" || row.Size < 0 || row.Size > 1<<52 || ruNonVideo.MatchString(row.Category+" "+row.Title) || notVideoRE.MatchString(row.Title) || !(ruVideo.MatchString(row.Category+" "+row.Title) || formatRE.MatchString(row.Title)) {
			continue
		}
		rows = append(rows, jackettResult{Title: row.Title, Size: row.Size, Seeders: row.Seeds, Peers: row.Peers, topic: row.Topic})
	}
	return rows, nil
}
func (b *ruBrowser) fetch(ctx context.Context, s Source) (Source, error) {
	topic := strings.TrimPrefix(s.Download, "ru-web:")
	if !topicID.MatchString(topic) || s.public {
		return s, errors.New("Invalid account release")
	}
	out, err := b.request(ctx, "file", "", topic)
	if err != nil {
		return s, err
	}
	hash, err := torrentHash(out.Torrent)
	if err != nil || len(out.Torrent) > torrentLimit || (s.Hash != "" && s.Hash != hash) {
		return s, errors.New("Invalid RuTracker torrent")
	}
	s.Download = ""
	s.Hash = hash
	s.Torrent = out.Torrent
	return s, nil
}
