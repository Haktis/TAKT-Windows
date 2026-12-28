package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestSectionLanguageStaysWithItsStream(t *testing.T) {
	const section = "General\nLanguage : French\nVideo #1\nLanguage : Italian\nAudio #1\nFormat : AAC\nLanguage : Japanese\nAudio #2\nFormat : Dolby\nLanguage : Russian\nTitle : Dub\nText #1\nFormat : SubRip\nLanguage : English\nForced : Yes\nText #2\nFormat : PGS\nLanguage : Russian\nTitle : Full\nMenu\nLanguage : Spanish"
	for _, sep := range []string{"\n", "<br />", "&lt;br&gt;"} {
		v := trackListing(strings.ReplaceAll(section, "\n", sep), "ja", "nyaasi")
		if len(v.Audio) != 2 || !containsAudio(v.Audio, "JPN", "Original") || !containsAudio(v.Audio, "RUS", "Dub") {
			t.Error(v.Audio)
		}
		if len(v.Subs) != 2 || v.Subs[0].Lang != "ENG" || v.Subs[0].Format != "SRT" || !slices.Contains(v.Subs[0].Types, "Forced") || v.Subs[1].Lang != "RUS" || v.Subs[1].Format != "PGS" || slices.Contains(v.Subs[1].Types, "Forced") {
			t.Error(v.Subs)
		}
	}
	v := trackListing("Audio :\nEnglish\nJapanese\nText :\nRussian\nPortuguese\nVideo :\nItalian", "", "nyaasi")
	if len(v.Audio) != 2 || len(v.Subs) != 2 || v.Subs[0].Lang != "RUS" || v.Subs[1].Lang != "POR" {
		t.Fatal(v)
	}
}
func TestMultilingualReleaseLayouts(t *testing.T) {
	for _, tc := range []struct{ name, desc string }{
		{"Russian", "Аудио JPN: AAC 5.1\nЯзык подключаемых субтитров: Русский (SRT)"},
		{"headed", "Аудио JPN (ext): DTS\n• Русские субтитры от клуба [ASS]"},
		{"dot leaders", "[LANGUAGE ]:....................[ Japanese\n[SUBTITLES]:....................[ Russian"},
		{"media table", "| Track | Media | Codec | Language | Source |\n| 2 | Audio | Opus | Japanese | UK |\n| 3 | Subtitle | PGS | Russian | US |"},
		{"markdown", "**_Audio Language (Codec)_** | Japanese (Opus 2.0)\n**_Subtitles_** | Russian [Full]"},
		{"technical", "Audio #1\nLanguage(s) : Japanese\nIncluded subtitles = Russian"},
		{"numbered", "Audio Type: Mixed\nTrack 1: Japanese\nSubtitles: (VobSub)\nTrack 1: Russian SDH"},
		{"Russian MediaInfo", "Аудио #1\nЯзык : Japanese\nТекст #1\nФормат : SRT\nЯзык : Russian"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := trackListing(tc.desc, "ja", "nyaasi")
			if !containsAudio(v.Audio, "JPN", "Original") || len(v.Audio) != 1 || !slices.ContainsFunc(v.Subs, func(h SubHint) bool { return h.Lang == "RUS" }) {
				t.Fatalf("%+v", v)
			}
		})
	}
	v := trackListing("Русские субтитры: нет\nEnglish subtitles: full\nVideo\nLanguage : Italian", "", "rutor")
	if len(v.Subs) != 1 || v.Subs[0].Lang != "ENG" || v.NoSubs || len(v.Audio) != 0 {
		t.Error(v)
	}
}
func TestRussianInferenceNeedsCorroboration(t *testing.T) {
	for _, site := range []string{"rutor", ruWebID, "noname-club"} {
		v := trackListing("Перевод: Профессиональный (многоголосый закадровый)\nАудио: 48 kHz, AC3, 5.1", "", site)
		if !containsAudio(v.Audio, "RUS", "Voice-over") || !v.Audio[0].Inferred {
			t.Fatal(v)
		}
	}
	for _, s := range []string{
		"Перевод: профессиональный (дублированный)\nГод: 1998",
		"Перевод: дублированный украинский\nАудио: AC3 2.0",
		"Перевод: многоголосый\nАудио: English 5.1\nСубтитры: Русские",
		"Страна: Россия\nАудио: AAC 2.0\nРусские субтитры: нет",
	} {
		if v := trackListing(s, "", "rutor"); slices.ContainsFunc(v.Audio, func(a AudioHint) bool { return a.Lang == "RUS" }) || v.NoSubs {
			t.Error(s, v)
		}
	}
}
func TestGroupedSubtitleLabels(t *testing.T) {
	v := releaseTracks("[Group] Series 01 [720p][Multiple Subtitle][ENG][POR-BR][RUS][JPN][FRE]", "ja")
	if len(v.Audio) != 0 || !slices.ContainsFunc(v.Subs, func(s SubHint) bool { return s.Lang == "RUS" }) {
		t.Fatal(v)
	}
	v = releaseTracks("Title [MULTi-FRENCH/VOSTFR] [1080p]", "")
	if len(v.Subs) != 1 || v.Subs[0].Lang != "FRA" {
		t.Fatal(v)
	}
}
func TestPublicDescriptionBoundaries(t *testing.T) {
	for _, tc := range []struct{ site, address, expected string }{
		{"nyaasi", "https://nyaa.si/view/123", "https://nyaa.si/view/123"},
		{"knaben", "https://nyaa.iss.ink/view/123", "https://nyaa.si/view/123"},
		{"thepiratebay", "https://thepiratebay.org/description.php?id=924", "https://apibay.org/t.php?id=924"},
		{"therarbg", "https://therarbg.to/post-detail/fe96a5/film.(2001)-[BD]/", "https://therarbg.to/post-detail/fe96a5/film.(2001)-[BD]/"},
		{"yts", "https://yts.pw/movies/movie-1999", "https://yts.pw/movies/movie-1999"},
	} {
		idx := Indexer{ID: tc.site, Type: "public"}
		link := func(u, hash string) listingRef {
			return listingFor(idx, jackettResult{Details: u, InfoHash: hash}, proxy)
		}
		good := link(tc.address, exampleHash)
		if good.address() != tc.expected {
			t.Errorf("%v => %v", tc, good.address())
		}
		for _, u := range []string{tc.address + "?key=p", tc.address + "&passkey=secret", strings.Replace(tc.address, "https://", "https://name@", 1), tc.address + "#top", tc.address + "/..", tc.address + "%2fother"} {
			if link(u, exampleHash).address() != "" {
				t.Errorf("accepted %v", u)
			}
		}
		if link(tc.address, "").address() != "" {
			t.Error("accepted a missing identity")
		}
		idx.Type = "private"
		if link(tc.address, exampleHash).address() != "" {
			t.Error("followed account details")
		}
	}
	for _, id := range []string{"123", `"123"`} {
		ref := listingRef{site: "thepiratebay", id: "123", hash: exampleHash}
		body := []byte(fmt.Sprintf(`{"id":%s,"info_hash":"%s","descr":"Audio: English"}`, id, strings.ToUpper(exampleHash)))
		if text, hash := pageBody(body, ref); text != "Audio: English" || hash != ref.hash {
			t.Error(text, hash)
		}
		ref.hash = strings.Repeat("a", 40)
		if text, _ := pageBody(body, ref); text != "" {
			t.Error("wrong hash accepted")
		}
	}
}
func TestNyaaPostOnlyAndVariantIsolation(t *testing.T) {
	ref := listingRef{site: "nyaasi", id: "123", hash: exampleHash}
	page := []byte(`<a href="magnet:?xt=urn:btih:` + exampleHash + `">Download</a><div id="torrent-description">Audio: Japanese&#10;Subtitles: English</div><div>Audio: Russian</div>`)
	text, hash := pageBody(page, ref)
	if text == "" || strings.Contains(text, "Russian") || hash != ref.hash {
		t.Error(text)
	}
	ref.hash = strings.Repeat("b", 40)
	if text, _ := pageBody(page, ref); text != "" {
		t.Error("mixed two torrents")
	}
	ref.site = "yts"
	variant := func(digest, size, lang string) string {
		return `<div class="modal-torrent"><p class="quality-size">` + size + `</p><a href="magnet:?xt=urn:btih:` + digest + `"></a></div><div class="tech-spec-info"><div class="tech-spec-element"><span title="File Size"></span>` + size + `</div><div class="tech-spec-element"><span title="Language"></span>` + lang + `</div></div>`
	}
	html := variant(exampleHash, "1 GB", "Japanese") + variant(ref.hash, "2 GB", "English")
	if text, _ := pageBody([]byte(html), ref); !strings.Contains(text, "English") || strings.Contains(text, "Japanese") {
		t.Error(text)
	}
	if text, _ := pageBody([]byte(strings.ReplaceAll(html, "1 GB", "2 GB")), ref); text != "" {
		t.Error("ambiguous encoding", text)
	}
}

