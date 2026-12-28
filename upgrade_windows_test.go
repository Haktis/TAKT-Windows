package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func waitForTray(t *testing.T, root string, match func(int) bool) (win.HWND, int) {
	t.Helper()
	for end := time.Now().Add(65 * time.Second); time.Now().Before(end); time.Sleep(150 * time.Millisecond) {
		h := win.FindWindow(wide("TAKT.Desktop"), wide("TAKT"))
		var id uint32
		win.GetWindowThreadProcessId(h, &id)
		if h == 0 || !match(int(id)) {
			continue
		}
		proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
		if err != nil {
			continue
		}
		var buf [32768]uint16
		n := uint32(len(buf))
		err = windows.QueryFullProcessImageName(proc, 0, &buf[0], &n)
		windows.CloseHandle(proc)
		if err == nil && strings.EqualFold(filepath.Join(root, "TAKT.exe"), windows.UTF16ToString(buf[:n])) {
			return h, int(id)
		}
	}
	t.Fatal("tray did not appear")
	return 0, 0
}

func TestWindowsUpgrade(t *testing.T) {
	if os.Getenv("TAKT_BUNDLE_TEST") == "" {
		t.Skip("release check")
	}
	if win.FindWindow(wide("TAKT.Desktop"), wide("TAKT")) != 0 {
		t.Fatal("close existing instance")
	}
	base := t.TempDir()
	root := filepath.Join(base, "TAKT portable")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	// Always operate on scratch copies, never the tester's running folder.
	stage := stageFixture(t, root, packageName)
	if err := os.Rename(filepath.Join(stage, "TAKT"), filepath.Join(base, "previous")); err != nil {
		t.Fatal(err)
	}
	for _, name := range managedFiles {
		if name == "CHANGELOG.md" {
			continue
		} // earlier installations shipped without it
		if err := os.Rename(filepath.Join(base, "previous", name), filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	data := filepath.Join(root, "data")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONFile(filepath.Join(data, "network.json"), proxyInput{}); err != nil {
		t.Fatal(err)
	}
	db, err := database(filepath.Join(data, "takt.db"))
	if err != nil {
		t.Fatal(err)
	}
	p := defaults()
	p.Design = "classic"
	p.UIMode = "minimal"
	p.Curvature = 75
	p.UIScale = 80
	if err = db.setPrefs("", p); err != nil {
		t.Fatal(err)
	}
	if err = db.save(Item{Key: "resume", Title: Title{Name: "Signal"}}, &Source{Hash: exampleHash}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for _, broken := range []bool{true, false} {
		stage = stageFixture(t, root, packageName)
		if broken {
			// Simulate a quarantined staged file, after verification.
			if err = os.Remove(filepath.Join(stage, "TAKT", "TAKT.exe")); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(filepath.Join(root, "TAKT.exe"), "--no-open")
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		h, _ := waitForTray(t, root, func(id int) bool { return id == cmd.Process.Pid })
		if err = startPatch(stage, cmd.Process.Pid, currentVersion()); err != nil {
			cmd.Process.Kill()
			t.Fatal(err)
		}
		win.PostMessage(h, win.WM_CLOSE, 0, 0)
		if err = cmd.Wait(); err != nil {
			t.Fatal(err)
		}
		h, id := waitForTray(t, root, func(id int) bool { return id != cmd.Process.Pid })
		for end := time.Now().Add(12 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if _, err = os.Stat(stage); os.IsNotExist(err) {
				break
			}
		}
		win.PostMessage(h, win.WM_CLOSE, 0, 0)
		if !waitProcess(id) {
			t.Fatal("restarted app did not close")
		}
		if _, err = os.Stat(stage); !os.IsNotExist(err) {
			t.Fatal("update staging was not cleaned up")
		}
		if _, err = os.Stat(filepath.Join(root, "CHANGELOG.md")); os.IsNotExist(err) != broken {
			t.Fatal("wrong build after restart")
		}
		db, err = database(filepath.Join(data, "takt.db"))
		if err != nil {
			t.Fatal(err)
		}
		item, _, err := db.get("resume")
		if err != nil || item.Title.Name != "Signal" || db.prefs("") != p {
			t.Fatal("profile changed")
		}
		db.Close()
		if _, err = os.Stat(filepath.Join(data, "network.json")); err != nil {
			t.Fatal(err)
		}
		t.Log(fmt.Sprintf("Signed update, restart and saved profile passed (rollback=%t)", broken))
	}
}
