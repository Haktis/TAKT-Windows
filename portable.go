package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A nil route means direct access was explicitly selected. Until the user
// chooses a route, the catalogue stays quiet even if the UI requests artwork.
type portableSettings struct {
	mu          sync.RWMutex
	path        string
	initialized bool
	endpoint    *url.URL
	apply       func(*url.URL) error
}

type proxyInput struct {
	Proxy string `json:"proxy"`
}

func parseProxy(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, e := url.Parse(s)
	invalid := errors.New("Use HTTP or SOCKS5 with a host and port")
	if e != nil || !oneOf(u.Scheme, "http", "socks5") || u.Hostname() == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || len(s) > 2048 || strings.ContainsAny(u.Hostname(), " %/\\") {
		return nil, invalid
	}
	port, e := strconv.Atoi(u.Port())
	if e != nil || port < 1 || port > 65535 {
		return nil, invalid
	}
	if u.User != nil {
		pass, ok := u.User.Password()
		if !ok || pass == "" || u.User.Username() == "" || strings.ContainsAny(u.User.Username(), ":\r\n\x00") || strings.ContainsAny(pass, "\r\n\x00") {
			return nil, errors.New("Use username and password together")
		}
	}
	u.Path = ""
	return u, nil
}
func readPortable(path string) (*portableSettings, error) {
	p := &portableSettings{path: path}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return p, nil
	}
	var input proxyInput
	if err != nil || json.Unmarshal(data, &input) != nil {
		return nil, errors.New("Cannot read data/network.json")
	}
	p.initialized = true
	p.endpoint, err = parseProxy(input.Proxy)
	return p, err
}
func (p *portableSettings) proxy() *url.URL {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.endpoint
}
func (p *portableSettings) client(requireProxy bool) *http.Client {
	c := providerClient(nil)
	t := c.Transport.(*http.Transport)
	t.Proxy = func(*http.Request) (*url.URL, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()
		if !p.initialized || (requireProxy && p.endpoint == nil) {
			return nil, routeUnavailable
		}
		return p.endpoint, nil
	}
	return c
}

func writeJSONFile(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".takt-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
func (p *portableSettings) save(input proxyInput) error {
	u, err := parseProxy(input.Proxy)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if u != nil {
		input.Proxy = u.String()
	} else {
		input.Proxy = ""
	}
	if p.apply != nil {
		if err := p.apply(u); err != nil {
			_ = p.apply(p.endpoint)
			return errors.New("Cannot start the proxy indexer service")
		}
	}
	if err := writeJSONFile(p.path, input); err != nil {
		if p.apply != nil {
			_ = p.apply(p.endpoint)
		}
		return errors.New("Cannot write the portable data folder")
	}
	p.initialized = true
	p.endpoint = u
	return nil
}
func (a *App) portableStatus(w http.ResponseWriter, r *http.Request) {
	p := a.cfg.portable
	if p == nil {
		send(w, map[string]bool{"portable": false})
		return
	}
	p.mu.RLock()
	u, setup := p.endpoint, !p.initialized
	p.mu.RUnlock()
	display := ""
	if u != nil {
		display = u.Scheme + "://" + u.Host
	}
	send(w, map[string]any{"portable": true, "setup": setup, "address": display, "version": currentVersion()})
}
func (a *App) savePortable(w http.ResponseWriter, r *http.Request) {
	var input proxyInput
	if !readBody(w, r, &input) {
		return
	}
	if err := a.cfg.portable.save(input); err != nil {
		bad(w, err)
		return
	}
	a.cfg.catalogueHTTP().CloseIdleConnections()
	a.portableStatus(w, r)
}
func (*portableSettings) waitForListener(ctx context.Context, base string) {
	d := net.Dialer{Timeout: 250 * time.Millisecond}
	for {
		c, err := d.DialContext(ctx, "tcp", strings.TrimPrefix(base, "http://"))
		if err == nil {
			c.Close()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(150 * time.Millisecond):
		}
	}
}
