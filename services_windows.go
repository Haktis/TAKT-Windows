package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed scripts/public-indexers.txt
var initialIndexers string

//go:embed scripts/engine.json
var initialEngine []byte

// The browser is launched through the shell, outside this job. Closing the
// last job handle also cleans up our helpers if the tray dies unexpectedly.
var helpers windows.Handle

func startChild(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	if helpers == 0 {
		return nil
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		defer windows.CloseHandle(h)
		err = windows.AssignProcessToJobObject(helpers, h)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
	return err
}
func createJob() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, e := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); e != nil {
		windows.CloseHandle(job)
		return e
	}
	helpers = job
	return nil
}

// Start only copies in the extracted directory. Each service owns a separate
// data tree, and only its original process handle is used for shutdown.
type helper struct {
	name, path, dir string
	args            []string
	stop            context.CancelFunc
	done            chan struct{}
}

func (s *helper) close() {
	if s.stop != nil {
		s.stop()
		<-s.done
		s.stop = nil
	}
}
func (s *helper) start() error {
	ctx, cancel := context.WithCancel(context.Background())
	start := func() (*exec.Cmd, error) {
		cmd := child(ctx, s.path, s.args...)
		cmd.Dir = s.dir
		return cmd, startChild(cmd)
	}
	cmd, err := start()
	if err != nil {
		cancel()
		return fmt.Errorf("Cannot start %s: %w", s.name, err)
	}
	s.stop = cancel
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		defer cancel()
		for retries := 0; ; retries++ {
			started := time.Now()
			err := cmd.Wait()
			if ctx.Err() != nil {
				return
			}
			if time.Since(started) > time.Minute {
				retries = 0
			}
			log.Printf("%s exited (%v)", s.name, err)
			if retries >= 3 {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second << retries):
			}
			cmd, err = start()
			if err != nil {
				log.Printf("%s could not restart", s.name)
				return
			}
		}
	}()
	return nil
}
func localPorts() (ports [3]int, err error) {
	for i := range ports {
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			return ports, e
		}
		defer l.Close()
		ports[i] = l.Addr().(*net.TCPAddr).Port
	}
	return ports, nil
}
func loopback(port int) string { return fmt.Sprintf("http://127.0.0.1:%d", port) }
func newAPIKey() string {
	var buf [16]byte
	rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

func prepareJackett(dir, key string, port int, proxyURL *url.URL) error {
	indexers := filepath.Join(dir, "Indexers")
	if err := os.MkdirAll(indexers, 0700); err != nil {
		return err
	}
	// Seed public defaults exactly once. Never duplicate a tracker's cookies
	// or private credentials into the other route.
	marker := filepath.Join(dir, ".defaults")
	if _, err := os.Stat(marker); os.IsNotExist(err) {
		for _, id := range strings.Fields(initialIndexers) {
			name := filepath.Join(indexers, id+".json")
			if _, err := os.Stat(name); os.IsNotExist(err) {
				if err := os.WriteFile(name, []byte("[]"), 0600); err != nil {
					return err
				}
			}
		}
		if err := os.WriteFile(marker, nil, 0600); err != nil {
			return err
		}
	}
	config := map[string]any{}
	path := filepath.Join(dir, "ServerConfig.json")
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &config) != nil || config == nil {
			return errors.New("Invalid Jackett profile")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	config["APIKey"], config["Port"], config["LocalBindAddress"] = key, port, "127.0.0.1"
	config["UpdateDisabled"], config["AllowExternal"], config["AllowCORS"] = true, false, false
	config["ProxyType"], config["ProxyUrl"], config["ProxyPort"] = -1, nil, nil
	config["ProxyUsername"], config["ProxyPassword"] = nil, nil
	if proxyURL != nil {
		config["ProxyType"] = 0
		if proxyURL.Scheme == "socks5" {
			config["ProxyType"] = 2
		}
		n, _ := strconv.Atoi(proxyURL.Port())
		config["ProxyUrl"] = strings.TrimSuffix(proxyURL.Host, ":"+proxyURL.Port())
		config["ProxyPort"] = n
		if proxyURL.User != nil {
			config["ProxyUsername"] = proxyURL.User.Username()
			config["ProxyPassword"], _ = proxyURL.User.Password()
		}
	}
	return writeJSONFile(path, config)
}
func launchServices(ctx context.Context, c *Config) (func(), error) {
	root := filepath.Join(appRoot, "runtime")
	engineDir := filepath.Join(c.Data, "services", "engine")
	engine := &helper{name: "TorrServer", dir: engineDir, path: filepath.Join(root, "TorrServer.exe")}
	jackett := func(name string) *helper {
		dir := filepath.Join(c.Data, "services", name)
		return &helper{name: name, path: filepath.Join(root, "Jackett", "JackettConsole.exe"), dir: filepath.Join(root, "Jackett"), args: []string{"--DataFolder", dir, "--NoUpdates", "--NoRestart"}}
	}
	primary, secondary := jackett("direct"), jackett("proxy")
	for _, file := range []string{engine.path, primary.path, c.MPV, mediaTool("ffprobe"), mediaTool("ffmpeg"), filepath.Join(root, "sampler", "python.exe")} {
		if st, e := os.Stat(file); e != nil || !st.Mode().IsRegular() {
			return nil, fmt.Errorf("Extract the entire TAKT folder. Missing %s", filepath.Base(file))
		}
	}
	if err := os.MkdirAll(engineDir, 0700); err != nil {
		return nil, err
	}
	engineConfig := filepath.Join(engineDir, "settings.json")
	if _, err := os.Stat(engineConfig); os.IsNotExist(err) {
		var defaults struct{ BitTorr map[string]any }
		if err = json.Unmarshal(initialEngine, &defaults); err != nil {
			return nil, err
		}
		defaults.BitTorr["CacheSize"] = int64(c.CacheGiB) << 30
		if err = writeJSONFile(engineConfig, defaults); err != nil {
			return nil, err
		}
	}
	ports, err := localPorts()
	if err != nil {
		return nil, err
	}
	engine.args = []string{"--ip", "127.0.0.1", "--port", strconv.Itoa(ports[0]), "--path", engineDir}
	c.TorrServer, c.Jackett, c.ProxyJackett = loopback(ports[0]), loopback(ports[1]), loopback(ports[2])
	c.JackettKey, c.ProxyJackettKey = newAPIKey(), newAPIKey()
	if err = prepareJackett(primary.args[1], c.JackettKey, ports[1], nil); err != nil {
		return nil, err
	}
	if err = createJob(); err != nil {
		return nil, err
	}
	p := c.portable
	cleanup := func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.apply = nil
		secondary.close()
		primary.close()
		engine.close()
		windows.CloseHandle(helpers)
	}
	var once sync.Once
	closeAll := func() { once.Do(cleanup) }
	p.apply = func(u *url.URL) error {
		secondary.close()
		if u == nil {
			// Remove obsolete proxy credentials from a disabled profile.
			if _, err := os.Stat(secondary.args[1]); os.IsNotExist(err) {
				return nil
			}
		}
		if err := prepareJackett(secondary.args[1], c.ProxyJackettKey, ports[2], u); err != nil {
			return err
		}
		if u == nil {
			return nil
		}
		return secondary.start()
	}
	if err = engine.start(); err == nil {
		err = primary.start()
	}
	if err == nil {
		err = p.apply(p.proxy())
	}
	if err != nil {
		closeAll()
		return nil, err
	}
	return closeAll, nil
}