func TestPartialListingsKeepComplementaryTracks(t *testing.T) {
	r := Release{}
	r.addTrackDetails(jackettResult{Title: "Film [RUS]", Description: "Subtitles: English SDH"}, "nyaasi", true)
	if len(r.Audio) != 1 || r.Audio[0].Lang != "RUS" || len(r.Subs) != 1 || r.Subs[0].Lang != "ENG" {
		t.Fatalf("missing title hints: %+v", r)
	}
	r.addTrackDetails(jackettResult{Title: "Film", Description: "Audio: Japanese"}, "rutor", true)
	if len(r.Audio) != 1 || r.Audio[0].Lang != "JPN" || len(r.Subs) != 1 || r.Subs[0].Lang != "ENG" {
		t.Fatalf("subtitles lost: %+v", r)
	}
	r.addTrackDetails(jackettResult{Title: "Film", Description: "Subtitles: none"}, "rutor", false)
	if !r.NoSubs || len(r.Subs) != 0 || r.Audio[0].Lang != "JPN" {
		t.Fatalf("absence ignored: %+v", r)
	}
}

func TestPipeLabelsAndNonAudioSections(t *testing.T) {
	v := trackListing("MP4 | 2 ch | English + Japanese AUDIO | 1 hr 23 min\nVideo: AVC\nLanguage: Italian", "ja", "thepiratebay")
	if len(v.Audio) != 2 || !containsAudio(v.Audio, "JPN", "Original") || v.Audio[0].Lang != "ENG" {
		t.Fatal(v)
	}
	for _, s := range []string{"Review | the French audio | excellent", "Menu: text\nLanguage: Russian", "General: movie\nLanguage: ENG"} {
		if info := trackListing(s, "", "nyaasi"); info.hasAudio() || info.hasSubs() {
			t.Fatal(info)
		}
	}
}
