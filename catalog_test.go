package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(value string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(value)), Header: http.Header{}}
}
func TestProviderRequests(t *testing.T) {
	c := privateConfig(t)
	c.Catalog = "auto"
	old := remoteHTTP
	t.Cleanup(func() { remoteHTTP = old })
	remoteHTTP = &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "https" {
			t.Error("expected HTTPS")
		}
		q := req.URL.Query()
		switch req.URL.Host {
		case "v3-cinemeta.strem.io":
			if strings.Contains(req.URL.Path, "/series/") {
				return response(`{"metas":[{"id":"tt1234567","type":"series","name":"Signal","country":"Japan","releaseInfo":"2024–"}]}`), nil
			}
			return response(`{"metas":[{"id":"tt2234567","type":"movie","name":"Signal","releaseInfo":"2023"},{"id":"untrusted","name":"Skip"}]}`), nil
		case "api.themoviedb.org":
			if req.Header.Get("Authorization") != "Bearer test.catalog.value" || q.Get("language") != "ru-RU" {
				t.Error("wrong TMDB headers")
			}
			switch req.URL.Path {
			case "/3/search/multi":
				if q.Get("query") != "Сигнал" {
					t.Error("lost Cyrillic search")
				}
				return response(`{"results":[{"media_type":"person","id":11},{"media_type":"tv","id":9,"name":"Сигнал","original_name":"Signal","original_language":"ja","first_air_date":"2025-01-03"}]}`), nil
			case "/3/tv/9":
				return response(`{"id":9,"name":"Сигнал","seasons":[{"season_number":1}]}`), nil
			case "/3/tv/9/season/1":
				return response(`{"episodes":[{"name":"South","episode_number":3}]}`), nil
			}
		case "api.opensubtitles.com":
			if req.Header.Get("Api-Key") != c.SubKey || req.Header.Get("Authorization") != "Bearer user-token" {
				t.Error("wrong subtitle authentication")
			}
			if req.URL.Path == "/api/v1/subtitles" {
				if q.Get("parent_tmdb_id") != "9" || q.Get("season_number") != "1" || q.Get("episode_number") != "3" || q.Get("languages") != "ru" {
					t.Error("incorrect episode search")
				}
				return response(`{"data":[{"attributes":{"language":"ru","release":"Signal","fps":23.976,"files":[{"file_id":17,"file_name":"South.srt"}]}}]}`), nil
			}
			body, _ := io.ReadAll(req.Body)
			if req.Method != "POST" || string(body) != `{"file_id":17}` {
				t.Error("invalid download request")
			}
			return response(`{"link":"https://download.opensubtitles.com/sub/17","file_name":"South.srt"}`), nil
		case "download.opensubtitles.com":
			if req.Header.Get("Api-Key") != "" || req.Header.Get("Authorization") != "" {
				t.Error("credentials leaked to file host")
			}
			return response(srtSample), nil
		}
		t.Errorf("unknown API request to %s", req.URL.Host)
		return response("{}"), nil
	})}
	ctx := t.Context()
	rows, err := c.catalog(ctx, "movie", "Signal", "en", 1)
	if err != nil || len(rows) != 2 || rows[0].Year != "2023" || rows[1].Year != "2024" {
		t.Fatal(rows, err)
	}
	c.TMDBKey = "test.catalog.value"
	rows, err = c.catalog(ctx, "movie", "Сигнал", "ru", 1)
	if err != nil || len(rows) != 1 || rows[0].OriginalLang != "ja" || rows[0].Original != "Signal" || rows[0].Kind != "series" {
		t.Fatal(rows, err)
	}
	d, err := c.detail(ctx, rows[0].ID, rows[0].Kind, "ru", 1)
	if err != nil || len(d.Episodes) != 1 || d.Episodes[0].Name != "South" {
		t.Fatal(d, err)
	}
	d.Title.Season, d.Title.Episode = 1, 3
	c.Subtitles = "opensubtitles"
	if _, err = c.findSub(ctx, d.Title, "ru"); err == nil {
		t.Fatal("missing key unreported")
	}
	c.SubKey, c.SubToken = "test-key", "user-token"
	subs, err := c.findSub(ctx, d.Title, "ru")
	if err != nil || len(subs) != 1 || subs[0].FPS != 23.976 {
		t.Fatal(subs, err)
	}
	track, err := c.onlineSub(ctx, subs[0])
	if err != nil || track.Name != "South.srt" || track.Origin != "import" || track.Lang != "ru" {
		t.Fatal(track, err)
	}
}

