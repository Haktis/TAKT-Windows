package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const themeMenu = `{"styles":{
 "dark":{"name":"Black cherry","family":"dark","colors":{"base":"0e0509","panel":"290f1b","accent":"ff668d","hot":"FFABC2","text":"fbe0e9","dim":"e39caf"}},
 "light":{"name":"Rose paper","family":"light","colors":{"base":"f2e6e8","panel":"ead5dd","accent":"982747","hot":"6f1234","text":"36121e","dim":"673045"}},
 "classic":{"name":"Velvet","family":"classic","colors":{"base":"160910","panel":"260f16","accent":"d94f66","hot":"ff8098","text":"e6c4cb","dim":"9c5560"}}
}}`

// The real picker commits a preview and an Escape rollback with atomic renames.
func putTheme(t *testing.T, dir, file, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(dir, ".preview")
	if err := os.WriteFile(tmp, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, file)); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopPalette(t *testing.T) {
	dir := t.TempDir()
	putTheme(t, dir, "menu.json", themeMenu)
	putTheme(t, dir, "current", "dark\n")
	p := readTheme(dir)
	if p.Name != "Black cherry" || p.Base != "#0e0509" || p.Scheme != "dark" || p.Hot != "#ffabc2" || p.Raised != "#1b0a12" {
		t.Fatalf("unexpected desktop palette: %+v", p)
	}
	putTheme(t, dir, "current", "light")
	p = readTheme(dir)
	if p.Name != "Rose paper" || p.Scheme != "light" || p.Text != "#36121e" || p.Hot != "#6f1234" {
		t.Fatalf("unexpected light palette: %+v", p)
	}
	for _, entry := range []struct{ key, menu string }{
		{"classic", themeMenu},
		{"missing", themeMenu},
		{"../dark", themeMenu},
		{"dark", "{"},
		{"dark", strings.Replace(themeMenu, "FFABC2", "red; }", 1)},
		{"dark", strings.Replace(themeMenu, "fbe0e9", "00000", 1)},
		{"dark", strings.Repeat(" ", 256<<10) + themeMenu},
	} {
		putTheme(t, dir, "current", entry.key)
		putTheme(t, dir, "menu.json", entry.menu)
		if got := readTheme(dir); got != velvet {
			t.Errorf("%s did not resolve to the original Velvet palette: %+v", entry.key, got)
		}
	}
}

func TestThemeStream(t *testing.T) {
	c := privateConfig(t)
	server := httptest.NewUnstartedServer(nil)
	c.Listen = server.Listener.Addr().String()
	a := testApp(t, c)
	server.Config.Handler = a.routes()
	server.Start()
	defer server.Close()
	client := http.Client{Timeout: 6 * time.Second}
	resp, err := client.Get(server.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	events := bufio.NewScanner(resp.Body)
	line := func() string {
		t.Helper()
		if !events.Scan() {
			t.Fatal("missing event", events.Err())
		}
		return events.Text()
	}
	if !strings.HasPrefix(line(), "id: ") || !strings.HasPrefix(line(), "data: ") || line() != "" {
		t.Fatal("expected current playback state first")
	}
	next := func(name, base string) {
		t.Helper()
		if msg := line(); msg != "event: theme" {
			t.Fatalf("unexpected event %q", msg)
		}
		var v struct {
			Name   string
			Colors map[string]string
		}
		if json.Unmarshal([]byte(strings.TrimPrefix(line(), "data: ")), &v) != nil || line() != "" || v.Name != name || v.Colors["base"] != base {
			t.Fatalf("expected %s, got %+v", name, v)
		}
	}
	next("Velvet", velvet.Base)
	s, changed := a.snapshot()
	dir := c.themeDir
	putTheme(t, dir, "menu.json", themeMenu)
	putTheme(t, dir, "current", "dark\n")
	next("Black cherry", "#0e0509")
	putTheme(t, dir, "current", "light\n")
	next("Rose paper", "#f2e6e8")
	for path, want := range map[string]string{"/theme.css": "--hot:#6f1234", "/takt.svg": "#f2e6e8"} {
		r := httptest.NewRequest("GET", server.URL+path, nil)
		w := httptest.NewRecorder()
		server.Config.Handler.ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("theme was missing on first paint of %s: %s", path, w.Body.String())
		}
	}
	putTheme(t, dir, "current", "dark\n")
	next("Black cherry", "#0e0509")
	putTheme(t, dir, "menu.json", strings.Replace(themeMenu, "0e0509", "241626", 1))
	next("Black cherry", "#241626")
	if err := os.Remove(filepath.Join(dir, "current")); err != nil {
		t.Fatal(err)
	}
	next("Velvet", velvet.Base)
	putTheme(t, dir, "current", "light\n")
	next("Rose paper", "#f2e6e8")
	if after, ch := a.snapshot(); after.Revision != s.Revision || ch != changed {
		t.Fatal("theme updates changed the playback state")
	}
}

func TestProjectorMenu(t *testing.T) {
	dir := t.TempDir()
	putTheme(t, dir, "menu.json", themeMenu)
	styles := desktopThemes(dir)
	if styles["dark"].Name != "Black cherry" || styles["light"].Accent != "#982747" {
		t.Fatal(styles)
	}
	for _, id := range []string{"original", "cobalt", "desktop/light"} {
		if !validPhosphor(id) {
			t.Fatal(id)
		}
	}
	for _, id := range []string{"desktop/../current", "desktop/", "desktop/fo:o"} {
		if validPhosphor(id) {
			t.Fatal(id)
		}
	}
}

func TestPlayerFollowsProjectorStock(t *testing.T) {
	dir := t.TempDir()
	putTheme(t, dir, "menu.json", themeMenu)
	putTheme(t, dir, "current", "light")
	for _, id := range []string{"original", "desktop/missing"} {
		if got := playerInks(dir, id); got["base"] != "#080809" || got["index"] != "#ffbd5b" {
			t.Fatalf("unexpected default %v", got)
		}
	}
	for name, style := range desktopThemes(dir) {
		inks := playerInks(dir, "desktop/"+name)
		if inks["base"] != style.Base || inks["text"] != style.Text || inks["index"] == inks["hot"] || inks["index"] != style.Contact {
			t.Fatal(name, inks)
		}
	}
	for name, stock := range stocks {
		if !validPhosphor(name) || playerInks(dir, name)["accent"] != stock.Accent {
			t.Fatal(name)
		}
	}
}
