package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lxn/win"
	"golang.org/x/mod/semver"
	"golang.org/x/sys/windows"
)

// Windows keeps a mapped EXE locked. A temporary copy waits outside the
// media job until the tray, database and all its helper processes close.
func startPatch(stage string, parent int, target string) error {
	helper := filepath.Join(stage, "apply.exe")
	source, err := os.Open(filepath.Join(filepath.Dir(stage), "TAKT.exe"))
	if err != nil {
		return err
	}
	defer source.Close()
	f, err := os.OpenFile(helper, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, source)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	cmd := exec.Command(helper, "--apply-update", strconv.Itoa(parent), target)
	cmd.Dir = stage
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func waitProcess(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(e, windows.ERROR_INVALID_PARAMETER) {
		return true
	}
	if e != nil {
		return false
	}
	defer windows.CloseHandle(h)
	state, e := windows.WaitForSingleObject(h, 45000)
	return e == nil && state == windows.WAIT_OBJECT_0
}
func stageName(s string) bool {
	return filepath.Base(s) == s && strings.HasPrefix(s, ".takt-update-") && len(s) > len(".takt-update-")
}
func updateStartup() {
	if len(os.Args) == 4 && os.Args[1] == "--apply-update" {
		pid, _ := strconv.Atoi(os.Args[2])
		if stageName(filepath.Base(appRoot)) && filepath.Base(os.Args[0]) == "apply.exe" &&
			semver.IsValid(os.Args[3]) && waitProcess(pid) {
			if applyPatch(appRoot, os.Args[3]) == nil {
				os.Exit(0)
			}
		}
		os.Exit(1)
	}
	// The newly running process can remove the last helper only after it exits.
	if parent := os.Getenv("TAKT_UPDATE_PARENT"); parent != "" {
		id, _ := strconv.Atoi(parent)
		stage := os.Getenv("TAKT_UPDATE_DIR")
		if stageName(stage) {
			go func() {
				dir := filepath.Join(appRoot, stage)
				if waitProcess(id) {
					if b, e := os.ReadFile(filepath.Join(dir, "complete")); e == nil && string(b) == parent {
						os.RemoveAll(dir)
					}
				}
			}()
		}
	}
}

func runUpdated(root, stage string) (*exec.Cmd, error) {
	cmd := exec.Command(filepath.Join(root, "TAKT.exe"), "--no-open")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "TAKT_UPDATE_PARENT="+strconv.Itoa(os.Getpid()), "TAKT_UPDATE_DIR="+filepath.Base(stage))
	return cmd, cmd.Start()
}

func confirmUpdated(root, stage, target string) bool {
	cmd, err := runUpdated(root, stage)
	if err != nil {
		return false
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 900 * time.Millisecond}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-done:
			return false
		case <-time.After(250 * time.Millisecond):
		}
		h := win.FindWindow(wide("TAKT.Desktop"), wide("TAKT"))
		var pid uint32
		win.GetWindowThreadProcessId(h, &pid)
		if int(pid) != cmd.Process.Pid {
			continue
		}
		res, e := client.Get("http://127.0.0.1:7470/api/portable")
		if e != nil {
			continue
		}
		var status struct {
			Version  string
			Portable bool
		}
		e = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&status)
		res.Body.Close()
		if e == nil && status.Portable && status.Version == target {
			return true
		}
	}
	cmd.Process.Kill()
	<-done
	return false
}

// A short lock may outlive the process, e.g. while Windows scans a DLL.
func movePart(from, to string) error {
	until := time.Now().Add(5 * time.Second)
	for {
		err := os.Rename(from, to)
		if err == nil || time.Now().After(until) || os.IsNotExist(err) {
			return err
		}
		time.Sleep(180 * time.Millisecond)
	}
}

func applyPatch(stage, target string) error {
	root := filepath.Dir(stage)
	stash := filepath.Join(stage, "previous")
	incoming := filepath.Join(stage, "TAKT")
	var saved, placed []string
	var err error
	if err = os.Mkdir(stash, 0700); err == nil {
		for _, name := range managedFiles {
			path := filepath.Join(root, name)
			if _, e := os.Lstat(path); !os.IsNotExist(e) {
				err = movePart(path, filepath.Join(stash, name))
				if err != nil {
					break
				}
				saved = append(saved, name)
			}
			err = movePart(filepath.Join(incoming, name), path)
			if err != nil {
				break
			}
			placed = append(placed, name)
		}
	}
	if err == nil && confirmUpdated(root, stage, target) {
		return os.WriteFile(filepath.Join(stage, "complete"), []byte(strconv.Itoa(os.Getpid())), 0600)
	}
	// Retain the backup for manual recovery if a locked file blocks restoration.
	for _, name := range placed {
		if e := movePart(filepath.Join(root, name), filepath.Join(incoming, name)); e != nil {
			return e
		}
	}
	for _, name := range saved {
		if e := movePart(filepath.Join(stash, name), filepath.Join(root, name)); e != nil {
			return e
		}
	}
	os.WriteFile(filepath.Join(root, "data", "update-failed"), nil, 0600)
	if old, e := runUpdated(root, stage); e == nil {
		old.Process.Release()
		os.WriteFile(filepath.Join(stage, "complete"), []byte(strconv.Itoa(os.Getpid())), 0600)
	}
	return errors.New("restored previous version")
}
