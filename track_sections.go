package main

import (
	"html"
	"regexp"
	"strings"
)

// These names are useful inside language fields. Short codes like "no"
// and "it" are ambiguous in ordinary titles.
var extraLanguages = map[string]string{
	"dan": "DAN", "danish": "DAN", "fin": "FIN", "finnish": "FIN", "swe": "SWE", "swedish": "SWE", "nor": "NOR", "norwegian": "NOR",
	"ces": "CES", "cze": "CES", "czech": "CES", "hun": "HUN", "hungarian": "HUN", "rum": "RON", "ron": "RON", "romanian": "RON",
	"hrv": "HRV", "croatian": "HRV", "srp": "SRP", "serbian": "SRP", "gre": "ELL", "ell": "ELL", "greek": "ELL", "hebrew": "HEB", "heb": "HEB",
	"bul": "BUL", "bulgarian": "BUL", "tha": "THA", "thai": "THA", "ind": "IND", "indonesian": "IND", "malay": "MSA", "may": "MSA", "msa": "MSA",
	"vie": "VIE", "vietnamese": "VIE", "mandarin": "ZHO", "cantonese": "YUE", "farsi": "FAS", "persian": "FAS", "est": "EST", "estonian": "EST",
	"nob": "NOR", "castilian": "SPA", "latino": "SPA", "tam": "TAM", "tamil": "TAM", "tel": "TEL", "telugu": "TEL", "malayalam": "MAL", "cat": "CAT", "catalan": "CAT", "slovak": "SLK", "slovene": "SLV",
}
var (
	soundSpec     = regexp.MustCompile(`(?i)\b(?:ac-?3|ddp?|aac|dts|flac|mp3|truehd|opus|mpeg|khz|kbps|hz|channels?)\b|кбит|кгц`)
	embeddedBreak = regexp.MustCompile(`(?i)<(?:br\s*/?|/?(?:b|i|u|strong|em|p|div|tr|pre))>`)
	labels        = strings.NewReplacer("**", "", "__", "", "[", "", " ]", "", "]", "", "(s)", "")
	markdownField = regexp.MustCompile(`(?i)^_?(audio(?: language(?: .codec.)?)?|subtitles?|subs?)_?\s*\|\s*(.+)$`)
	dots          = regexp.MustCompile(`\.{3,}`)
	mediaHeading  = regexp.MustCompile(`(?i)^(audio|аудио|звук|video|видео|общие|общее|general|menu|меню|chapters|attachment[s]?|text|текст|subtitles?|subs?|субтитры)(?:\s*[-#№(]*\d{1,3}\)?)?\s*$`)
	mediaKV       = regexp.MustCompile(`(?i)^([[:alpha:]а-яё /()#№0-9_-]{1,48}?)\s*[:=]\s*(.*)$`)
	langPrefix    = regexp.MustCompile(`(?i)^(?:перевод\s*:\s*)?([a-zа-яё]{2,18})\s+(субтитры|озвучка|аудиодорожка|сабы|subtitles?|subs?|dub)((?:[\s:.,(—-].*)?)$`)
	taggedAudio   = regexp.MustCompile(`(?i)^(?:аудио|audio|звук)\s+([a-zа-яё]{2,18})(?:\s+(?:#?\d{1,2}|[a-z0-9_]+))?(?:\s*\([^)]{1,32}\))?\s*[:=]\s*(.*)$`)
	activeTrack   = regexp.MustCompile(`(?i)^(?:track|дорожка)\s*#?\s*[0-9]{1,3}$`)
)

func plainListing(text string) string {
	// Some descriptions contain escaped HTML line breaks or Markdown.
	text = html.UnescapeString(text)
	text = embeddedBreak.ReplaceAllStringFunc(text, func(tag string) string {
		switch strings.Trim(strings.ToLower(tag), "< />") {
		case "br", "p", "div", "tr", "pre":
			return "\n"
		}
		return ""
	})
	return text
}

