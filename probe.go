package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type streamInfo struct {
	Type          string `json:"codec_type"`
	Codec         string `json:"codec_name"`
	Channels      int
	Width, Height int
	FPS           string `json:"avg_frame_rate"`
	Ratio         string `json:"display_aspect_ratio"`
	Disposition   struct {
		Default, Forced int
		HearingImpaired int `json:"hearing_impaired"`
		AttachedPic     int `json:"attached_pic"`
	}
	Tags struct{ Language, Title string }
}
type probeInfo struct {
	Streams []streamInfo
	Format  struct{ Duration string }
}

func number(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	if v >= 0 && v < 1e10 {
		return v
	}
	return 0
}
func fraction(s, sep string) float64 {
	a, b, _ := strings.Cut(s, sep)
	if d := number(b); d > 0 {
		return number(a) / d
	}
	return 0
}

// The initial probe and the player use the name as part of track identity.
func streamName(kind, title string, hearingImpaired bool) string {
	if kind == "sub" && hearingImpaired && !strings.Contains(strings.ToUpper(title), "SDH") {
		title = "SDH " + title
	}
	return clean(title, 200)
}

func (p probeInfo) media(id int) *Media {
	m := &Media{FileID: id, Duration: number(p.Format.Duration)}
	counts := map[string]int{}
	for _, s := range p.Streams {
		if s.Type == "video" && m.Width == 0 && s.Disposition.AttachedPic == 0 {
			m.Video = s.Codec
			m.Width = s.Width
			m.Height = s.Height
			m.FPS = fraction(s.FPS, "/")
			m.Aspect = fraction(s.Ratio, ":")
			if m.Aspect == 0 && s.Height > 0 {
				m.Aspect = float64(s.Width) / float64(s.Height)
			}
		}
		if s.Type == "subtitle" {
			s.Type = "sub"
		}
		if !oneOf(s.Type, "sub", "audio") {
			continue
		}
		counts[s.Type]++
		name := streamName(s.Type, s.Tags.Title, s.Disposition.HearingImpaired == 1)
		m.Tracks = append(m.Tracks, Track{ID: counts[s.Type], Kind: s.Type, Origin: "embedded", Codec: s.Codec, Channels: s.Channels,
			Name: name, Lang: s.Tags.Language, Default: s.Disposition.Default == 1, Forced: s.Disposition.Forced == 1})
	}
	return m
}
func (e Engine) inspect(ctx context.Context, hash string, id int) *Media {
	ctx, cancel := context.WithTimeout(ctx, 23*time.Second)
	defer cancel()
	ext := make(chan []Track, 1)
	go func() { ext <- e.external(ctx, hash, id) }()
	data, err := child(ctx, mediaTool("ffprobe"), "-v", "error", "-protocol_whitelist", "http,tcp", "-analyzeduration", "5000000", "-probesize", "12000000",
		"-print_format", "json", "-show_entries", "format=duration:stream=codec_name,codec_type,width,height,channels,avg_frame_rate,display_aspect_ratio:stream_tags=title,language:stream_disposition=default,forced,attached_pic,hearing_impaired", e.playURL(hash, id)).Output()
	var summary probeInfo
	var m *Media
	if err != nil || json.Unmarshal(data, &summary) != nil || len(summary.Streams) == 0 {
		m = &Media{FileID: id, Warning: "Track inspection unavailable. You can still try playback."}
	} else {
		m = summary.media(id)
	}
	m.Tracks = append(m.Tracks, <-ext...)
	return m
}

var cropPattern = regexp.MustCompile(`crop=(\d+):(\d+):(\d+):(\d+)`)

// Only recommend symmetric, modest letterboxing. Do not zoom on fades,
// dark anime scenes, or constantly changing IMAX aspect ratios.
func cropSuggestion(output []byte, width, height int) (string, error) {
	hits := map[string]int{}
	samples := cropPattern.FindAllSubmatch(output, -1)
	for _, match := range samples {
		w, h, x, y := integer(string(match[1])), integer(string(match[2])), integer(string(match[3])), integer(string(match[4]))
		if width-w > 8 || width-w < 0 || x > 4 || y < 6 || h*10 < height*6 || abs(height-h-2*y) > 6 {
			continue
		}
		hits[fmt.Sprintf("%dx%d+%d+%d", w, h, x, y)]++
	}
	for key, n := range hits {
		if n >= 5 && n*5 >= len(samples)*4 {
			return key, nil
		}
	}
	return "", errors.New("No stable letterbox detected")
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func detectBars(ctx context.Context, stream string, pos float64, w, h int) string {
	if w < 2 || h < 2 {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := child(ctx, mediaTool("ffmpeg"), "-nostdin", "-hide_banner", "-protocol_whitelist", "http,tcp", "-threads", "2", "-ss", fmt.Sprint(pos), "-i", stream,
		"-an", "-sn", "-t", "6", "-vf", "fps=3,cropdetect=limit=0.07:round=2:reset=5", "-f", "null", "-")
	var out bytes.Buffer
	cmd.Stderr = &out
	if cmd.Run() != nil {
		return ""
	}
	crop, _ := cropSuggestion(out.Bytes(), w, h)
	return crop
}
