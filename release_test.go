package main

import (
	"slices"
	"testing"
)

func TestReleaseTracks(t *testing.T) {
	for _, v := range []struct {
		name, orig string
		audio      []AudioHint
		subs       []SubHint
	}{
		{"Film.2026.1080p.WEB-DL | JPN Original | RUS Subs ASS", "ja",
			[]AudioHint{{Lang: "JPN", Kind: "Original"}}, []SubHint{{Lang: "RUS", Format: "ASS"}}},
		{"Signal [2025] | D, P, A | Rus, Eng | Sub Rus, Eng", "en",
			[]AudioHint{{Lang: "RUS", Kind: "Dub"}, {Lang: "RUS", Kind: "Voice-over"}, {Lang: "RUS", Kind: "Voice-over", Variant: "AVO"}, {Lang: "ENG", Kind: "Original"}}, []SubHint{{Lang: "RUS"}, {Lang: "ENG"}}},
		{"Сигнал.2026 [RUS MVO LostFilm] [ENG Original] [Субтитры русские форсированные SRT]", "en",
			[]AudioHint{{Lang: "RUS", Kind: "Voice-over", Variant: "MVO", Studio: "LostFilm"}, {Lang: "ENG", Kind: "Original"}}, []SubHint{{Lang: "RUS", Format: "SRT", Types: []string{"Forced"}}}},
		{"Signal / Русский дубляж / Английский оригинал / внешние субтитры ENG SDH SRT", "en",
			[]AudioHint{{Lang: "RUS", Kind: "Dub"}, {Lang: "ENG", Kind: "Original"}}, []SubHint{{Lang: "ENG", Types: []string{"External", "SDH"}, Format: "SRT"}}},
		{"Life of a Man in Japan.2025.720p", "", nil, nil},
		{"Signal [DVO] / Subs RUS PGS", "ja", []AudioHint{{Kind: "Voice-over", Variant: "DVO"}}, []SubHint{{Lang: "RUS", Format: "PGS"}}},
		{"Signal.1080p.Rus.Dub.Eng.Original.Sub.Jpn.SRT", "en", []AudioHint{{Lang: "RUS", Kind: "Dub"}, {Lang: "ENG", Kind: "Original"}}, []SubHint{{Lang: "JPN", Format: "SRT"}}},
		{"Signal 1080p / Audio ENG / RUS Subtitles / дубляж", "en", []AudioHint{{Lang: "ENG", Kind: "Original"}, {Kind: "Dub"}}, []SubHint{{Lang: "RUS"}}},
		{"Signal | JPN | Sub: RUS/ENG", "ja", []AudioHint{{Lang: "JPN", Kind: "Original"}}, []SubHint{{Lang: "RUS"}, {Lang: "ENG"}}},
		{"Signal RUS DUB + ENG Original | Forced RUS SRT", "", []AudioHint{{Lang: "RUS", Kind: "Dub"}, {Lang: "ENG", Kind: "Original"}}, []SubHint{{Lang: "RUS", Format: "SRT", Types: []string{"Forced"}}}},
		{"Signal [RUS DUB, ENG Original] [Sub ENG SDH]", "", []AudioHint{{Lang: "RUS", Kind: "Dub"}, {Lang: "ENG", Kind: "Original"}}, []SubHint{{Lang: "ENG", Types: []string{"SDH"}}}},
		{"Signal Original JPN, Dub RUS, Sub ENG", "", []AudioHint{{Lang: "JPN", Kind: "Original"}, {Lang: "RUS", Kind: "Dub"}}, []SubHint{{Lang: "ENG"}}},
		{"Signal | D, RUS, ENG | Sub ENG SDH, RUS Forced SRT", "en", []AudioHint{{Lang: "RUS", Kind: "Dub"}, {Lang: "ENG", Kind: "Original"}}, []SubHint{{Lang: "ENG", Types: []string{"SDH"}}, {Lang: "RUS", Format: "SRT", Types: []string{"Forced"}}}},
		{"Signal | ENG SRT, RUS ASS", "ja", nil, []SubHint{{Lang: "ENG", Format: "SRT"}, {Lang: "RUS", Format: "ASS"}}},
		{"Signal | Audio ENG Subtitles", "en", []AudioHint{{Lang: "ENG", Kind: "Original"}}, []SubHint{{}}},
	} {
		r := releaseTracks(v.name, v.orig)
		if !slices.Equal(v.audio, r.Audio) || !slices.EqualFunc(v.subs, r.Subs, func(a, b SubHint) bool {
			return a.Lang == b.Lang && a.Format == b.Format && slices.Equal(a.Types, b.Types)
		}) {
			t.Errorf("%s\ngot %+v\nwant %+v %+v", v.name, r, v.audio, v.subs)
		}
	}
}

