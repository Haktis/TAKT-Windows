package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed player/controls.lua
var luaScript []byte

type mpMessage struct {
	Event   string          `json:"event"`
	Name    string          `json:"name"`
	Reason  string          `json:"reason"`
	Error   string          `json:"error"`
	Request int             `json:"request_id"`
	Data    json.RawMessage `json:"data"`
}
type player struct {
	cmd      *exec.Cmd
	done     chan struct{}
	messages chan mpMessage
	conn     net.Conn
	dir      string
	stop     chan struct{}
}

// Keep the projector's typefaces local to the OSD so a film's own fonts
// take precedence in subtitles.
func writeOSDFonts(dir string) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	fonts, err := fs.Glob(site, "web/build/fonts/*.woff2")
	if err != nil {
		return err
	}
	classic, err := fs.Glob(site, "web/build/_app/immutable/assets/jetbrains-mono-*.woff2")
	if err != nil {
		return err
	}
	for _, name := range append(fonts, classic...) {
		data, err := site.ReadFile(name)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, filepath.Base(name)), data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func launch(ctx context.Context, c Config, item *Item) (*player, error) {
	dir, err := os.MkdirTemp(c.Runtime, "p-")
	if err != nil {
		return nil, errors.New("Cannot create the player runtime directory")
	}
	p := &player{done: make(chan struct{}), messages: make(chan mpMessage, 256), dir: dir, stop: make(chan struct{})}
	sock := playerPipe(dir)
	lua := filepath.Join(dir, "controls.lua")
	if err = os.WriteFile(lua, luaScript, 0600); err != nil {
		os.RemoveAll(dir)
		return nil, errors.New("Could not prepare player controls")
	}
	fontDir := filepath.Join(dir, "fonts")
	if err := writeOSDFonts(fontDir); err != nil {
		os.RemoveAll(dir)
		return nil, errors.New("Could not prepare player fonts")
	}
	opts := []string{"--osd-fonts-dir=" + fontDir, "--no-config", "--idle=yes", "--pause=yes", "--keep-open=no", "--no-terminal", "--osc=no", "--osd-level=0",
		"--no-load-scripts", "--no-ytdl", "--no-access-references", "--no-autoload-files", "--drag-and-drop=no", "--no-input-builtin-bindings",
		"--sub-auto=no", "--audio-file-auto=no", "--no-input-default-bindings", "--input-doubleclick-time=0", "--input-media-keys=yes",
		"--cursor-autohide=1500", "--no-window-dragging", "--volume-max=200", "--volume=100",
		"--audio-display=no", "--sub-ass-override=no", "--embeddedfonts=yes", "--title=[TAKT]",
		"--cache=yes", "--cache-pause=yes", "--cache-pause-initial=yes", "--cache-pause-wait=2", "--network-timeout=25",
		"--demuxer-max-bytes=256MiB", "--demuxer-max-back-bytes=64MiB", "--input-ipc-server=" + sock, "--script=" + lua}
	if c.headless {
		opts = append(opts, "--ao=null", "--vo=null", "--hwdec=no")
	} else {
		opts = append(opts, "--fullscreen", "--hwdec=auto-safe",
			// Tone map in mpv. Don't negotiate a new display mode on Wayland.
			"--target-colorspace-hint=no", "--target-prim=bt.709", "--target-trc=srgb", "--target-peak=100")
	}
	if item.Position > 0 {
		opts = append(opts, fmt.Sprintf("--start=%.3f", item.Position))
	}
	if item.Edition != nil {
		opts = append(opts, fmt.Sprintf("--edition=%d", *item.Edition))
	}
	p.cmd = child(context.Background(), c.MPV, opts...)
	if err = startChild(p.cmd); err != nil {
		os.RemoveAll(dir)
		return nil, errors.New("Could not start mpv. Check the configured executable")
	}
	go func() { p.cmd.Wait(); close(p.done) }()
	timeout := time.NewTimer(6 * time.Second)
	defer timeout.Stop()
	for {
		if conn, err := dialPlayer(sock); err == nil {
			p.conn = conn
			go p.read()
			return p, nil
		}
		select {
		case <-ctx.Done():
			p.close()
			return nil, ctx.Err()
		case <-p.done:
			p.close()
			return nil, errors.New("mpv exited before opening its IPC socket")
		case <-timeout.C:
			p.close()
			return nil, errors.New("mpv did not open its IPC socket")
		case <-time.After(25 * time.Millisecond):
		}
	}
}
func (p *player) read() {
	defer close(p.messages)
	s := bufio.NewScanner(p.conn)
	s.Buffer(make([]byte, 8192), 8<<20)
	for s.Scan() {
		var m mpMessage
		if json.Unmarshal(s.Bytes(), &m) == nil {
			select {
			case p.messages <- m:
			case <-p.stop:
				return
			}
		}
	}
}
func (p *player) send(id int, cmd ...any) error {
	p.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	return json.NewEncoder(p.conn).Encode(map[string]any{"command": cmd, "request_id": id})
}
func (p *player) set(name string, value any) { p.send(0, "set_property", name, value) }
func (p *player) close() {
	close(p.stop)
	if p.conn != nil {
		p.send(0, "quit")
		p.conn.Close()
	}
	select {
	case <-p.done:
	case <-time.After(1300 * time.Millisecond):
		p.cmd.Process.Kill()
		<-p.done
	}
	os.RemoveAll(p.dir)
}

