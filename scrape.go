package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// An explicit check can contact a public tracker only when the source
// itself advertised this exact endpoint. No arbitrary URLs, passkeys,
// redirects, DHT lookups, announces, or third-party hash catalogues.
var publicTrackers = []string{
	"udp://tracker.opentrackr.org:1337/announce",
	"udp://tracker.torrent.eu.org:451/announce",
	"udp://open.stealth.si:80/announce",
	"udp://open.demonii.com:1337/announce",
	"udp://tracker.openbittorrent.com:6969/announce",
	"udp://exodus.desync.com:6969/announce",
}

func advertised(src Source) []string {
	if !src.public {
		return nil
	}
	var trackers []string
	if src.Magnet != "" {
		u, err := url.Parse(src.Magnet)
		if err != nil {
			return nil
		}
		trackers = u.Query()["tr"]
	} else if len(src.Torrent) > 0 {
		trackers = publicAnnounces(src.Torrent)
	}
	var selected []string
	for _, endpoint := range publicTrackers {
		for _, raw := range trackers {
			if raw == endpoint {
				selected = append(selected, endpoint)
				break
			}
		}
	}
	return selected
}

// Read only dictionaries already bounded by the .torrent size limit.
func dictionary(b []byte, visit func(string, []byte) bool) bool {
	if len(b) < 2 || b[0] != 'd' || b[len(b)-1] != 'e' {
		return false
	}
	for i := 1; i < len(b)-1; {
		key, start, ok := bstring(b, i)
		if !ok {
			return false
		}
		end, ok := skipValue(b, start, 0)
		if !ok || end >= len(b) || !visit(string(key), b[start:end]) {
			return false
		}
		i = end
	}
	return true
}
func publicAnnounces(data []byte) []string {
	if _, err := torrentHash(data); err != nil {
		return nil
	}
	var out []string
	ok := dictionary(data, func(key string, value []byte) bool {
		switch key {
		case "info":
			return dictionary(value, func(name string, v []byte) bool {
				return name != "private" || bytes.Equal(v, []byte("i0e"))
			})
		case "announce":
			v, _, ok := bstring(value, 0)
			if !ok || len(v) >= 256 || len(out) >= 120 {
				return false
			}
			out = append(out, string(v))
		case "announce-list":
			if len(value) < 2 || value[0] != 'l' {
				return false
			}
			for i := 1; i < len(value)-1; {
				if value[i] == 'l' || value[i] == 'e' {
					i++
					continue
				}
				v, end, ok := bstring(value, i)
				if !ok || len(v) >= 256 || len(out) >= 120 {
					return false
				}
				out = append(out, string(v))
				i = end
			}
		}
		return true
	})
	if !ok || !plainEndpoints(out) {
		return nil
	}
	return out
}

var noScrape = errors.New("No recent tracker count")

func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, prefix := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"} {
		if netip.MustParsePrefix(prefix).Contains(ip) {
			return false
		}
	}
	return true
}

