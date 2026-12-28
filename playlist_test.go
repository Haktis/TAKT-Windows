package main

import (
	"strings"
	"testing"
)

func videos(names ...string) []File {
	var files []File
	for i, name := range names {
		files = append(files, File{ID: i + 1, Path: name, Length: int64(i+1) * 1_000_000})
	}
	return playlist(files)
}

func TestPlaylist(t *testing.T) {
	for _, tt := range []struct {
		path            string
		season, episode int
		extra           bool
	}{
		{"Season 2/Signal - 003v2 [1080p].mkv", 2, 3, false},
		{"Сезон 3\\Серия 12.mkv", 3, 12, false},
		{"Signal - S02.E04 [h264].mkv", 2, 4, false},
		{"Signal.1x12.mkv", 1, 12, false},
		{"[Lab] 86 - 07 (BD 1920x1080).mkv", 0, 7, false},
		{"Signal - 1111.mkv", 0, 1111, false},
		{"[1080p] Signal [05].mkv", 0, 5, false},
		{"2025 - Signal (1920x1080).mkv", 0, 0, false},
		{"Signal S01E01-E02.mp4", 0, 0, false},
		{"Signal.S00E02.mkv", 0, 2, true},
		{"Sample/Signal.720p.avi", 0, 0, true},
		{"Signal/NCOP02.mkv", 0, 0, true},
		{"Signal.E10.2160p.mp4", 0, 10, false},
	} {
		f := videos(tt.path)[0]
		if f.Season != tt.season || f.Episode != tt.episode || f.Extra != tt.extra || strings.Contains(f.Path, `\`) {
			t.Errorf("wrong file metadata for %s: %+v", tt.path, f)
		}
	}
	files := videos("03.mkv", "README.txt", "01.mkv", "Sample.mp4", "02.mkv", "02.ru.srt")
	if len(files) != 4 || files[0].ID != 3 || files[1].ID != 5 || files[2].ID != 1 || !files[3].Extra {
		t.Fatal("order", files)
	}
	if f, ok := adjacent(files, files[0], 1); !ok || f.ID != 5 {
		t.Fatal("wrong next file", f)
	}
	if _, ok := adjacent(files, files[2], 1); ok {
		t.Fatal("autoplayed a sample")
	}
	for _, bad := range [][]File{videos("01.mkv", "03.mkv"), videos("01.mkv", "02.mkv", "02v2.mkv"), videos("S01E01.mkv", "S02E02.mkv")} {
		if _, ok := adjacent(bad, bad[0], 1); ok {
			t.Error("autoplay crossed ambiguity", bad)
		}
	}
}

func TestChooseAndResume(t *testing.T) {
	pack := videos("S01E03.mkv", "S01E01.mkv", "S01E02.mkv", "sample.mkv")
	cut := videos("Signal.mkv", "Extended.mkv", "trailer.mkv")
	series := Title{Kind: "series", Season: 1, Episode: 2}
	for _, tt := range []struct {
		files []File
		title Title
		want  int
	}{
		{pack, series, 3},
		{pack, Title{}, 0},
		{pack, Title{Kind: "series", Season: 2, Episode: 1}, 0},
		{videos("S01E02.mkv", "S01E02.remux.mkv"), series, 0},
		{videos("02.mkv"), Title{Kind: "series", Season: 2, Episode: 2}, 0},
		{videos("E02.mkv"), series, 1},
		{cut, Title{Kind: "movie"}, 0},
		{videos("S01E01.mkv"), Title{Kind: "movie"}, 0},
		{videos("sample.mkv", "feature.mkv", "bonus.mp4"), Title{Kind: "movie"}, 2},
	} {
		got, reason, err := choose(tt.files, tt.title, nil)
		if err != nil || got != tt.want || got == 0 && reason == "" {
			t.Errorf("%v for %+v returned %d (%s, %v)", tt.files, tt.title, got, reason, err)
		}
	}
	if _, _, err := choose(nil, series, nil); err == nil {
		t.Error("no video")
	}
	saved := Item{File: cut[1]}
	if id, _, err := choose(cut, Title{}, &saved); err != nil || id != saved.File.ID {
		t.Error("lost cut")
	}
	saved.File.Length++
	if id, _, err := choose(cut, Title{}, &saved); err == nil || id != 0 {
		t.Error("wrong resume")
	}
	named := fileTitle(Title{Kind: "series", Name: "Signal", Episode: 2, Season: 1, EpisodeName: "North", Count: 6}, pack[2], exampleHash)
	if named.Episode != 3 || named.EpisodeName != "" || named.Count != 6 {
		t.Error("episode label leaked", named)
	}
	a, b := fileTitle(Title{}, cut[0], exampleHash), fileTitle(Title{}, cut[1], exampleHash)
	if a.ID != b.ID || a.Kind != "local" || a.Name == b.Name || fileKey(exampleHash, cut[0]) == fileKey(exampleHash, cut[1]) {
		t.Fatal("lost file identity")
	}
}

func TestTrackChoice(t *testing.T) {
	tracks := []Track{
		{Kind: "audio", Origin: "embedded", ID: 1, Lang: "rus", Name: "Studio", Default: true},
		{Kind: "audio", Origin: "embedded", ID: 2, Lang: "ja", Name: "Original"},
		{Kind: "audio", Origin: "embedded", ID: 3, Lang: "rus", Name: "Second Studio"},
		{Kind: "sub", Origin: "embedded", ID: 1, Lang: "rus", Forced: true},
		{Kind: "sub", Origin: "embedded", ID: 2, Lang: "ru"},
		{Kind: "sub", Origin: "import", ID: 4, Lang: "ru", Attachment: "side.srt"},
	}
	p := Preferences{Audio: "jpn", Dub: "Second", Sub: "rus"}
	if n := pickTrack(tracks, "audio", nil, p); n != 3 {
		t.Error("dub", n)
	}
	if n := pickTrack(tracks, "audio", &Track{ID: 1, Kind: "audio", Lang: "jpn", Name: "Original"}, p); n != 2 {
		t.Error("moved track", n)
	}
	if n := pickTrack(tracks, "sub", nil, p); n != 2 {
		t.Error("forced sub", n)
	}
	if n := pickTrack(tracks, "sub", &Track{ID: 2, Attachment: "side.srt"}, p); n != 4 {
		t.Error("external", n)
	}
	if n := pickTrack(tracks, "audio", nil, defaults()); n != 0 {
		t.Error("unexpected override", n)
	}
}

func TestSameLanguageSubtitleChoice(t *testing.T) {
	// ffprobe and mpv spell the accessibility flag differently. The title
	// used for matching must survive the handoff even if the file has none.
	var probe probeInfo
	for i := 0; i < 3; i++ {
		s := streamInfo{Type: "subtitle", Codec: "subrip"}
		s.Tags.Language = "eng"
		probe.Streams = append(probe.Streams, s)
	}
	probe.Streams[0].Disposition.Default = 1
	probe.Streams[1].Disposition.Forced = 1
	probe.Streams[2].Disposition.HearingImpaired = 1
	menu := probe.media(1).Tracks
	player := parseTracks([]byte(`[
		{"id":1,"type":"sub","lang":"eng","default":true},
		{"id":2,"type":"sub","lang":"eng","forced":true},
		{"id":3,"type":"sub","lang":"eng","hearing-impaired":true}
	]`), nil)
	for i := range menu {
		if got := pickTrack(player, "sub", &menu[i], Preferences{}); got != i+1 {
			t.Errorf("selected %d (%q), mpv got %d", i+1, menu[i].Name, got)
		}
	}
	if menu[2].Name != "SDH" || player[2].Name != "SDH" {
		t.Errorf("missing accessibility label in menu %q or player %q", menu[2].Name, player[2].Name)
	}
	probe.Streams[2].Tags.Title = "English SDH"
	if got := probe.media(1).Tracks[2].Name; got != "English SDH" {
		t.Errorf("duplicated label %q", got)
	}
}

func TestPictureAndCueEvidence(t *testing.T) {
	cover := streamInfo{Type: "video", Width: 200, Height: 300}
	cover.Disposition.AttachedPic = 1
	m := (probeInfo{Streams: []streamInfo{cover, {Type: "video", Width: 1920, Height: 1080, Ratio: "16:9", FPS: "24000/1001"}, {Type: "audio"}, {Type: "subtitle", Codec: "ass"}}}).media(7)
	if m.Width != 1920 || m.FPS < 23.975 || m.FPS > 23.977 || len(m.Tracks) != 2 || m.Tracks[1].Kind != "sub" || m.Tracks[1].ID != 1 {
		t.Fatalf("probe %+v", m)
	}
	bars := strings.Repeat("crop=1920:804:0:138\n", 8)
	full := strings.Repeat("crop=1920:1080:0:0\n", 2)
	crop, err := cropSuggestion([]byte(bars+full), 1920, 1080)
	if err != nil || crop != "1920x804+0+138" {
		t.Fatal(crop, err)
	}
	describeCrop(crop, m)
	if m.PictureHeight != 804 {
		t.Error("bad dimensions")
	}
	for _, no := range []string{bars + full + full, "crop=1920:804:0:138", strings.Repeat("crop=1920:804:0:94 ", 8), strings.Repeat("crop=800:600:540:240 ", 12)} {
		if _, err := cropSuggestion([]byte(no), 1920, 1080); err == nil {
			t.Error("unsafe crop")
		}
	}
	cues := cueList([]byte(`{"streams":[{"index":3},{"index":7}],"packets_and_frames":[{"type":"packet","stream_index":3,"pts_time":"1.0"},{"type":"subtitle","pts_time":"1.0","num_rects":0},{"type":"packet","stream_index":7,"pts_time":"8.0"},{"type":"subtitle","pts_time":"8.0","num_rects":1}]}`))
	if !strings.HasPrefix(cues[1], "No cues") || cues[2] != "Decoded · 00:08" {
		t.Fatal("decoded cues", cues)
	}
}

func TestPlayerState(t *testing.T) {
	for _, tt := range []struct {
		o     observation
		state string
	}{
		{observation{}, "buffering"},
		{observation{initialized: true, paused: true, waiting: true}, "paused"},
		{observation{initialized: true, restarted: true, seeking: true}, "buffering"},
		{observation{initialized: true, restarted: true}, "playing"},
	} {
		if got, _ := tt.o.state(); got != tt.state {
			t.Error("reported", got, "expected", tt.state)
		}
	}
	if !endedCleanly("eof", 599, 600) || endedCleanly("eof", 210, 600) || endedCleanly("stop", 600, 600) || endedCleanly("eof", 0, 0) {
		t.Error("unexpected end-of-file behavior")
	}
}
