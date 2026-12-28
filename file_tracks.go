package main

import (
	"path"
	"slices"
	"strings"

	"golang.org/x/text/language"
)

// Metadata and stream headers stay keyed to the selected file. A series
// pack can contain several cuts, with different languages in every one.
type fileHeader struct {
	file  File
	probe *probeInfo
	bytes int64
}

func (j *Jackett) rememberHeader(row peerReply, id int) bool {
	if row.Private || !row.Metadata || row.Probe == nil || id < 1 || len(row.Probe.Streams) > 192 ||
		row.Requested <= 0 || row.Requested > 16<<20 || row.Bytes < row.Requested || row.Probe.media(id).Video == "" ||
		!slices.ContainsFunc(row.Probe.Streams, func(s streamInfo) bool { return s.Type == "audio" }) {
		return false
	}
	f, ok := findFile(playlist(row.Files), id)
	if !ok {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	obs := j.observationLocked(row.Hash)
	if obs.sample == nil || obs.sample.Private {
		return false
	}
	prior, ok := findFile(obs.sample.Files, id)
	if !ok || !sameFile(prior, f) {
		return false
	}
	if obs.headers == nil {
		obs.headers = make(map[int]fileHeader)
	}
	obs.headers[id] = fileHeader{f, row.Probe, row.Bytes}
	return true
}

func (j *Jackett) fileHintsFor(id string) *listing {
	j.mu.Lock()
	defer j.mu.Unlock()
	h, ok := j.handles[id]
	if !ok || !h.src.public {
		return nil
	}
	if o := j.observations[h.src.Hash]; o != nil {
		return o.fileHints(h.title)
	}
	return nil
}

func stem(s string) string {
	name := path.Base(s)
	return strings.TrimSuffix(name, path.Ext(name))
}

// Don't label a season's first episode from its neighbour's sidecar.
// A single-feature release may use standalone names such as Subs/1_English.srt.
func matchingSidecar(name string, file File, files []File) (string, bool) {
	rel := strings.ToLower(stem(name))
	base := strings.ToLower(stem(file.Path))
	if strings.HasPrefix(rel, base) {
		rest := strings.TrimPrefix(rel, base)
		if rest == "" || strings.ContainsAny(rest[:1], " ._-[(") {
			return rest, true
		}
	}
	season, episode := episodeParts(name)
	if episode != 0 && file.Episode != 0 {
		return rel, episode == file.Episode && (season == 0 || file.Season == 0 || file.Season == season)
	}
	if len(files) != 1 || extrasRE.MatchString(name) {
		return "", false
	}
	return rel, true
}

func fileTrackHints(f File, meta *peerReply, header fileHeader, original string) *listing {
	var v listing
	if header.probe != nil && sameFile(header.file, f) {
		media := header.probe.media(f.ID)
		v.Tracks = inspectedTracks(media, original)
		// Reading only container tracks is deliberately separate from a
		// full inspection and does not qualify as a speed measurement.
		v.Inspected = false
		v.Duration = int(media.Duration + 0.5)
		v.Codec = strings.ToUpper(media.Video)
		v.From = "File header"
		v.HeaderBytes = header.bytes
	} else {
		v.Tracks = releaseTracks(stem(f.Path), original)
		v.From = "Torrent files"
	}
	var unmatched bool
	for _, name := range meta.Sidecars {
		tag, ok := matchingSidecar(name, f, meta.Files)
		if !ok {
			unmatched = true
			continue
		}
		ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
		var lang string
		var tags []string
		for _, w := range words(tag) {
			if v := detailLang(w); v != "" {
				lang = v
			}
			if kind := subType(w); oneOf(kind, "Full", "SDH", "Forced") {
				addUnique(&tags, kind)
			}
		}
		if lang == "" {
			lang = detailLang(path.Base(path.Dir(name)))
		}
		if oneOf(ext, "ac3", "eac3", "dts", "mka") {
			if lang != "" {
				v.appendAudio([]string{lang}, audioRoles(tag), strings.ToUpper(languageCode(original)))
			}
			continue
		}
		format := subFormat(ext)
		if ext == "idx" {
			format = "VobSub"
		}
		if ext == "sup" {
			format = "PGS"
		}
		v.addSub(SubHint{Lang: lang, Format: format, Types: append([]string{"External"}, tags...)})
	}
	if v.HeaderBytes == 0 && !v.hasAudio() && !v.hasSubs() && len(v.Subs) == 0 && !v.Multi {
		return nil
	}
	v.NoSubs = v.HeaderBytes > 0 && len(v.Subs) == 0 && !unmatched
	v.Multi = v.Multi || len(v.Audio) > 1
	return &v
}
func (o *sourceObservation) fileHints(t Title) *listing {
	if o == nil || o.sample == nil || o.sample.Private || !o.sample.Metadata {
		return nil
	}
	f, ok := o.sample.selected(t)
	if !ok {
		return nil
	}
	return fileTrackHints(f, o.sample, o.headers[f.ID], t.OriginalLang)
}

// Preserve the strong language field when a stream itself is marked
// undetermined but has an explicit per-track language in its title.
func streamLanguage(track Track) string {
	tag, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(track.Lang)), "-")
	if !oneOf(tag, "", "und", "zxx", "mul", "unknown") {
		if code := fieldLanguage(tag); code != "" {
			return code
		}
		if base, err := language.ParseBase(tag); err == nil && base.ISO3() != "und" {
			return strings.ToUpper(base.ISO3())
		}
	}
	var names []string
	for _, w := range words(track.Name) {
		if lang := releaseLanguage(w); lang != "" && !slices.Contains(names, lang) {
			names = append(names, lang)
		}
	}
	if len(names) == 1 {
		return names[0]
	}
	return ""
}

// A speed probe is ready before the player session exists. TorrServer
// can strip a torrent's root directory. Match the manifest, not just
// the displayed filename or a coincidentally equal numeric index.
func (j *Jackett) prefetched(hash string, f File) *Media {
	if j == nil || hash == "" {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	obs := j.observations[hash]
	if obs == nil || obs.sample == nil || obs.sample.Private {
		return nil
	}
	var match File
	for _, v := range obs.sample.Files {
		if f.Length != v.Length {
			continue
		}
		if f.Path == v.Path || strings.HasSuffix(v.Path, "/"+f.Path) || strings.HasSuffix(f.Path, "/"+v.Path) {
			if match.ID != 0 {
				return nil
			}
			match = v
		}
	}
	header, ok := obs.headers[match.ID]
	if !ok || header.probe == nil || !sameFile(header.file, match) {
		return nil
	}
	return header.probe.media(f.ID)
}