func fieldLanguage(w string) string {
	if len(w) == 3 && extraLanguages[strings.ToLower(w)] != "" {
		return extraLanguages[strings.ToLower(w)]
	}
	return detailLang(w)
}
func sectionKind(s string) string {
	switch strings.ToLower(s) {
	case "audio", "звук", "аудио":
		return "audio"
	case "text", "текст", "subs", "subtitles", "sub", "subtitle", "субтитры":
		return "sub"
	}
	return "other"
}
func (info *listing) readSections(text, original string) {
	var section, language, title, format string
	var forced bool
	// Read one MediaInfo stream at a time. A language under General,
	// Video, or Menu never describes an audio stream.
	flush := func() {
		if section == "audio" && language != "" {
			info.appendAudio([]string{language}, audioRoles(title), original)
		}
		if section == "sub" && language != "" {
			sub := SubHint{Lang: language, Format: format}
			addUnique(&sub.Types, "Embedded")
			if forced {
				addUnique(&sub.Types, "Forced")
			}
			for _, w := range words(strings.ToLower(title)) {
				if tag := subType(w); oneOf(tag, "Forced", "Full", "SDH") {
					addUnique(&sub.Types, tag)
				}
			}
			info.addSub(sub)
		}
		language, title, format, forced = "", "", "", false
	}
	var tableKind, tableLang int = -1, -1
	for _, raw := range strings.Split(text, "\n") {
		if len(info.Audio) >= 40 || len(info.Subs) >= 60 {
			break
		}
		line := strings.Trim(clean(raw, 900), " •·*#-=>~`_")
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "|") {
			parts := strings.Split(strings.Trim(line, "|"), "|")
			for k, v := range parts {
				switch strings.ToLower(strings.TrimSpace(v)) {
				case "media", "type":
					tableKind = k
				case "language":
					tableLang = k
				}
			}
			if tableKind >= 0 && tableLang >= 0 && len(parts) > max(tableKind, tableLang) {
				switch sectionKind(strings.TrimSpace(parts[tableKind])) {
				case "audio":
					info.audioLine(parts[tableLang], original)
				case "sub":
					info.subLine(parts[tableLang])
				}
			}
			continue
		}
		tableKind, tableLang = -1, -1
		line = labels.Replace(line)
		// Technical summaries sometimes put the label at the end of one
		// pipe-delimited cell. Do not treat prose as a list of languages.
		if strings.Contains(line, "|") {
			for _, cell := range strings.Split(line, "|") {
				tokens := words(cell)
				if len(tokens) < 2 || len(tokens) > 9 {
					continue
				}
				switch strings.ToLower(tokens[len(tokens)-1]) {
				case "audio", "аудио", "subs", "subtitles", "субтитры":
					langs := tokens[:len(tokens)-1]
					valid := true
					for _, w := range langs {
						if fieldLanguage(w) == "" {
							valid = false
							break
						}
					}
					if !valid {
						continue
					}
					if oneOf(strings.ToLower(tokens[len(tokens)-1]), "audio", "аудио") {
						info.audioLine(strings.Join(langs, " "), original)
					} else {
						info.subLine(strings.Join(langs, " "))
					}
				}
			}
		}
		if m := markdownField.FindStringSubmatch(line); m != nil {
			if strings.HasPrefix(strings.ToLower(m[1]), "audio") {
				info.audioLine(m[2], original)
			} else {
				info.subLine(m[2])
			}
			continue
		}
		if strings.Contains(line, "...") {
			line = dots.ReplaceAllString(line, "")
		}
		if m := mediaHeading.FindStringSubmatch(strings.TrimRight(line, ": ")); m != nil {
			flush()
			section = sectionKind(m[1])
			continue
		}
		if m := langPrefix.FindStringSubmatch(line); m != nil {
			if lang := detailLang(m[1]); lang != "" {
				rest := strings.TrimLeft(m[3], ": —=-")
				if !absentRE.MatchString(rest) && !strings.HasPrefix(strings.ToLower(rest), "отсутств") {
					if oneOf(strings.ToLower(m[2]), "dub", "озвучка", "аудиодорожка") {
						info.audioLine(lang+" "+m[2], original)
					} else {
						sub := SubHint{Lang: lang}
						for _, w := range words(rest) {
							if s := subFormat(w); s != "" {
								sub.Format = s
							}
							if typ := subType(strings.ToLower(w)); typ != "" {
								addUnique(&sub.Types, typ)
							}
						}
						info.addSub(sub)
					}
				}
				continue
			}
		}
		if m := taggedAudio.FindStringSubmatch(line); m != nil {
			if lang := detailLang(m[1]); lang != "" {
				info.audioLine(lang+" "+m[2], original)
				continue
			}
		}
		m := mediaKV.FindStringSubmatch(line)
		if m == nil {
			if tokens := words(line); len(tokens) > 0 && detailLang(tokens[0]) != "" {
				if section == "sub" {
					info.subLine(line)
				}
				if section == "audio" {
					info.audioLine(line, original)
				}
			} else if strings.HasPrefix(line, "Audio ") || strings.HasPrefix(line, "Subtitles ") {
				flush()
				section = sectionKind(strings.Fields(line)[0])
			}
			continue
		}
		field, value := strings.ToLower(strings.TrimSpace(m[1])), strings.TrimSpace(m[2])
		switch {
		case oneOf(field, "video", "видео", "menu", "меню", "general", "общее", "общие", "chapters", "attachment", "attachments"):
			flush()
			section = "other"
		case oneOf(field, "language", "languages", "язык"):
			if section == "" {
				info.audioLine(value, original)
				continue
			}
			if section == "other" {
				continue
			}
			for _, w := range words(value) {
				lang := fieldLanguage(w)
				if lang == "" {
					continue
				}
				if language != "" {
					flush()
				}
				language = lang
			}
		case oneOf(field, "title", "заголовок", "название"):
			title = value
		case oneOf(field, "forced", "принудительно", "принудительные"):
			forced = oneOf(strings.ToLower(value), "yes", "да", "true", "1")
		case oneOf(field, "format", "формат", "codec id", "идентификатор кодека"):
			if v := subFormat(value); v != "" {
				format = v
			}
		case oneOf(field, "audio type", "audios", "audio", "audio language", "audio languages", "язык озвучивания", "язык аудиодорожек"):
			flush()
			section = "audio"
			if value != "" {
				info.audioLine(value, original)
			}
		case oneOf(field, "subtitles", "included subtitles", "subtitle", "subs", "sub", "язык подключаемых субтитров", "язык встроенных субтитров", "язык субтитров", "субтитры"):
			flush()
			section = "sub"
			if value != "" {
				info.subLine(value)
			}
		case activeTrack.MatchString(field):
			if section == "sub" {
				info.subLine(value)
			}
			if section == "audio" {
				info.audioLine(value, original)
			}
		case oneOf(field, "total duration", "running time"):
			if info.Duration == 0 {
				info.Duration = seconds(value)
			}
		}
	}
	flush()
}
