package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// Ask the decoder for actual subtitle frames. A stream tag can be present
// even when there are no cues or the codec is unsupported. Sparse forced
// subtitles may legitimately have no events in the opening 45 seconds.
func decodeCues(ctx context.Context, stream string) map[int]string {
	if ctx.Err() != nil {
		return nil
	}
	cmd := child(ctx, mediaTool("ffprobe"), "-v", "error", "-protocol_whitelist", "http,tcp",
		"-select_streams", "s", "-read_intervals", "0%45", "-show_packets", "-show_frames",
		"-show_entries", "stream=index:packet=stream_index,pts_time:subtitle=num_rects,pts_time", "-of", "json", stream)
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	return cueList(raw)
}

func cueList(raw []byte) map[int]string {
	var probe struct {
		Streams []struct{ Index int }
		Events  []struct {
			Type   string
			Stream int    `json:"stream_index"`
			PTS    string `json:"pts_time"`
			Rows   int    `json:"num_rects"`
		} `json:"packets_and_frames"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return nil
	}
	out := map[int]string{}
	tracks := map[int]int{}
	for i, stream := range probe.Streams {
		tracks[stream.Index] = i + 1
		out[i+1] = "No cues in first 45 s"
	}
	// ffprobe emits the global stream index on the packet immediately
	// preceding a decoded subtitle. Match timestamps as well. If a
	// decoder delays output, leave ambiguous events unconfirmed.
	packet, pts := 0, ""
	seen := map[int]bool{}
	for _, v := range probe.Events {
		if v.Type == "packet" {
			packet, pts = tracks[v.Stream], v.PTS
			continue
		}
		if packet > 0 && !seen[packet] && v.Type == "subtitle" && v.Rows > 0 && pts == v.PTS && pts != "" && pts != "N/A" {
			seconds := int(number(pts))
			out[packet] = fmt.Sprintf("Decoded · %02d:%02d", seconds/60, seconds%60)
			seen[packet] = true
		}
		packet = 0
	}
	return out
}

func (e Engine) checkCues(ctx context.Context, hash string, prev *Media) *Media {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	next := *prev
	next.Tracks = slices.Clone(prev.Tracks)
	next.CuesChecked = true
	var embedded map[int]string
	if slices.ContainsFunc(next.Tracks, func(t Track) bool { return t.Kind == "sub" && t.Origin == "embedded" }) {
		embedded = decodeCues(ctx, e.playURL(hash, prev.FileID))
	}
	for i, t := range next.Tracks {
		if t.Kind != "sub" || t.Origin == "import" {
			continue
		}
		msg := embedded[t.ID]
		if t.Origin == "sidecar" {
			msg = decodeCues(ctx, e.subURL(hash, prev.FileID, t.ID))[1]
		}
		next.Tracks[i].Cue = first(msg, "Could not verify cues")
	}
	return &next
}