// Resolve once and connect to the vetted numeric address. Only IPv4 is
// used for this optional sample. Playback remains entirely with TorrServer.
func trackerCounts(ctx context.Context, endpoint string, hashes []string) ([]swarmCount, error) {
	u, err := url.Parse(endpoint)
	if err != nil || !oneOf(endpoint, publicTrackers...) {
		return nil, noScrape
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", u.Hostname())
	if err != nil || len(ips) == 0 {
		return nil, noScrape
	}
	for _, ip := range ips {
		if !publicAddress(ip) {
			return nil, noScrape
		}
	}
	socket, err := (&net.Dialer{}).DialContext(ctx, "udp4", net.JoinHostPort(ips[0].String(), u.Port()))
	if err != nil {
		return nil, noScrape
	}
	defer socket.Close()
	stop := context.AfterFunc(ctx, func() { socket.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		socket.SetDeadline(deadline)
	}
	return udpScrapeMany(socket, hashes)
}

// BEP 15. Two datagrams, connect (0) then scrape (2). The tracker
// returns seeders, completed downloads and leechers, in that order.
func udpScrapeMany(conn io.ReadWriter, hashes []string) ([]swarmCount, error) {
	if len(hashes) == 0 || len(hashes) > maxScrape {
		return nil, noScrape
	}
	raw := make([]byte, 0, len(hashes)*20)
	for _, hash := range hashes {
		b, err := hex.DecodeString(hash)
		if err != nil || len(b) != 20 {
			return nil, noScrape
		}
		raw = append(raw, b...)
	}
	exchange := func(id uint64, action uint32, payload []byte, minLen int) ([]byte, error) {
		b := make([]byte, 16+len(payload))
		binary.BigEndian.PutUint64(b, id)
		binary.BigEndian.PutUint32(b[8:], action)
		rand.Read(b[12:16])
		copy(b[16:], payload)
		if n, e := conn.Write(b); e != nil || n != len(b) {
			return nil, noScrape
		}
		reply := make([]byte, 8+12*maxScrape)
		n, e := conn.Read(reply)
		if e != nil || n < minLen || binary.BigEndian.Uint32(reply) != action || !bytes.Equal(reply[4:8], b[12:16]) {
			return nil, noScrape
		}
		return reply[8:n], nil
	}
	token, err := exchange(0x41727101980, 0, nil, 16)
	if err != nil {
		return nil, err
	}
	stats, err := exchange(binary.BigEndian.Uint64(token), 2, raw, 8+12*len(hashes))
	if err != nil {
		return nil, err
	}
	out := make([]swarmCount, len(hashes))
	for i := range out {
		b := stats[12*i:]
		out[i] = swarmCount{int(int32(binary.BigEndian.Uint32(b))), int(int32(binary.BigEndian.Uint32(b[8:])))}
		if out[i].Seeds < 0 || out[i].Leechers < 0 {
			return nil, noScrape
		}
	}
	return out, nil
}

func udpScrape(conn io.ReadWriter, hash string) (int, error) {
	counts, err := udpScrapeMany(conn, []string{hash})
	if err != nil {
		return 0, err
	}
	return counts[0].Seeds, nil
}

func trackerCount(ctx context.Context, endpoint, hash string) (int, error) {
	counts, err := trackerCounts(ctx, endpoint, []string{hash})
	if err != nil {
		return 0, err
	}
	return counts[0].Seeds, nil
}

func (j *Jackett) check(ctx context.Context, id string, probe func(context.Context, string, string) (int, error)) (*Evidence, error) {
	src, err := j.lookup(id)
	if err != nil {
		return nil, err
	}
	if !src.public {
		return nil, errors.New("Live checks require a public indexer")
	}
	j.mu.Lock()
	if j.checking {
		j.mu.Unlock()
		return nil, errors.New("Another check is in progress")
	}
	j.checking = true
	title := j.handles[id].title
	j.mu.Unlock()
	defer func() { j.mu.Lock(); j.checking = false; j.mu.Unlock() }()
	if _, v := j.sourceEvidence(src, title); v != nil && v.Scraped > 0 {
		return v, nil
	}

	// Query only the chosen public source. No private fallback is allowed.
	if src.Magnet == "" && len(src.Torrent) == 0 {
		req, cancel := context.WithTimeout(ctx, 6*time.Second)
		src, err = j.retrieve(req, src)
		cancel()
		if err != nil {
			return nil, err
		}
		j.resolved(id, src)
	}
	if src.Hash == "" {
		return nil, noScrape
	}
	candidates := advertised(src)
	var seeds *int
	result := "unsupported"
	for _, endpoint := range candidates[:min(2, len(candidates))] {
		sample, cancel := context.WithTimeout(ctx, 1700*time.Millisecond)
		n, err := probe(sample, endpoint, src.Hash)
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		result = "unavailable"
		if err == nil {
			result = "count"
			seeds = &n
			break
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	j.mu.Lock()
	v := &j.observationLocked(src.Hash).recent
	v.Scraped = now()
	v.Result = result
	v.Seeds = seeds
	v.Leechers = nil
	if len(src.Torrent) > 0 {
		// Metadata retrieval says nothing about reachability of old peers.
		if now()-v.Seen > 120000 {
			v.Peers = 0
			v.EngineSeeds = 0
		}
		v.Metadata = true
		if v.Peers == 0 {
			v.Seen = now()
		}
	}
	j.mu.Unlock()
	_, ev := j.sourceEvidence(src, title)
	return ev, nil
}

func (a *App) checkSwarm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if !readBody(w, r, &req) {
		return
	}
	if state, _ := a.snapshot(); !oneOf(state.State, "idle", "ended", "failed") {
		bad(w, errors.New("Wait until playback stops"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	v, err := a.search.check(ctx, strings.TrimSpace(req.ID), trackerCount)
	reply(w, v, err)
}
