package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

var appRoot string

func topicCommand(ctx context.Context, exe string) *exec.Cmd {
	return child(ctx, exe, "--read-public-topic")
}

func desktopInit() {
	exe, err := os.Executable()
	if err != nil {
		fatalError(err)
		os.Exit(1)
	}
	appRoot = filepath.Dir(exe)
	_ = windows.SetDllDirectory("")
	updateStartup()
}
func configuration(path string) (Config, error) {
	data := filepath.Join(appRoot, "data")
	c := Config{Listen: "127.0.0.1:7470", Data: data, Runtime: filepath.Join(data, "run"), MPV: mediaTool("mpv"), CacheGiB: 2, Catalog: "auto", Subtitles: "auto", SearchFirst: []string{"rutor", "nyaasi", "knaben", "noname-club"}}
	if path != "" {
		return c, errors.New("Use Settings > Services > Network to configure the portable edition")
	}
	for _, sub := range []string{"", "run", "subtitles", "services"} {
		if err := os.MkdirAll(filepath.Join(data, sub), 0700); err != nil {
			return c, errors.New("Extract the entire TAKT folder to a writable location")
		}
	}
	if f, err := os.OpenFile(filepath.Join(data, "takt.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600); err == nil {
		log.SetOutput(f)
	}
	c.Path = filepath.Join(data, "network.json")
	var err error
	c.portable, err = readPortable(c.Path)
	if err != nil {
		return c, err
	}
	c.catalogClient = c.portable.client(false)
	c.subtitleClient = c.catalogClient
	return c, nil
}
func lockApp(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}
func (c Config) personalMode(context.Context) string { return direct }
func mediaTool(name string) string {
	return filepath.Join(appRoot, "runtime", "media", name+".exe")
}
func child(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = filepath.Dir(name)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	// Never inherit a shell proxy, user profile override or an unrelated
	// service configuration. The two Jackett profiles own their routes.
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(strings.ToUpper(kv), "=")
		if strings.HasPrefix(k, "TS_") || strings.HasPrefix(k, "TAKT_") || strings.HasPrefix(k, "JACKETT_") || strings.HasPrefix(k, "DOTNET_") || strings.HasPrefix(k, "ASPNETCORE_") || strings.HasPrefix(k, "MPV_") || strings.HasPrefix(k, "PYTHON") || strings.HasSuffix(k, "_PROXY") {
			continue
		}
		cmd.Env = append(cmd.Env, kv)
	}
	return cmd
}
func directCommand(ctx context.Context, args ...string) *exec.Cmd {
	return child(ctx, args[0], args[1:]...)
}
func playerPipe(dir string) string {
	return fmt.Sprintf(`\\.\pipe\takt-%d-%s`, os.Getpid(), filepath.Base(dir))
}
func dialPlayer(address string) (net.Conn, error) {
	timeout := 100 * time.Millisecond
	return winio.DialPipe(address, &timeout)
}
func newRuBrowser(Config) *ruBrowser { return nil }
func newSampler(c Config) *peerSampler {
	if c.portable == nil {
		return nil
	}
	base := filepath.Join(appRoot, "runtime", "sampler")
	return samplerPool(func() *exec.Cmd {
		cmd := child(context.Background(), filepath.Join(base, "python.exe"), "-I", "-B", filepath.Join(base, "peer-sampler"))
		cmd.Env = append(cmd.Env, "XDG_RUNTIME_DIR="+c.Runtime)
		return cmd
	})
}
