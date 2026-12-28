package main

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	explicitEP = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,2})[ ._-]*e(\d{1,4})(?:\D|$)`)
	crossEP    = regexp.MustCompile(`(?i)(?:^|[^0-9])(\d{1,2})x(\d{1,3})(?:[^0-9]|$)`)
	epWord     = regexp.MustCompile(`(?i)(?:^|[ .\[_(-])(?:ep(?:isode)?|e|серия)[ ._-]*(\d{1,4})(?:\D|$)`)
	seasonRE   = regexp.MustCompile(`(?i)(?:^|[^a-zа-я0-9])(?:season|s|сезон)[ .:_-]*(\d{1,2})(?:\D|$)`)
	animeEP    = regexp.MustCompile(`(?i)\s[-–]\s*(\d{1,4})(?:v\d+)?(?:$|[ ._\]\-])`)
	bracketEP  = regexp.MustCompile(`(?i)\[(\d{1,3})(?:v\d+)?\]`)
	absoluteEP = regexp.MustCompile(`(?i)^(\d{1,4})(?:v\d+)?(?:$|[ ._\-])`)
	combinedEP = regexp.MustCompile(`(?i)(?:s\d\d?[ ._-]*e\d{1,4}(?:e|[ \t]*[-–+][ \t]*(?:s\d\d?)?e?)\d{1,4}|(?:^|\s-\s|\[)\d{1,3}[-–+]\d{1,3}(?:\D|$))`)
	extrasRE   = regexp.MustCompile(`(?i)(?:^|[ .\[/_()-])(sample|samples|trailer|trailers|extras?|bonus|featurettes?|preview|op|ed|ncop|nced|creditless|ova|oad|specials?|сэмпл|трейлер|бонусы|допы)\d*(?:[ .\]/_()-]|$)`)
)

func integer(s string) int { n, _ := strconv.Atoi(s); return n }
func episodeParts(name string) (season, ep int) {
	name = strings.ReplaceAll(name, `\`, "/")
	base := strings.TrimSuffix(path.Base(name), path.Ext(name))
	if combinedEP.MatchString(base) {
		return 0, 0
	}
	for _, re := range []*regexp.Regexp{explicitEP, crossEP} {
		if m := re.FindStringSubmatch(base); m != nil {
			if re == crossEP && ((m[2] == "9" && (m[1] == "21" || m[1] == "16")) || (m[1] == "4" && m[2] == "3")) {
				continue
			}
			return integer(m[1]), integer(m[2])
		}
	}
	if m := seasonRE.FindStringSubmatch(name); m != nil {
		season = integer(m[1])
	}
	for _, re := range []*regexp.Regexp{epWord, animeEP, bracketEP, absoluteEP} {
		if m := re.FindStringSubmatch(base); m != nil {
			n := integer(m[1])
			if re == epWord || (n != 720 && n != 480 && n != 360 && n != 576 && n != 1080 && n != 2160 && (n < 1900 || n > 2100)) {
				return season, n
			}
		}
	}
	return season, 0
}
func playlist(files []File) []File {
	out := []File{}
	for _, f := range files {
		if f.ID < 1 || f.Length <= 0 || !oneOf(strings.ToLower(path.Ext(f.Path)), ".mkv", ".mp4", ".m4v", ".mov", ".avi", ".ts", ".m2ts", ".webm", ".mpg", ".mpeg", ".wmv", ".ogv", ".vob", ".flv", ".m2v") {
			continue
		}
		f.Path = strings.ReplaceAll(f.Path, `\`, "/")
		f.Season, f.Episode = episodeParts(f.Path)
		f.Extra = extrasRE.MatchString(f.Path) || strings.Contains(strings.ToLower(f.Path), "s00e")
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Extra != b.Extra {
			return !a.Extra
		}
		if a.Season != b.Season {
			return a.Season < b.Season
		}
		if a.Episode != b.Episode {
			return a.Episode < b.Episode
		}
		return a.Path < b.Path
	})
	return out
}
func findFile(files []File, id int) (File, bool) {
	for _, f := range files {
		if f.ID == id {
			return f, true
		}
	}
	return File{}, false
}

// Never infer an episode by file size. Bare absolute numbers in later
// seasons need an explicit choice because some anime restart numbering.
func choose(files []File, t Title, saved *Item) (int, string, error) {
	if len(files) == 0 {
		return 0, "", errors.New("No playable video files in this release")
	}
	if saved != nil {
		if f, ok := findFile(files, saved.File.ID); ok && sameFile(f, saved.File) {
			return f.ID, "", nil
		}
		return 0, "", errors.New("The saved file is missing. Your position is still saved")
	}
	choices := []File{}
	for _, f := range files {
		if f.Extra {
			continue
		}
		if t.Kind == "movie" && explicitEP.MatchString(f.Path) {
			continue
		}
		if t.Episode > 0 {
			if f.Episode != t.Episode || !(f.Season == t.Season || (f.Season == 0 && t.Season <= 1)) {
				continue
			}
		}
		choices = append(choices, f)
	}
	if len(choices) == 1 {
		return choices[0].ID, "", nil
	}
	if t.Episode > 0 && len(choices) == 0 {
		return 0, fmt.Sprintf("No clear match for S%02dE%02d. Choose the file", t.Season, t.Episode), nil
	}
	return 0, "Choose a file or cut", nil
}
func adjacent(files []File, current File, direction int) (File, bool) {
	if current.Extra || current.Episode < 1 || current.Episode+direction <= 0 {
		return File{}, false
	}
	var match File
	for _, f := range files {
		if !f.Extra && f.Season == current.Season && f.Episode == current.Episode+direction {
			if match.ID != 0 {
				return File{}, false
			}
			match = f
		}
	}
	return match, match.ID != 0
}
func fileTitle(t Title, f File, hash string) Title {
	if t.Name == "" || t.Kind == "local" {
		name := path.Base(f.Path)
		t = Title{ID: "local-" + hash, Kind: "local", Name: strings.TrimSuffix(name, path.Ext(name))}
	}
	if f.Episode > 0 && t.Kind != "movie" {
		if f.Season != 0 && f.Season != t.Season {
			t.Count = 0
		}
		if t.Episode != f.Episode || (f.Season != 0 && f.Season != t.Season) {
			t.EpisodeName = ""
		}
		t.Episode = f.Episode
		if f.Season != 0 {
			t.Season = f.Season
		}
	}
	return t
}
