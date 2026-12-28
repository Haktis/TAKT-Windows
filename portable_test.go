package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPortableRoutes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "network.json")
	p, err := readPortable(file)
	if err != nil {
		t.Fatal(err)
	}
	var directCount, proxyCount atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { directCount.Add(1); fmt.Fprint(w, "destination") }))
	defer target.Close()
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyCount.Add(1)
		if !r.URL.IsAbs() || r.URL.Host != strings.TrimPrefix(target.URL, "http://") {
			t.Error("wrong proxy destination")
		}
		fmt.Fprint(w, "proxy")
	}))
	defer gateway.Close()
	t.Setenv("HTTP_PROXY", gateway.URL)
	provider, required := p.client(false), p.client(true)
	check := func(c *http.Client, expected string) {
		t.Helper()
		res, err := c.Get(target.URL)
		if err != nil {
			if expected != "" {
				t.Fatal(err)
			}
			return
		}
		defer res.Body.Close()
		got, _ := io.ReadAll(res.Body)
		if string(got) != expected {
			t.Fatalf("expected %q, got %q", expected, got)
		}
	}
	check(provider, "")
	if err = p.save(proxyInput{gateway.URL}); err != nil {
		t.Fatal(err)
	}
	check(provider, "proxy")
	check(required, "proxy")
	check(localHTTP, "destination")
	gateway.Close()
	check(provider, "")
	if proxyCount.Load() != 2 || directCount.Load() != 1 {
		t.Fatal("route changed silently")
	}
	if err = p.save(proxyInput{}); err != nil {
		t.Fatal(err)
	}
	check(required, "")
	check(provider, "destination")
	if directCount.Load() != 2 {
		t.Fatal("explicit direct setting failed")
	}
}
func TestPortableSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "network.json")
	p, _ := readPortable(file)
	for _, s := range []string{"ftp://localhost:9000", "proxy.bad", "https://x:1", "http://x:0", "x:65536", "http://secret@a:1", "x:3/path", "x:9?token=abc", "http://a:4/#token"} {
		if p.save(proxyInput{s}) == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("failed settings persisted")
	}
	in := proxyInput{"socks5://name:secret@proxy.invalid:1080"}
	if err := p.save(in); err != nil {
		t.Fatal(err)
	}
	reloaded, err := readPortable(file)
	if err != nil || reloaded.proxy().String() != in.Proxy {
		t.Fatal("proxy lost")
	}
	a := App{cfg: Config{portable: reloaded, Listen: "127.0.0.1:7470"}}
	rec := httptest.NewRecorder()
	a.portableStatus(rec, httptest.NewRequest("GET", "/api/portable", nil))
	b := rec.Body.String()
	if strings.Contains(b, "secret") || strings.Contains(b, "name") || !strings.Contains(b, "proxy.invalid:1080") {
		t.Fatal("proxy was not redacted")
	}
}
