package main

import (
	"context"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// The desktop supplies a palette, never CSS, Lua or a filename to execute.
// Keep the original TAKT palette complete for standalone installations.
type theme struct {
	Name, Scheme                      string
	Base, Panel, Raised, Border, Rail string
	Text, Soft, Dim                   string
	Accent, Hot, Hover, Echo, Contact string
}

var velvet = theme{
	Name: "Velvet", Scheme: "dark", Contact: "#fcbe59",
	Base: "#160910", Panel: "#260f16", Raised: "#1d0d14", Border: "#3a1a22", Rail: "#4a2530",
	Text: "#e6c4cb", Soft: "#c4a8ae", Dim: "#9c5560",
	Accent: "#d94f66", Hot: "#ff8098", Hover: "#ffacc0", Echo: "#9c3d50",
}

func (t theme) colors() map[string]string {
	return map[string]string{
		"base": t.Base, "panel": t.Panel, "raised": t.Raised, "border": t.Border, "rail-color": t.Rail,
		"text": t.Text, "soft": t.Soft, "dim": t.Dim, "accent": t.Accent,
		"hot": t.Hot, "hover": t.Hover, "echo": t.Echo,
	}
}

// Mix validated six-digit sRGB tokens using the same rounding as the desktop.
func mixColor(from, to string, amount float64) string {
	a, _ := hex.DecodeString(from[1:])
	b, _ := hex.DecodeString(to[1:])
	for i := range a {
		a[i] = byte(math.RoundToEven(float64(a[i]) + (float64(b[i])-float64(a[i]))*amount))
	}
	return "#" + hex.EncodeToString(a)
}

func themeFile(dir, name string, limit int64) ([]byte, error) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, os.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return limited(f, limit)
}

type swatches struct{ Base, Panel, Text, Dim, Accent, Hot string }

func readTheme(dir string) theme {
	if dir == "" {
		return velvet
	}
	current, err := themeFile(dir, "current", 128)
	if err != nil {
		return velvet
	}
	if t, ok := desktopThemes(dir)[strings.TrimSpace(string(current))]; ok {
		return t
	}
	return velvet
}

var themeKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,48}$`)

type desktopStyle struct {
	Name, Family string
	Colors       swatches
}

func desktopThemes(dir string) map[string]theme {
	out := make(map[string]theme)
	if dir == "" {
		return out
	}
	menu, err := themeFile(dir, "menu.json", 256<<10)
	if err != nil {
		return out
	}
	var desktop struct{ Styles map[string]desktopStyle }
	if json.Unmarshal(menu, &desktop) != nil {
		return out
	}
	for key, style := range desktop.Styles {
		if !themeKey.MatchString(key) || strings.TrimSpace(style.Name) == "" || len(style.Name) > 96 {
			continue
		}
		if t := paletteFor(style); t.Name != "" {
			out[key] = t
		}
	}
	return out
}
func paletteFor(style desktopStyle) theme {
	c := style.Colors
	for _, v := range []*string{&c.Base, &c.Panel, &c.Text, &c.Dim, &c.Accent, &c.Hot} {
		if len(*v) != 6 {
			return theme{}
		}
		if _, err := hex.DecodeString(*v); err != nil {
			return theme{}
		}
		*v = "#" + strings.ToLower(*v)
	}
	// Preserve the hand-tuned shades of the original Velvet design.
	if c == (swatches{velvet.Base, velvet.Panel, velvet.Text, velvet.Dim, velvet.Accent, velvet.Hot}) {
		t := velvet
		t.Name = style.Name
		return t
	}
	scheme := "dark"
	if style.Family == "light" {
		scheme = "light"
	}
	// Hot and Accent are often two shades of the same red. Give the
	// grip an independent hue, keyed to this palette's white point.
	channels, _ := hex.DecodeString(c.Accent[1:])
	metal := "#ffbe4a"
	if scheme == "light" {
		metal = "#874d00"
	}
	if channels[0] >= channels[2] && int(channels[1])-int(channels[2]) > 46 {
		metal = "#61efff"
		if scheme == "light" {
			metal = "#006772"
		}
	}
	border := mixColor(c.Panel, c.Accent, .28)
	return theme{
		Name: style.Name, Scheme: scheme, Contact: mixColor(metal, c.Text, .12), Base: c.Base, Panel: c.Panel, Text: c.Text, Dim: c.Dim,
		Accent: c.Accent, Hot: c.Hot, Raised: mixColor(c.Base, c.Panel, .48),
		Soft: mixColor(c.Text, c.Base, .12), Border: border, Rail: mixColor(border, c.Dim, .28),
		Hover: mixColor(c.Hot, c.Text, .45), Echo: mixColor(c.Accent, c.Base, .30),
	}
}

// Both the embedded projector and the private mpv overlay use this stock list.
//
//go:embed web/projector/stocks.json
var stockJSON []byte

type stock struct{ Accent, Index, Paper, Base string }

var stocks = func() map[string]stock {
	var inks map[string]stock
	if err := json.Unmarshal(stockJSON, &inks); err != nil {
		panic(err)
	}
	return inks
}()

func playerInks(dir, choice string) map[string]string {
	if key, ok := strings.CutPrefix(choice, "desktop/"); ok {
		if t, ok := desktopThemes(dir)[key]; ok {
			colors := t.colors()
			colors["index"] = t.Contact
			return colors
		}
	}
	s, ok := stocks[choice]
	if !ok {
		s = stocks["original"]
	}
	return map[string]string{
		"base": s.Base, "panel": mixColor(s.Base, s.Accent, .07), "text": s.Paper,
		"dim": mixColor(s.Paper, s.Base, .34), "accent": s.Accent, "index": s.Index,
		"hot": mixColor(s.Accent, s.Paper, .32),
	}
}

type themeFeed struct {
	mu      sync.Mutex
	current theme
	changed chan struct{}
}

func (f *themeFeed) snapshot() (theme, <-chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.current, f.changed
}

func (f *themeFeed) update(next theme) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if next != f.current {
		f.current = next
		close(f.changed)
		f.changed = make(chan struct{})
	}
}

func watchThemes(ctx context.Context, dir string) *themeFeed {
	f := &themeFeed{current: velvet, changed: make(chan struct{})}
	if dir == "" {
		return f
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		f.current = readTheme(dir)
		return f
	}
	// Super+T atomically replaces "current" on preview and rollback.
	// Watch its directory so the first replacement cannot detach us.
	parentErr := w.Add(filepath.Dir(dir))
	dirErr := w.Add(dir)
	f.current = readTheme(dir)
	if parentErr != nil && dirErr != nil {
		w.Close()
		return f
	}
	go func() {
		defer w.Close()
		current, menu := filepath.Join(dir, "current"), filepath.Join(dir, "menu.json")
		var pending <-chan time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case event, open := <-w.Events:
				if !open {
					return
				}
				switch event.Name {
				case dir:
					if event.Has(fsnotify.Create) {
						_ = w.Add(dir)
					}
				case current, menu:
				default:
					continue
				}
			case _, open := <-w.Errors:
				if !open {
					return
				}
			case <-pending:
				pending = nil
				f.update(readTheme(dir))
				continue
			}
			// Coalesce a menu refresh and its selection into one visual update.
			pending = time.After(24 * time.Millisecond)
		}
	}()
	return f
}

// A render-blocking stylesheet applies the current palette before hydration.
// Subsequent edits arrive on the existing event stream.
func (t theme) stylesheet() string {
	var css strings.Builder
	fmt.Fprintf(&css, ":root{color-scheme:%s;", t.Scheme)
	colors := t.colors()
	for _, name := range slices.Sorted(maps.Keys(colors)) {
		fmt.Fprintf(&css, "--%s:%s;", name, colors[name])
	}
	css.WriteString("}")
	return css.String()
}
