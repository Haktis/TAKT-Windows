package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRuAccount(t *testing.T) {
	dir := t.TempDir()
	var operations []string
	browser := &ruBrowser{root: dir, gate: make(chan struct{}, 1)}
	browser.run = func(_ context.Context, action, term, topic string) (ruResponse, error) {
		operations = append(operations, action)
		switch action {
		case "search":
			if term != "%D1%E8%E3%ED%E0%EB+%26+%23" {
				t.Errorf("bad term: %q", term)
			}
			return ruResponse{OK: true, Rows: []ruRow{{Title: "Signal WEB-DL 1080p", Topic: "123", Category: "Фильмы"}, {Title: "Soundtrack 1080p", Topic: "124"}, {Title: "Film 1080p", Topic: "../../"}, {Title: "Movie 1080p", Topic: "890", Category: "Аудиокниги"}}}, nil
		case "file":
			if topic != "123" {
				t.Error("wrong topic", topic)
			}
			return ruResponse{OK: true, Torrent: []byte("d4:infod4:name1:xee")}, nil
		}
		return ruResponse{OK: true}, nil
	}
	if browser.state() != "disconnected" {
		t.Fatal("connected by default")
	}
	if _, err := browser.query(context.Background(), "test"); err != errRuLogin {
		t.Fatal(err)
	}
	if err := browser.account(context.Background(), "connect"); err != nil || browser.state() != "connected" || fmt.Sprint(operations) != "[login verify]" {
		t.Fatal(err, operations)
	}
	c := privateConfig(t)
	app := testApp(t, c)
	app.search.ru = browser
	var id string
	if err := app.search.search(context.Background(), Search{Query: "Сигнал & #"}, defaults(), func(b Batch) error {
		if len(b.Releases) == 0 {
			return nil
		}
		if len(b.Releases) != 1 || b.Releases[0].Checkable {
			t.Error("bad public release")
		}
		id = b.Releases[0].ID
		raw, _ := json.Marshal(b)
		if strings.Contains(string(raw), "ru-web:123") || strings.Contains(string(raw), "tracker.php") {
			t.Error("private link escaped")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	src, err := app.search.lookup(id)
	if err != nil || src.public || src.Download != "ru-web:123" {
		t.Fatal(err)
	}
	if _, err := app.search.check(context.Background(), id, nil); err == nil {
		t.Error("account was made public")
	}
	got, err := app.search.download(context.Background(), src)
	if err != nil || len(got.Torrent) == 0 || got.Magnet != "" || got.Download != "" || got.Hash == "" {
		t.Error("failed to retrieve private metadata", err)
	}
	if err := browser.account(context.Background(), "disconnect"); err != nil || browser.state() != "disconnected" {
		t.Fatal(err)
	}
	if _, err := app.search.download(context.Background(), src); err != errRuLogin {
		t.Error("expired account ticket", err)
	}
}
func TestRuLoginBoundary(t *testing.T) {
	c := privateConfig(t)
	app := testApp(t, c)
	for _, cmd := range []string{`{"action":"web","cookie":"x"}`, `{"action":"connect","root":"/tmp/test"}`, `{"action":"connect"}`} {
		req := httptest.NewRequest("POST", "http://"+c.Listen+"/api/ru-account", strings.NewReader(cmd))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://"+c.Listen)
		rec := httptest.NewRecorder()
		app.routes().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatal(rec.Code)
		}
	}
}
