package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Title identifies the work. Episode numbers never form part of a provider ID.
type Title struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	Name         string   `json:"name"`
	Original     string   `json:"original,omitempty"`
	OriginalLang string   `json:"originalLang,omitempty"`
	SearchName   string   `json:"searchName,omitempty"`
	Year         string   `json:"year,omitempty"`
	Poster       string   `json:"poster,omitempty"`
	Backdrop     string   `json:"backdrop,omitempty"`
	Tagline      string   `json:"tagline,omitempty"`
	Overview     string   `json:"overview,omitempty"`
	Runtime      string   `json:"runtime,omitempty"`
	Genres       []string `json:"genres,omitempty"`
	Season       int      `json:"season,omitempty"`
	Episode      int      `json:"episode,omitempty"`
	EpisodeName  string   `json:"episodeName,omitempty"`
	Count        int      `json:"count,omitempty"`
}
type Episode struct {
	Season int    `json:"season"`
	Number int    `json:"number"`
	Name   string `json:"name"`
}
type File struct {
	ID      int    `json:"id"`
	Path    string `json:"path"`
	Length  int64  `json:"length"`
	Season  int    `json:"season,omitempty"`
	Episode int    `json:"episode,omitempty"`
	Extra   bool   `json:"extra,omitempty"`
}
type Track struct {
	Cue        string `json:"cue,omitempty"`
	ID         int    `json:"id"`
	Kind       string `json:"kind"`
	Lang       string `json:"lang,omitempty"`
	Name       string `json:"name,omitempty"`
	Codec      string `json:"codec,omitempty"`
	Channels   int    `json:"channels,omitempty"`
	Origin     string `json:"origin,omitempty"`
	Selected   bool   `json:"selected,omitempty"`
	Default    bool   `json:"default,omitempty"`
	Forced     bool   `json:"forced,omitempty"`
	Attachment string `json:"attachment,omitempty"`
}
type Media struct {
	CuesChecked   bool    `json:"cuesChecked,omitempty"`
	Measured      bool    `json:"measured,omitempty"`
	PictureWidth  int     `json:"pictureWidth,omitempty"`
	PictureHeight int     `json:"pictureHeight,omitempty"`
	Crop          string  `json:"-"`
	FileID        int     `json:"fileId"`
	Duration      float64 `json:"duration,omitempty"`
	Width         int     `json:"width,omitempty"`
	Height        int     `json:"height,omitempty"`
	Aspect        float64 `json:"aspect,omitempty"`
	FPS           float64 `json:"fps,omitempty"`
	Video         string  `json:"video,omitempty"`
	Tracks        []Track `json:"tracks"`
	Warning       string  `json:"warning,omitempty"`
}
type Controls struct {
	Volume     float64 `json:"volume"`
	Compressor string  `json:"compressor"`
	Scale      string  `json:"scale"`
	Zoom       float64 `json:"zoom"`
	Crop       string  `json:"crop,omitempty"`
	SubDelay   float64 `json:"subDelay"`
	SubScale   float64 `json:"subScale"`
	SubPos     float64 `json:"subPos"`
	Restyle    bool    `json:"restyle"`
	AudioDelay float64 `json:"audioDelay"`
}
type Preferences struct {
	Design     string `json:"design"`
	UIMode     string `json:"uiMode"` // Empty until the first interface choice, including pre-mode profiles.
	UIScale    int    `json:"uiScale"`
	Curvature  int    `json:"curvature"`
	Phosphor   string `json:"phosphor,omitempty"`
	Reduced    bool   `json:"reduced"`
	Audio      string `json:"audio"`
	Dub        string `json:"dub"`
	Sub        string `json:"sub"`
	Group      string `json:"group"`
	Resolution string `json:"resolution"`
	Wide       bool   `json:"wide"`
	Packs      bool   `json:"packs"`
	Autoplay   bool   `json:"autoplay"`
	Language   string `json:"language"`
	Compressor string `json:"compressor"`
	Scale      string `json:"scale"`
}

func defaults() Preferences {
	return Preferences{Design: "projector", UIScale: 100, Curvature: 100, Phosphor: "original", Wide: true, Packs: true, Autoplay: true, Language: "en", Scale: "Fit", Compressor: "Off"}
}

type Item struct {
	Key         string   `json:"key"`
	Title       Title    `json:"title"`
	Release     string   `json:"release"`
	File        File     `json:"file"`
	Files       []File   `json:"files,omitempty"`
	Position    float64  `json:"position"`
	Duration    float64  `json:"duration"`
	Finished    bool     `json:"finished"`
	Updated     int64    `json:"updated"`
	Audio       *Track   `json:"audio,omitempty"`
	Sub         *Track   `json:"sub,omitempty"`
	SubOff      bool     `json:"subOff"`
	Edition     *int     `json:"edition,omitempty"`
	Controls    Controls `json:"controls"`
	Attachments []Track  `json:"attachments,omitempty"`
}

// Source is private. The browser only sees a short-lived release handle.
// Torrent metainfo can contain private tracker passkeys.
type Source struct {
	listedHash   bool
	listedSize   int64
	retrieval    *retrieval
	alternatives []Source
	public       bool
	Hash         string
	Magnet       string
	Torrent      []byte
	Name         string
	Download     string `json:"-"`
}
type Session struct {
	SubProvider string         `json:"subProvider,omitempty"`
	Checking    int            `json:"checking,omitempty"`
	Checked     map[int]*Media `json:"checked,omitempty"`
	Sources     bool           `json:"sources,omitempty"`
	ID          string         `json:"id"`
	Revision    uint64         `json:"revision"`
	State       string         `json:"state"`
	Message     string         `json:"message"`
	Title       Title          `json:"title"`
	Release     string         `json:"release,omitempty"`
	Files       []File         `json:"files,omitempty"`
	Selected    int            `json:"selected,omitempty"`
	Probe       *Media         `json:"probe,omitempty"`
	Position    float64        `json:"position"`
	Duration    float64        `json:"duration"`
	Peers       int            `json:"peers,omitempty"`
	EngineSeeds int            `json:"engineSeeds,omitempty"`
	Buffer      *int           `json:"buffer,omitempty"`
	Active      bool           `json:"active"`
	Finished    bool           `json:"finished"`
	History     string         `json:"history,omitempty"`
}
type Open struct {
	Title   Title  `json:"title"`
	Magnet  string `json:"magnet"`
	Release string `json:"release"`
	History string `json:"history"`
	Inspect bool   `json:"inspect"`
	Restart bool   `json:"restart"`
	Next    bool   `json:"next"`
	source  Source
	saved   *Item
	resume  bool
}
type Action struct {
	AudioDelay *float64 `json:"audioDelay,omitempty"`
	SubDelay   *float64 `json:"subDelay,omitempty"`
	Trim       bool     `json:"trim,omitempty"`
	measure    *Media
	ID         string `json:"id"`
	Op         string `json:"op"`
	File       int    `json:"file,omitempty"`
	Audio      *Track `json:"audio,omitempty"`
	Sub        *Track `json:"sub,omitempty"`
	SubOff     bool   `json:"subOff,omitempty"`
}

func token() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
func clean(s string, maxLen int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxLen && len([]rune(s)) > maxLen {
		s = string([]rune(s)[:maxLen])
	}
	return s
}
func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
func fileKey(hash string, f File) string { return fmt.Sprintf("%s.%d", hash, f.ID) }
func sameFile(a, b File) bool {
	return a.ID == b.ID && a.Path == b.Path && a.Length == b.Length
}
func now() int64 { return time.Now().UnixMilli() }