type mpTrack struct {
	ID                                  int
	Type                                string
	Lang, Title, Codec                  string
	Channels                            int    `json:"demux-channel-count"`
	ExternalFilename                    string `json:"external-filename"`
	HearingImpaired                     bool   `json:"hearing-impaired"`
	External, Selected, Default, Forced bool
}

func (m mpTrack) track(extra map[string]Track) Track {
	t := Track{ID: m.ID, Kind: m.Type, Name: streamName(m.Type, m.Title, m.HearingImpaired), Lang: m.Lang, Codec: m.Codec, Origin: "embedded",
		Default: m.Default, Forced: m.Forced, Channels: m.Channels, Selected: m.Selected}
	if m.External {
		if v, ok := extra[m.ExternalFilename]; ok {
			t.Origin = v.Origin
			t.Attachment = v.Attachment
			t.Name = first(v.Name, t.Name)
			t.Lang = first(v.Lang, t.Lang)
		}
	}
	return t
}
func parseTracks(raw []byte, extra map[string]Track) []Track {
	var mp []mpTrack
	json.Unmarshal(raw, &mp)
	var out []Track
	for _, v := range mp {
		if oneOf(v.Type, "audio", "sub") {
			out = append(out, v.track(extra))
		}
	}
	return out
}
func selectedTrack(list []Track, kind string) *Track {
	for i := range list {
		if list[i].Kind == kind && list[i].Selected {
			return &list[i]
		}
	}
	return nil
}

// A numeric ID is a tie-breaker within the same file only. Tracks may be
// reordered between episodes or after loading an external subtitle.
func pickTrack(list []Track, kind string, saved *Track, p Preferences) int {
	lang := p.Audio
	dub := p.Dub
	if kind == "sub" {
		lang = p.Sub
		dub = ""
	}
	if saved != nil && saved.Lang != "" {
		lang = saved.Lang
	}
	best, id := 0, 0
	for _, t := range list {
		if t.Kind != kind {
			continue
		}
		score := 0
		if lang != "" && languageCode(t.Lang) == languageCode(lang) {
			score += 20
		}
		if dub != "" && strings.Contains(strings.ToLower(t.Name), strings.ToLower(dub)) {
			score += 50
		}
		if saved != nil {
			if saved.Attachment != "" && saved.Attachment == t.Attachment {
				return t.ID
			}
			if saved.Name != "" && strings.EqualFold(saved.Name, t.Name) {
				score += 100
			}
			if saved.ID == t.ID && (saved.Origin == t.Origin || saved.Origin == "") &&
				(saved.Lang == "" || languageCode(t.Lang) == languageCode(saved.Lang)) &&
				(saved.Name == "" || strings.EqualFold(saved.Name, t.Name)) {
				score += 80
			}
		}
		if score > 0 && t.Default {
			score += 2
		}
		if score > 0 && t.Forced {
			score--
		}
		if score > best {
			best, id = score, t.ID
		}
	}
	return id
}
func (j *job) playerStyle() map[string]any {
	profile := j.db.prefs("")
	var inks map[string]string
	if profile.Design == "classic" {
		t, _ := j.themes.snapshot()
		inks = t.colors()
		inks["index"] = t.Contact
	} else {
		inks = playerInks(j.cfg.themeDir, profile.Phosphor)
	}
	return map[string]any{"design": profile.Design, "uiMode": profile.UIMode, "uiScale": profile.UIScale,
		"reduced": profile.Reduced, "inks": inks}
}

func (j *job) updatePlayerStyle(p *player) {
	b, _ := json.Marshal(j.playerStyle())
	p.send(0, "script-message", "takt-style", string(b))
}

func (j *job) setupPlayer(p *player, item *Item) {
	entries := make([]map[string]any, 0, len(item.Files))
	for _, f := range item.Files {
		entries = append(entries, map[string]any{"id": f.ID, "name": filepath.Base(f.Path), "season": f.Season, "episode": f.Episode, "extra": f.Extra})
	}
	b, _ := json.Marshal(map[string]any{
		"style":    j.playerStyle(),
		"controls": item.Controls, "canImport": havePicker(),
		"files": entries, "current": item.File.ID, "title": item.Title.Name,
	})
	p.send(0, "script-message", "takt-init", string(b))
}
func (j *job) addTrackFiles(p *player, item *Item, external []Track) map[string]Track {
	extra := map[string]Track{}
	for _, t := range append(external, item.Attachments...) {
		var name string
		if t.Origin == "sidecar" && t.ID > 0 {
			name = j.engine.subURL(j.source.Hash, item.File.ID, t.ID)
		} else {
			name = j.cfg.attachment(t.Attachment)
		}
		if name != "" {
			extra[name] = t
			p.send(0, "sub-add", name, "auto", t.Name, first(t.Lang, "und"))
		}
	}
	return extra
}
func (p *player) selectTracks(list []Track, item *Item, prefs Preferences) {
	if n := pickTrack(list, "audio", item.Audio, prefs); n != 0 {
		p.set("aid", n)
	}
	if item.SubOff {
		p.set("sid", "no")
	} else if n := pickTrack(list, "sub", item.Sub, prefs); n != 0 {
		p.set("sid", n)
	}
}