func TestPublicSubtitleOffers(t *testing.T) {
	c := privateConfig(t)
	c.Catalog = "cinemeta"
	a := testApp(t, c)
	original := remoteHTTP
	t.Cleanup(func() { remoteHTTP = original })
	const link = "https://subs5.strem.io/en/download/subencoding-stremio-utf8/src-api/file/12345"
	remoteHTTP = &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "" || req.Header.Get("Api-Key") != "" {
			t.Error("private key sent to public service")
		}
		switch req.URL.String() {
		case "https://opensubtitles-v3.strem.io/subtitles/series/tt1234567:2:7.json":
			return response(`{"subtitles":[
              {"lang":"rus","subtitleFileName":"Live.ru.srt","fpsMilli":23976,"url":"` + link + `","season":2,"episode":7},
              {"lang":"rus","url":"https://external.invalid/subtitle"},
              {"lang":"eng","url":"https://subs5.strem.io/en/download/subencoding-stremio-utf8/src-api/file/11"},
              {"lang":"rus","url":"https://subs5.strem.io/en/download/subencoding-stremio-utf8/src-api/file/13","season":2,"episode":3}]}`), nil
		case link:
			return response(srtSample), nil
		}
		t.Errorf("wrong subtitle endpoint: %s", req.URL.Host)
		return response("{}"), nil
	})}
	v := Title{Kind: "series", Name: "Signal", ID: "tt1234567", Season: 2, Episode: 7}
	rows, err := c.findSub(t.Context(), v, "ru")
	if err != nil || len(rows) != 1 || rows[0].FPS != 23.976 {
		t.Fatal(rows, err)
	}
	rows = a.issueOffers(rows)
	raw, _ := json.Marshal(rows)
	if strings.Contains(string(raw), "https://") || rows[0].Ticket == "" {
		t.Error("unexpected public match")
	}
	if _, ok := a.lookupOffer("made-up"); ok {
		t.Error("invalid ticket accepted")
	}
	match, ok := a.lookupOffer(rows[0].Ticket)
	if !ok {
		t.Fatal("missing ticket")
	}
	result, err := c.onlineSub(t.Context(), match)
	if err != nil || result.Codec != "srt" || result.Lang != "rus" {
		t.Fatal(result, err)
	}
	again, err := c.importSub(strings.NewReader(strings.ReplaceAll(srtSample, "\r\n", "\n")), "copy.ru.srt", "")
	if err != nil || again.Attachment != result.Attachment {
		t.Error("duplicate import", err)
	}
}

func TestCinemetaTitleOrder(t *testing.T) {
	// Movie and series searches complete independently. Relevance, not
	// which HTTP response wins the race, determines the first selection.
	for _, firstKind := range []string{"movie", "series"} {
		t.Run(firstKind, func(t *testing.T) {
			firstDone := make(chan struct{})
			c := Config{Catalog: "cinemeta", catalogClient: &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
				kind := "movie"
				if strings.Contains(req.URL.Path, "/series/") {
					kind = "series"
				}
				if kind == firstKind {
					close(firstDone)
				} else {
					<-firstDone
				}
				if kind == "series" {
					return response(`{"metas":[
						{"type":"series","id":"tt0397306","name":"American Dad!","releaseInfo":"2005"},
						{"type":"series","id":"tt19846338","name":"iD Mobile Sponsors Family Guy and American Dad TV Idents"},
						{"type":"series","id":"tt5352106","name":"Jill and Dad's America"}
					]}`), nil
				}
				return response(`{"metas":[{"type":"movie","id":"tt2386668","name":"High on the Hog","releaseInfo":"2019"}]}`), nil
			})}}
			got, err := c.catalog(t.Context(), "movie", "American dad", "en", 1)
			if err != nil || len(got) != 4 {
				t.Fatalf("catalog: %d titles, %v", len(got), err)
			}
			if got[0].ID != "tt0397306" || got[1].ID != "tt19846338" || got[3].ID != "tt2386668" {
				t.Fatalf("unexpected order: %s, %s, %s, %s", got[0].Name, got[1].Name, got[2].Name, got[3].Name)
			}
		})
	}
}

func TestTMDBTitleOrder(t *testing.T) {
	c := Config{Catalog: "tmdb", TMDBKey: "demo", catalogClient: &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		return response(`{"results":[
			{"id":1,"media_type":"movie","title":"Сигнал: Сезон ноль","original_title":"Signal: Season Zero"},
			{"id":2,"media_type":"tv","name":"Сигнал","original_name":"Signal","first_air_date":"2022-01-02"},
			{"id":3,"media_type":"movie","title":"Сигнал","original_title":"Signal","release_date":"1990-01-02"}
		]}`), nil
	})}}
	for q, id := range map[string]string{"Signal": "tmdb-tv-2", "сИгНаЛ": "tmdb-tv-2", "Сигнал (1990)": "tmdb-movie-3", "": "tmdb-movie-1"} {
		got, err := c.catalog(t.Context(), "movie", q, "ru", 1)
		if err != nil || len(got) != 3 || got[0].ID != id {
			t.Errorf("%q: got %v, %v", q, got, err)
		}
	}
}

