package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Config struct {
	Proxy           string   `json:"proxy"`
	ProxyJackett    string   `json:"proxyJackett"`
	ProxyJackettKey string   `json:"proxyJackettKey"`
	PersonalRouting bool     `json:"personalRouting"`
	SearchFirst     []string `json:"searchFirst"`
	SubtitleRoute   string   `json:"subtitleRoute"`
	catalogClient   *http.Client
	subtitleClient  *http.Client
	Listen          string `json:"listen"`
	TorrServer      string `json:"torrServer"`
	Jackett         string `json:"jackett"`
	JackettKey      string `json:"jackettKey"`
	TMDBKey         string `json:"tmdbKey"`
	Subtitles       string `json:"subtitles"`
	SubKey          string `json:"openSubtitlesKey"`
	SubToken        string `json:"openSubtitlesToken"`
	MPV             string `json:"mpv"`
	Catalog         string `json:"catalog"`
	CacheGiB        int    `json:"cacheGiB"`
	Data            string `json:"-"`
	Runtime         string `json:"-"`
	Path            string `json:"-"`
	headless        bool
	themeDir        string
	portable        *portableSettings
}

func (c Config) provider() string {
	if c.Catalog == "auto" {
		if c.TMDBKey != "" {
			return "tmdb"
		}
		return "cinemeta"
	}
	return c.Catalog
}
func localAddress(addr string) bool {
	host, p, err := net.SplitHostPort(addr)
	port, pe := strconv.Atoi(p)
	return err == nil && net.ParseIP(host).IsLoopback() && pe == nil && port > 0 && port <= 65535
}
func validBase(base string) bool {
	u, err := url.Parse(base)
	return err == nil && u.Scheme == "http" && localAddress(u.Host) && u.User == nil && base == "http://"+u.Host
}

var localHTTP = &http.Client{
	Transport:     &http.Transport{DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext, IdleConnTimeout: 60 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Timeout:       45 * time.Second,
}
var remoteHTTP = &http.Client{Timeout: 14 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	from := via[0].URL.Host
	catalogCDN := from == "v3-cinemeta.strem.io" && r.URL.Host == "cinemeta-catalogs.strem.io"
	posterCDN := from == "images.metahub.space" && r.URL.Host == "live.metahub.space"
	if len(via) > 4 || r.URL.Scheme != "https" || (r.URL.Host != from && !catalogCDN && !posterCDN) {
		return http.ErrUseLastResponse
	}
	return nil
}}

// Only external providers use this transport. Environment proxy variables
// cannot override an explicit route or affect Jackett and TorrServer RPCs.
func providerClient(proxy *url.URL) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if proxy != nil {
		transport.Proxy = http.ProxyURL(proxy)
	}
	return &http.Client{Transport: transport, Timeout: remoteHTTP.Timeout, CheckRedirect: remoteHTTP.CheckRedirect}
}
func (c Config) catalogueHTTP() *http.Client {
	if c.catalogClient != nil {
		return c.catalogClient
	}
	return remoteHTTP
}
func (c Config) subtitlesHTTP() *http.Client {
	if c.subtitleClient != nil {
		return c.subtitleClient
	}
	return remoteHTTP
}

func limited(r io.Reader, n int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, n+1))
	if int64(len(b)) > n {
		return nil, errors.New("Response too large")
	}
	return b, err
}

var unreachable = errors.New("Service unreachable or timed out")

type serviceStatus int

func (s serviceStatus) Error() string { return fmt.Sprintf("Service returned HTTP %d", int(s)) }

func fetchJSON(client *http.Client, req *http.Request, dst any) error {
	resp, err := client.Do(req)
	if err != nil {
		return unreachable
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return serviceStatus(resp.StatusCode)
	}
	if dst == nil {
		return nil
	}
	b, err := limited(resp.Body, 12<<20)
	if err != nil {
		return err
	}
	if json.Unmarshal(b, dst) != nil {
		return errors.New("Unexpected response from service")
	}
	return nil
}
