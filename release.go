package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// A language attaches to one track. "JPN audio / RUS subs" should not pass
// a Russian audio filter. Missing attributes remain empty, including when
// a release advertises a dub without specifying the language.
type AudioHint struct {
	Inferred bool   `json:"inferred,omitempty"`
	Lang     string `json:"lang,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Studio   string `json:"studio,omitempty"`
	Variant  string `json:"variant,omitempty"`
}
type SubHint struct {
	Lang   string   `json:"lang,omitempty"`
	Format string   `json:"format,omitempty"`
	Types  []string `json:"types,omitempty"`
}
type Tracks struct {
	Audio           []AudioHint `json:"audio,omitempty"`
	Subs            []SubHint   `json:"subs,omitempty"`
	Multi           bool        `json:"multi,omitempty"`
	Inspected       bool        `json:"inspected,omitempty"`
	Dimensions      string      `json:"dimensions,omitempty"`
	MeasuredQuality string      `json:"measuredQuality,omitempty"`
}

var (
	subBrackets            = regexp.MustCompile(`(?i)\[(?:multiple|multi)[ ._-]*sub(?:title)?s?\]((?:\s*\[[a-z]{2,3}(?:[-_][a-z]{2,3})?\])+)`)
	languageTag            = regexp.MustCompile(`(?i)\[([a-z]{2,3})(?:[-_][a-z]{2,3})?\]`)
	originalWithFrenchSubs = regexp.MustCompile(`(?i)\bvostfr\b`)
	studioRE               = regexp.MustCompile(`(?i)(?:^|[^\pL\d])(anilibria|aniliberty|anidub|studioband|animedia|anistar|ani[ ._-]?film|shiza|lostfilm|кубик[ ._-]в[ ._-]кубе|newstudio|hdrezka(?:[ ._-]studio)?|jaskier|alexfilm|лостфильм)(?:$|[^\pL\d])`)
	dvRE                   = regexp.MustCompile(`(?i)\b(?:dolby[ ._-]?vision|dovi|dv)\b`)
	hdrRE                  = regexp.MustCompile(`(?i)\b(hdr10\+|hdr10plus\b|hdr10\b|hdr\b|hlg\b|sdr\b)`)
	multiRE                = regexp.MustCompile(`(?i)\b(?:dual|multi)[ ._-]?(?:audio|dub)\b`)
	suffixSubRE            = regexp.MustCompile(`(?i)(?:^|[^\pL])(rus|eng|jpn|ukr|english|russian|русск[а-я]*|английск[а-я]*)[ ._-]+(?:sub(?:s|titles?)?|субтитр[а-я]*)(?:$|[^\pL])`)
	// Recognize a single-letter translation code only in an explicit tag or
	// a release list, never an isolated article in a film title.
	codeRE          = regexp.MustCompile(`(?i)^(?:[daда]|[pпр][12]?|[mda]vo|[мда]во)$`)
	studioCodeRE    = regexp.MustCompile(`(?i)^([dд]|[pпр][12]?|[mda]vo|[мда]во)\s*[-–—]\s*([\pL][\pL\d ._+-]{1,39})$`)
	studioDelimiter = regexp.MustCompile(`\s*[,/+&]\s*`)
	splitTracks     = regexp.MustCompile(`\s*[|;\[\]{}]+\s*|\s+[/+]\s*`)
	deepColorRE     = regexp.MustCompile(`(?i)\b(?:hdr10\+|hdr10plus\b)`)
	dimensionsRE    = regexp.MustCompile(`(?i)\b(7680|3840|1920|1280)[xх×]\d{3,4}\b`)
	titleResolution = regexp.MustCompile(`(?i)(?:^|[^0-9])(4320|2160|1440|1080|720|576|540|480)([pi])?(?:$|[^\pL\d])`)
)

func addUnique[T comparable](list *[]T, v T) {
	if !slices.Contains(*list, v) {
		*list = append(*list, v)
	}
}
func resolution(name string) string {
	if m := titleResolution.FindStringSubmatch(name); m != nil {
		if strings.EqualFold(m[2], "i") {
			return m[1] + "i"
		}
		return m[1] + "p"
	}
	if m := dimensionsRE.FindStringSubmatch(name); m != nil {
		return map[string]string{"7680": "4320p", "3840": "2160p", "1920": "1080p", "1280": "720p"}[m[1]]
	}
	lower := strings.ToLower(name)
	if strings.Contains(lower, "4k") || strings.Contains(lower, "uhd") {
		return "2160p"
	}
	return ""
}
func dynamicRange(name string) []string {
	var out []string
	if dvRE.MatchString(name) {
		out = append(out, "Dolby Vision")
	}
	if deepColorRE.MatchString(name) {
		out = append(out, "HDR10+")
	} else if h := hdrRE.FindString(name); h != "" {
		out = append(out, strings.ToUpper(h))
	}
	return out
}

var releaseLangs = map[string]string{
	"rus": "RUS", "ru": "RUS", "рус": "RUS", "russian": "RUS",
	"eng": "ENG", "en": "ENG", "англ": "ENG", "english": "ENG",
	"jpn": "JPN", "jap": "JPN", "ja": "JPN", "яп": "JPN", "japanese": "JPN",
	"ukr": "UKR", "ua": "UKR", "укр": "UKR", "ukrainian": "UKR",
	"ger": "DEU", "deu": "DEU", "german": "DEU", "нем": "DEU",
	"fra": "FRA", "fre": "FRA", "french": "FRA", "фр": "FRA",
	"ita": "ITA", "italian": "ITA", "итал": "ITA",
	"esp": "SPA", "spa": "SPA", "spanish": "SPA", "исп": "SPA",
	"kor": "KOR", "ko": "KOR", "korean": "KOR", "кор": "KOR",
	"chi": "ZHO", "zho": "ZHO", "zh": "ZHO", "chinese": "ZHO", "кит": "ZHO",
	"por": "POR", "portuguese": "POR", "pol": "POL", "polish": "POL", "tur": "TUR", "turkish": "TUR",
	"hin": "HIN", "hindi": "HIN", "ara": "ARA", "arabic": "ARA", "nld": "NLD", "dut": "NLD", "dutch": "NLD",
}
var russianLangPrefixes = map[string]string{
	"турецк": "TUR", "датск": "DAN", "эстонск": "EST", "финск": "FIN", "латышск": "LAV",
	"литовск": "LIT", "норвежск": "NOR", "шведск": "SWE", "польск": "POL", "португальск": "POR",
	"чешск": "CES", "арабск": "ARA", "голландск": "NLD", "венгерск": "HUN", "казахск": "KAZ", "белорусск": "BEL",
	"русск": "RUS", "английск": "ENG", "японск": "JPN", "украинск": "UKR", "немецк": "DEU", "французск": "FRA",
	"китайск": "ZHO", "испанск": "SPA", "корейск": "KOR", "итальянск": "ITA",
}

func releaseLanguage(word string) string {
	input := strings.ToLower(word)
	if lang := releaseLangs[input]; lang != "" {
		if len(word) == 2 && word != strings.ToUpper(word) {
			return ""
		}
		return lang
	}
	for prefix, v := range russianLangPrefixes {
		if strings.HasPrefix(input, prefix) {
			return v
		}
	}
	return ""
}

func studio(name string) string {
	if m := studioRE.FindStringSubmatch(name); m != nil {
		return strings.NewReplacer(".", " ", "_", " ").Replace(m[1])
	}
	return ""
}
func audioKind(word string, code bool) (kind, variant string) {
	switch w := strings.ToLower(word); {
	case w == "dub" || w == "dubbed" || w == "дуб" || strings.HasPrefix(w, "дублир") || strings.HasPrefix(w, "дубляж") || (code && (w == "d" || w == "д")):
		return "Dub", ""
	case w == "original" || w == "orig" || strings.HasPrefix(w, "оригинал") || w == "ориг":
		return "Original", ""
	case w == "mvo" || w == "мво" || strings.HasPrefix(w, "многоголос"):
		return "Voice-over", "MVO"
	case w == "dvo" || w == "дво" || strings.HasPrefix(w, "двухголос") || (code && oneOf(w, "p2", "п2", "р2")):
		return "Voice-over", "DVO"
	case code && oneOf(w, "p1", "п1", "р1"):
		return "Voice-over", "Single voice"
	case w == "avo" || w == "аво" || strings.HasPrefix(w, "авторск") || (code && (w == "a" || w == "а")):
		return "Voice-over", "AVO"
	case w == "vo" || w == "voiceover" || strings.HasPrefix(w, "закадров") || strings.HasPrefix(w, "одноголос") || (code && oneOf(w, "p", "п", "р")):
		return "Voice-over", ""
	}
	return "", ""
}
func subFormat(s string) string {
	switch strings.ToLower(s) {
	case "ass", "ssa", "srt", "vtt", "pgs", "dvb":
		return strings.ToUpper(s)
	case "subrip":
		return "SRT"
	case "hdmv_pgs_subtitle":
		return "PGS"
	case "webvtt":
		return "VTT"
	case "vobsub", "dvd_subtitle":
		return "VobSub"
	}
	return ""
}
func subType(w string) string {
	switch {
	case w == "forced" || strings.HasPrefix(w, "форсир"):
		return "Forced"
	case w == "full" || strings.HasPrefix(w, "полн"):
		return "Full"
	case w == "sdh" || w == "cc" || strings.HasPrefix(w, "слабослыш"):
		return "SDH"
	case w == "embedded" || strings.HasPrefix(w, "встроен"):
		return "Embedded"
	case w == "external" || w == "sidecar" || strings.HasPrefix(w, "внешн"):
		return "External"
	case w == "hardsub" || w == "hardsubs" || w == "hardcoded" || strings.HasPrefix(w, "хардсаб"):
		return "Hardcoded"
	case w == "softsub" || w == "softsubs" || w == "softcoded" || strings.HasPrefix(w, "софтсаб"):
		return "Soft"
	}
	return ""
}
func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
func (t *Tracks) addSub(s SubHint) {
	for _, v := range t.Subs {
		if v.Lang == s.Lang && v.Format == s.Format && slices.Equal(v.Types, s.Types) {
			return
		}
	}
	t.Subs = append(t.Subs, s)
}

func (t *Tracks) appendAudio(langs []string, roles []AudioHint, original string) {
	if len(roles) == 0 {
		for _, lang := range langs {
			a := AudioHint{Lang: lang}
			if lang == original {
				a.Kind = "Original"
			}
			addUnique(&t.Audio, a)
		}
		return
	}
	// Never combine every language with every role. If there are multiple
	// possibilities, preserve the unpaired hints as unknowns.
	for _, a := range roles {
		if a.Kind == "Original" && original != "" && (len(langs) == 0 || slices.Contains(langs, original)) {
			a.Lang = original
		} else if len(langs) == 1 {
			a.Lang = langs[0]
		} else if len(langs) == 2 && original != "" && slices.Contains(langs, original) && a.Kind != "" && a.Kind != "Original" {
			a.Lang = langs[0]
			if a.Lang == original {
				a.Lang = langs[1]
			}
		}
		addUnique(&t.Audio, a)
	}
	for _, lang := range langs {
		if !slices.ContainsFunc(t.Audio, func(a AudioHint) bool { return a.Lang == lang }) {
			t.appendAudio([]string{lang}, nil, original)
		}
	}
}

// Mixed Latin and Cyrillic P and A are common in Russian translation tags.
// P2 is a two-voice translation. P8 in a Dolby Vision label and 3D in a
// title are video tags and should never create audio tracks.
func translationTags(chunk string) []AudioHint {
	var out []AudioHint
	for _, entry := range studioDelimiter.Split(strings.Trim(chunk, "() "), -1) {
		var label, lang string
		if m := studioCodeRE.FindStringSubmatch(entry); m != nil {
			entry, label = m[1], m[2]
			if lang = releaseLanguage(label); lang != "" || oneOf(strings.ToUpper(label), "IMAX", "HDR", "UHD") {
				label = ""
			}
		}
		if !codeRE.MatchString(entry) {
			return nil
		}
		kind, variant := audioKind(entry, true)
		addUnique(&out, AudioHint{Lang: lang, Kind: kind, Variant: variant, Studio: label})
	}
	return out
}

// Keep language lists like "Sub RUS/ENG" together but separate explicitly
// labelled tracks such as "RUS Dub, ENG Original" in either word order.
func trackGroups(name string) []string {
	var groups []string
	for _, chunk := range splitTracks.Split(name, -1) {
		clauses := strings.FieldsFunc(chunk, func(r rune) bool { return r == ',' || r == '/' || r == '+' })
		if len(clauses) < 2 || len(translationTags(chunk)) != 0 {
			groups = append(groups, chunk)
			continue
		}
		var current string
		var paired, inSubs, typed bool
		for _, clause := range clauses {
			// A tag mixed with a language list still belongs to this release.
			// Let the unambiguous language reconciliation below join them.
			if len(translationTags(clause)) > 0 {
				if current != "" {
					groups = append(groups, current)
					current = ""
				}
				groups = append(groups, clause)
				paired, inSubs, typed = false, false, false
				continue
			}
			var lang, role, sub, attribute, explicitAudio bool
			for _, word := range words(clause) {
				kind, _ := audioKind(word, false)
				role = role || kind != ""
				lang = lang || releaseLanguage(word) != ""
				lower := strings.ToLower(word)
				sub = sub || oneOf(lower, "sub", "subs", "subtitle", "subtitles", "суб", "сабы", "саб") || strings.HasPrefix(lower, "субтитр")
				explicitAudio = explicitAudio || oneOf(lower, "audio", "аудио", "озвучка")
				attribute = attribute || subFormat(lower) != "" || oneOf(subType(lower), "Forced", "SDH", "Hardcoded", "Soft")
			}
			// Do not distribute Forced, SDH or a subtitle format across
			// unrelated languages in "Sub ENG SDH, RUS Forced SRT".
			splitSub := inSubs && lang && !role && !explicitAudio && (typed || attribute || sub)
			if current != "" && (role && lang || explicitAudio || paired && (sub || attribute) || splitSub) {
				groups = append(groups, current)
				current = ""
				typed = false
				if splitSub && !sub {
					current = "Sub"
				}
			}
			current += " " + clause
			paired = role && lang
			inSubs = sub || attribute || inSubs && !role && !explicitAudio
			typed = typed || attribute
		}
		groups = append(groups, current)
	}
	return groups
}

func releaseTracks(name, originalLang string) Tracks {
	original := strings.ToUpper(languageCode(originalLang))
	t := Tracks{Multi: multiRE.MatchString(name)}
	// Fansub groups often append [Multiple Subtitle][ENG][POR-BR]...
	// Separate those codes before interpreting unlabelled audio tags.
	name = subBrackets.ReplaceAllStringFunc(name, func(chunk string) string {
		rest := chunk
		for _, m := range languageTag.FindAllStringSubmatch(chunk, -1) {
			if l := fieldLanguage(m[1]); l != "" {
				t.addSub(SubHint{Lang: l})
				rest = strings.Replace(rest, m[0], "", 1)
			}
		}
		return rest
	})
	if originalWithFrenchSubs.MatchString(name) {
		t.addSub(SubHint{Lang: "FRA"})
	}
	for _, piece := range trackGroups(name) {
		part := strings.TrimSpace(piece)
		if part == "" {
			continue
		}
		if tags := translationTags(part); len(tags) > 0 {
			for _, a := range tags {
				addUnique(&t.Audio, a)
			}
			continue
		}
		st := studio(part)
		var langs, subLangs, formats, types []string
		var roles []AudioHint
		var order string
		subs, explicitAudio := false, false
		for _, word := range words(part) {
			w := strings.ToLower(word)
			if w == "audio" || w == "аудио" || w == "озвучка" {
				subs = false
				explicitAudio = true
				continue
			}
			if oneOf(w, "sub", "subs", "subtitle", "subtitles", "суб", "сабы", "саб") || strings.HasPrefix(w, "субтитр") {
				subs = true
				continue
			}
			if fmt := subFormat(word); fmt != "" {
				subs = true
				addUnique(&formats, fmt)
				continue
			}
			if ty := subType(w); ty != "" {
				if ty != "Full" || subs {
					addUnique(&types, ty)
				}
				if oneOf(ty, "Hardcoded", "Soft", "SDH", "Forced") {
					subs = true
				}
				continue
			}
			if l := releaseLanguage(word); l != "" {
				if subs {
					addUnique(&subLangs, l)
				} else {
					addUnique(&langs, l)
					order += "l"
				}
				continue
			}
			if kind, variant := audioKind(w, false); kind != "" {
				subs = false
				order += "k"
				addUnique(&roles, AudioHint{Kind: kind, Variant: variant, Studio: st})
			}
		}
		if len(subLangs) == 0 && subs && len(langs) > 0 && !explicitAudio &&
			(suffixSubRE.MatchString(part) || len(roles) == 0 && len(types)+len(formats) > 0) {
			subLangs = append(subLangs, langs[len(langs)-1])
			langs = langs[:len(langs)-1]
		}
		if st != "" && len(roles) == 0 {
			roles = append(roles, AudioHint{Studio: st})
		}
		if n := len(langs); n > 1 && len(roles) == n && (order == strings.Repeat("lk", n) || order == strings.Repeat("kl", n)) {
			for i, a := range roles {
				a.Lang = langs[i]
				addUnique(&t.Audio, a)
			}
		} else {
			t.appendAudio(langs, roles, original)
		}
		if subs || len(subLangs)+len(formats) > 0 {
			if len(subLangs) == 0 {
				subLangs = []string{""}
			}
			if len(formats) == 0 {
				formats = []string{""}
			}
			for i := range max(len(subLangs), len(formats)) {
				sub := SubHint{Types: types}
				if i < len(subLangs) {
					sub.Lang = subLangs[i]
				}
				if len(formats) == 1 {
					sub.Format = formats[0]
				} else if i < len(formats) {
					sub.Format = formats[i]
				}
				t.addSub(sub)
			}
		}
	}
	// "D, MVO | RUS, ENG" has two independent tag groups. When the
	// catalogue identifies exactly one non-original language, join them.
	var named []string
	for _, a := range t.Audio {
		if a.Lang != "" && a.Lang != original {
			addUnique(&named, a.Lang)
		}
	}
	if len(named) == 1 {
		for i, a := range t.Audio {
			if a.Lang == "" && a.Kind != "Original" {
				t.Audio[i].Lang = named[0]
			}
		}
	}
	t.compact()
	return t
}

func (t *Tracks) compact() {
	var result []AudioHint
	for _, a := range t.Audio {
		if !t.Inspected && a.Kind == "" && a.Studio == "" && slices.ContainsFunc(t.Audio, func(b AudioHint) bool {
			return b.Lang == a.Lang && (b.Kind != "" || b.Studio != "")
		}) {
			continue
		}
		addUnique(&result, a)
	}
	t.Audio = result
	if !t.Inspected && len(t.Subs) > 1 {
		t.Subs = slices.DeleteFunc(t.Subs, func(s SubHint) bool {
			return s.Lang == "" && s.Format == "" && len(s.Types) == 0
		})
	}
}

func inspectedTracks(media *Media, originalLang string) Tracks {
	t := Tracks{Inspected: true}
	if media.Width > 0 && media.Height > 0 {
		t.Dimensions = strconv.Itoa(media.Width) + "×" + strconv.Itoa(media.Height)
		t.MeasuredQuality = resolution(t.Dimensions)
	}
	for _, tr := range media.Tracks {
		if tr.Attachment != "" {
			continue
		}
		l := streamLanguage(tr)
		if tr.Kind == "audio" {
			a := AudioHint{Lang: l, Studio: studio(tr.Name)}
			for _, word := range words(tr.Name) {
				if kind, v := audioKind(word, false); kind != "" {
					a.Kind, a.Variant = kind, v
					break
				}
			}
			if l != "" && strings.EqualFold(l, languageCode(originalLang)) && a.Kind == "" {
				a.Kind = "Original"
			}
			t.Audio = append(t.Audio, a)
		}
		if tr.Kind == "sub" {
			sub := SubHint{Lang: l, Format: subFormat(tr.Codec)}
			if tr.Origin == "embedded" {
				sub.Types = append(sub.Types, "Embedded")
			}
			if tr.Origin == "sidecar" {
				sub.Types = append(sub.Types, "External")
			}
			if tr.Forced {
				sub.Types = append(sub.Types, "Forced")
			}
			for _, w := range words(strings.ToLower(tr.Name)) {
				if ty := subType(w); oneOf(ty, "Forced", "SDH", "Full") {
					addUnique(&sub.Types, ty)
				}
			}
			t.addSub(sub)
		}
	}
	t.Multi = len(t.Audio) > 1
	t.compact()
	return t
}
