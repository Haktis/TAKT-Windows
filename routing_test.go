package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

type profile struct {
	*httptest.Server
	key          string
	kind         string
	queryErr     string
	failDownload bool
	responseHash string
	queries      atomic.Int32
	fetches      atomic.Int32
}

func jackettFixture(t *testing.T, key string) *profile {
	f := &profile{key: key, kind: "public", responseHash: exampleHash}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2.0/indexers/all/results/torznab/api", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != key {
			t.Error("wrong api key")
		}
		fmt.Fprintf(w, `<indexers><indexer id="one"><title>One</title><language>en</language><type>%s</type></indexer></indexers>`, f.kind)
	})
	mux.HandleFunc("/api/v2.0/indexers/one/results", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != key {
			t.Error("wrong route credentials")
		}
		f.queries.Add(1)
		if f.queryErr != "" {
			fmt.Fprintf(w, `{"Indexers":[{"Status":"Error","Error":%q}]}`, f.queryErr)
			return
		}
		fmt.Fprintf(w, `{"Indexers":[{"Status":1}],"Results":[{"Title":"Signal","Link":%q,"InfoHash":%q}]}`, "http://"+r.Host+"/dl/one?token="+url.QueryEscape(key), f.responseHash)
	})
	mux.HandleFunc("/dl/one", func(w http.ResponseWriter, r *http.Request) {
		f.fetches.Add(1)
		if r.URL.Query().Get("token") != key {
			t.Error("crossed download tickets")
		}
		if f.failDownload {
			w.WriteHeader(502)
			return
		}
		w.Header().Set("Location", exampleMagnet)
		w.WriteHeader(302)
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}
func pairedApp(t *testing.T) (*App, *profile, *profile) {
	c := privateConfig(t)
	d, p := jackettFixture(t, "direct-private-token"), jackettFixture(t, "proxy-private-token")
	c.Jackett, c.JackettKey = d.URL, d.key
	c.ProxyJackett, c.ProxyJackettKey = p.URL, p.key
	return testApp(t, c), d, p
}
func results(t *testing.T, a *App) (Batch, Source) {
	t.Helper()
	var b Batch
	err := a.search.search(t.Context(), Search{Query: "Signal"}, defaults(), func(next Batch) error {
		b = next
		encoded, _ := json.Marshal(b)
		if strings.Contains(string(encoded), "private-token") || strings.Contains(string(encoded), exampleHash) {
			t.Error("private details in stream")
		}
		return nil
	})
	if err != nil || b.Total != 1 || b.Done != 1 {
		t.Fatal(b, err)
	}
	if b.Failed != 0 {
		return b, Source{}
	}
	if len(b.Releases) != 1 {
		t.Fatal(b)
	}
	src, err := a.search.lookup(b.Releases[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	return b, src
}

func TestRouteFallbackAndHistory(t *testing.T) {
	a, d, p := pairedApp(t)
	p.queryErr = "Exception: connection refused private-token\n   at FlareSolverrSharp.ClearanceHandler.SendAsync()"
	b, _ := results(t, a)
	if b.Failed != 0 || b.Releases[0].Reports[0].Via != direct || d.queries.Load() != 1 || p.queries.Load() != 1 {
		t.Fatal("expected second route", b)
	}
	results(t, a)
	if d.queries.Load() != 2 || p.queries.Load() != 1 {
		t.Error("last working route forgotten")
	}
	if err := a.db.setRoute("one", Route{Search: proxy, Download: same}); err != nil {
		t.Fatal(err)
	}
	b, _ = results(t, a)
	if b.Failed != 1 || d.queries.Load() != 2 {
		t.Fatal("manual route was ignored")
	}
}
func TestAccountAndChallengePinning(t *testing.T) {
	for _, msg := range []string{"authentication failed", "403 Forbidden", "429 rate limited", "FlareSolverr Timeout after 55.0 seconds", "CAPTCHA"} {
		t.Run(msg, func(t *testing.T) {
			a, d, p := pairedApp(t)
			p.queryErr = msg + " private-token"
			b, _ := results(t, a)
			if b.Failed != 1 || d.queries.Load() != 0 {
				t.Fatal("retried restricted failure")
			}
			list, err := a.search.indexers(t.Context())
			if err != nil || list[0].Test == nil || strings.Contains(list[0].Test.Issue, "private-token") {
				t.Fatal("unsafe issue report", list, err)
			}
		})
	}
	a, d, p := pairedApp(t)
	d.kind, p.kind = "semi-private", "semi-private"
	d.queryErr = "timeout"
	b, _ := results(t, a)
	if b.Failed != 1 || p.queries.Load() != 0 {
		t.Error("account route leaked")
	}
}
func TestSeparateDownloadTicket(t *testing.T) {
	for _, tc := range []struct {
		policy                string
		fail, wrong           bool
		directHits, proxyHits int32
	}{
		{same, false, false, 0, 1}, {direct, false, false, 1, 0}, {auto, true, false, 1, 1}, {direct, false, true, 0, 0},
	} {
		a, d, p := pairedApp(t)
		p.failDownload = tc.fail
		if tc.wrong {
			d.responseHash = strings.Repeat("3", 40)
		}
		if err := a.db.setRoute("one", Route{Search: proxy, Download: tc.policy}); err != nil {
			t.Fatal(err)
		}
		_, src := results(t, a)
		got, err := a.search.download(t.Context(), src)
		if tc.wrong != (err != nil) || !tc.wrong && got.Magnet == "" || d.fetches.Load() != tc.directHits || p.fetches.Load() != tc.proxyHits {
			t.Fatalf("%+v %v %d %d", tc, err, d.fetches.Load(), p.fetches.Load())
		}
	}
}
func TestAutoFetchAndOfflinePin(t *testing.T) {
	a, d, p := pairedApp(t)
	p.failDownload = true
	_, src := results(t, a)
	if _, err := a.search.download(t.Context(), src); err != nil || d.fetches.Load() != 1 || p.fetches.Load() != 1 {
		t.Fatal("automatic fetch did not use both profiles", err)
	}
	if err := a.db.setRoute("one", Route{Search: proxy, Download: direct}); err != nil {
		t.Fatal(err)
	}
	d.Close()
	_, src = results(t, a)
	if _, err := a.search.download(t.Context(), src); err != routeUnavailable || p.fetches.Load() != 1 {
		t.Fatal("used proxy despite pinned direct fetch", err)
	}
	if err := a.db.setRoute("one", Route{Search: direct, Download: same}); err != nil {
		t.Fatal(err)
	}
	b, _ := results(t, a)
	if b.Failed != 1 || p.queries.Load() != 2 {
		t.Fatal("used proxy despite pinned direct search", b)
	}
}

func TestNoFallbackBetweenAccountAndPublic(t *testing.T) {
	a, d, p := pairedApp(t)
	p.failDownload = true
	_, src := results(t, a)
	src.retrieval.indexer.Download = same
	src.alternatives = []Source{{Hash: src.Hash, public: false, Download: d.URL + "/dl/one?token=" + d.key}}
	if _, err := a.search.download(t.Context(), src); err == nil || d.fetches.Load() != 0 {
		t.Fatal("a public release used an account ticket", err)
	}
}

func TestRoutingEndpoint(t *testing.T) {
	a, d, p := pairedApp(t)
	ts := httptest.NewServer(a.routes())
	defer ts.Close()
	call := func(path, payload string, want int) string {
		req, _ := http.NewRequest("POST", ts.URL+"/api/"+path, strings.NewReader(payload))
		req.Host = a.cfg.Listen
		req.Header.Set("Origin", "http://"+a.cfg.Listen)
		req.Header.Set("Content-Type", "application/json")
		res, err := localHTTP.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != want || strings.Contains(string(b), "private-token") {
			t.Fatal(res.StatusCode, string(b))
		}
		return string(b)
	}
	call("route", `{"id":"one","route":"direct","download":"auto"}`, 200)
	call("route", `{"id":"invalid","route":"direct","download":"same"}`, 400)
	call("route", `{"id":"one","route":"direct","download":"http://127.0.0.1:1"}`, 400)
	call("test-indexer", `{"id":"one","route":"direct"}`, 200)
	if d.queries.Load() != 1 || p.queries.Load() != 0 {
		t.Fatal("wrong test route")
	}
	call("route", `{"id":"one","route":"off","download":"auto"}`, 200)
	call("test-indexer", `{"id":"one","route":"direct"}`, 400)
	call("sources", `{"query":"Signal"}`, 200)
	if d.queries.Load() != 1 || p.queries.Load() != 0 {
		t.Fatal("disabled indexer still queried")
	}
	call("route", `{"id":"one","route":"direct","download":"auto"}`, 200)
	a.search.guard = func(context.Context) string { return "blocked" }
	b, _ := results(t, a)
	if b.Failed != 1 || d.queries.Load() != 1 || p.queries.Load() != 0 {
		t.Fatal("direct target used a transparent proxy")
	}
}

func TestSearchOrder(t *testing.T) {
	j := Jackett{priority: []string{"rutracker", "rutor", "noname-club"}}
	list := []Indexer{{ID: "a"}, {ID: "b", Test: &RouteTest{At: now(), Issue: "timeout"}}, {ID: "c", Last: "direct"}, {ID: "d"}, {ID: "noname-club"}, {ID: "rutor"}}
	j.schedule(list)
	for index, id := range []string{"rutor", "noname-club", "c", "a", "d", "b"} {
		if list[index].ID != id {
			t.Fatal(list)
		}
	}
}