func TestCatalogRelevance(t *testing.T) {
	for _, tc := range []struct {
		query         string
		first, second Title
	}{
		{"American Da", Title{Name: "American Dad!"}, Title{Name: "American Daughter"}},
		{" The Office (2001) ", Title{Name: "The Office", Year: "2001"}, Title{Name: "The Office", Year: "2005"}},
		{"Blade Runner 2049", Title{Name: "Blade Runner 2049", Year: "2017"}, Title{Name: "Blade Runner", Year: "2049"}},
		{"2001", Title{Name: "2001: A Space Odyssey"}, Title{Name: "Other", Year: "2001"}},
		{"Alien", Title{Name: "Alien: Covenant"}, Title{Name: "Aliens"}},
		{"Game of Thrones", Title{Name: "Making Game of Thrones"}, Title{Name: "The Game of Life"}},
		{"Office", Title{Name: "The Office"}, Title{Name: "Office Space"}},
		{"Spider Man", Title{Name: "Spider-Man"}, Title{Name: "Spider-Man: The Animated Series"}},
		{"SWAT", Title{Name: "S.W.A.T."}, Title{Name: "SWAT Team"}},
		{"все  еще", Title{Name: "Всё ещё!"}, Title{Name: "Всё ещё здесь"}},
		{"Signal", Title{Name: "Сигнал", Original: "Signal"}, Title{Name: "Signal: The Short"}},
		{"Американский папаша", Title{Name: "Американский папаша!"}, Title{Name: "High on the Hog", SearchName: "Американский папаша"}},
	} {
		t.Run(tc.query, func(t *testing.T) {
			rows := []Title{tc.second, tc.first}
			rankCatalog(rows, tc.query)
			if rows[0].Name != tc.first.Name || rows[0].Year != tc.first.Year {
				t.Errorf("%q (%s) ranked ahead of %q (%s)", rows[0].Name, rows[0].Year, tc.first.Name, tc.first.Year)
			}
		})
	}
}

func TestCatalogStableFallback(t *testing.T) {
	for _, q := range []string{"", "!?!", "Сигнал", "signal"} {
		rows := []Title{
			{ID: "first", Name: "Signal", Year: "2005", SearchName: "Сигнал"},
			{ID: "second", Name: "Signal", Year: "2001"},
			{ID: "third", Name: "Signal", Year: "2022"},
		}
		rankCatalog(rows, q)
		if rows[0].ID != "first" || rows[1].ID != "second" || rows[2].ID != "third" {
			t.Errorf("%q shuffled equally relevant records", q)
		}
	}
}

func TestProjectionArtwork(t *testing.T) {
	meta := tmdbMeta{ID: 8, Title: "Signal", Backdrop: "/A_b-01.jpg", Tagline: "An echo"}
	title := meta.title("movie")
	if title.Tagline != meta.Tagline || posterURL("backdrop:"+title.Backdrop) != "https://image.tmdb.org/t/p/w780/A_b-01.jpg" {
		t.Fatal("missing TMDB frame or tagline")
	}
	title = (cinemaMeta{ID: "tt1234567", Type: "series", Name: "Signal"}).title()
	if title.Tagline != "" || posterURL("backdrop:"+title.Backdrop) != "https://images.metahub.space/background/medium/tt1234567/img" {
		t.Fatal("incorrect Cinemeta frame")
	}
	for _, id := range []string{"backdrop:../a.png", "backdrop://elsewhere.test/1.jpg", "backdrop:tt1234567?url=x", "backdrop:/a.png/.."} {
		if posterURL(id) != "" {
			t.Errorf("accepted invalid backdrop %q", id)
		}
	}
}

func TestCinemetaTagline(t *testing.T) {
	hits := 0
	c := Config{Catalog: "cinemeta", catalogClient: &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		hits++
		switch req.URL.String() {
		case cinemaURL + "/meta/movie/tt0123456.json":
			return response(`{"meta":{"id":"tt0123456","name":"Signal","type":"movie","moviedb_id":"1234"}}`), nil
		case "https://www.themoviedb.org/movie/1234":
			return response(`<h3>Different heading</h3><h3 class="tagline" dir="auto">Signal &amp; <em>noise</em>.</h3>`), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})}}
	d, err := c.detail(t.Context(), "tt0123456", "movie", "en", 1)
	if err != nil || d.TMDB != "1234" || hits != 1 {
		t.Fatal(d, err)
	}
	if got := c.tagline(t.Context(), d.TMDB, "movie", "en"); got != "Signal & noise." {
		t.Fatal(got)
	}
	c.tagline(t.Context(), "../../1234", "movie", "en")
	c.Catalog = "off"
	c.tagline(t.Context(), d.TMDB, "movie", "en")
	if hits != 2 {
		t.Fatal("tagline bypassed catalogue gate")
	}
}