func TestPresentationHints(t *testing.T) {
	for name, q := range map[string]string{
		"Signal.1080i.BD": "1080i", "Signal HD 720p": "720p", "1920x816": "1080p", "Signal (4K)": "2160p",
		"Signal 3840х1608 UHD": "2160p", "Signal 2026": "", "12 10800 456": "", "Signal 480p": "480p",
	} {
		if got := resolution(name); got != q {
			t.Errorf("%s: %q, want %q", name, got, q)
		}
	}
	if !slices.Equal(dynamicRange("2160p DV HDR10+"), []string{"Dolby Vision", "HDR10+"}) {
		t.Error("hybrid HDR release")
	}
	if len(dynamicRange("DVD HDRip")) != 0 {
		t.Error("false HDR tag")
	}
	if !releaseTracks("dual-audio.1080p", "").Multi {
		t.Error("dual audio")
	}
	r := Release{Name: "Signal [JPN] [Sub RUS ASS]"}
	score(&r, Preferences{Audio: "rus", Sub: "rus"}, false)
	if slices.Contains(r.Languages, "RUS") || !slices.Contains(r.Reasons, "Preferred subtitles") || slices.Contains(r.Reasons, "Preferred language listed") {
		t.Error("crossed audio and subtitle languages", r)
	}
}

func TestInspectedTracks(t *testing.T) {
	m := &Media{Width: 1920, Tracks: []Track{
		{Kind: "audio", Lang: "ja"}, {Kind: "audio", Lang: "rus", Name: "Дубляж"},
		{Kind: "sub", Origin: "embedded", Codec: "hdmv_pgs_subtitle", Lang: "eng", Forced: true, Name: "SDH"},
		{Kind: "sub", Origin: "sidecar", Codec: "subrip", Lang: "rus"},
		{Kind: "sub", Origin: "file", Lang: "kor", Attachment: "private"},
	}}
	got := inspectedTracks(m, "jpn")
	if !got.Inspected || !got.Multi || len(got.Audio) != 2 || got.Audio[0].Kind != "Original" || got.Audio[1].Kind != "Dub" || len(got.Subs) != 2 || got.Subs[1].Format != "SRT" || got.Subs[0].Format != "PGS" || !slices.Equal(got.Subs[0].Types, []string{"Embedded", "Forced", "SDH"}) || got.Subs[1].Types[0] != "External" {
		t.Fatal(got)
	}
}

func TestRussianTranslationTags(t *testing.T) {
	v := releaseTracks("Сигнал (2025) UHD | D-Невафильм, Р2-ViruseProject, P1 | Dolby Vision P8 | 3D | SUB RUS", "en")
	want := []AudioHint{{Kind: "Dub", Studio: "Невафильм"}, {Kind: "Voice-over", Variant: "DVO", Studio: "ViruseProject"}, {Kind: "Voice-over", Variant: "Single voice"}}
	if !slices.Equal(v.Audio, want) || len(v.Subs) != 1 || v.Subs[0].Lang != "RUS" {
		t.Fatal(v)
	}
	for _, input := range []string{"Dolby Vision P8", "Series S01E05", "3D", "A-Team", "P8", "A Film About A Man"} {
		if a := releaseTracks(input, "").Audio; len(a) > 0 {
			t.Error(input, a)
		}
	}
	row := jackettResult{Title: "Film | D, Р", Languages: []string{"ru", "Japanese"}, Subs: []string{"en", "it"}}
	got := row.tracks("ja")
	if len(got.Audio) != 3 || got.Audio[0].Lang != "RUS" || got.Audio[1].Lang != "RUS" || got.Audio[2].Kind != "Original" || len(got.Subs) != 2 || got.Subs[1].Lang != "ITA" {
		t.Fatal(got)
	}
}
func TestInspectedResolution(t *testing.T) {
	r := Release{Name: "Title 720p", Tracks: inspectedTracks(&Media{Width: 1920, Height: 804}, "")}
	score(&r, Preferences{}, false)
	if r.Quality != "1080p" || r.Dimensions != "1920×804" {
		t.Fatal(r)
	}
	r.Name = "Title 1080i"
	score(&r, Preferences{}, false)
	if r.Quality != "1080i" {
		t.Fatal(r)
	}
}
