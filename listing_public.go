package main

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// Each detail request is for an indexer's own public release ID. The
// info hash stays local and must agree with the response. A title, a
// poster or a movie ID is not enough to distinguish different encodes.
var (
	rarbgSlug = regexp.MustCompile(`^[a-f0-9]{5,12}/[a-zA-Z0-9_.'()\[\]-]{1,320}$`)
	ytsSlug   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,179}$`)
)

func publicListing(site string, u *url.URL, via string, fallback bool, hash string) listingRef {
	ref := listingRef{site: site, via: via, fallback: fallback, hash: canonicalHash(hash)}
	if ref.hash == "" || u.ForceQuery {
		return listingRef{}
	}
	switch {
	case (site == "thepiratebay" && u.Host == "thepiratebay.org" && u.Path == "/description.php") ||
		(site == "knaben" && u.Host == "knaben.xyz" && u.Path == "/thepiratebay/description.php"):
		ref.site = "thepiratebay"
		ref.id = u.Query().Get("id")
		if u.RawQuery != "id="+ref.id {
			return listingRef{}
		}
	case u.RawQuery != "":
		return listingRef{}
	case (site == "nyaasi" && u.Host == "nyaa.si" || site == "knaben" && oneOf(u.Host, "nyaa.si", "nyaa.iss.ink")) && strings.HasPrefix(u.Path, "/view/"):
		ref.site = "nyaasi"
		ref.id = strings.TrimPrefix(u.Path, "/view/")
	case site == "therarbg" && u.Host == "therarbg.to" && strings.HasPrefix(u.Path, "/post-detail/"):
		ref.id = strings.TrimSuffix(strings.TrimPrefix(u.Path, "/post-detail/"), "/")
	case site == "yts" && u.Host == "yts.pw" && strings.HasPrefix(u.Path, "/movies/"):
		ref.id = strings.TrimPrefix(u.Path, "/movies/")
	default:
		return listingRef{}
	}
	if ref.publicAddress() == "" {
		return listingRef{}
	}
	return ref
}
func (ref listingRef) publicAddress() string {
	if ref.hash == "" || canonicalHash(ref.hash) != ref.hash {
		return ""
	}
	switch ref.site {
	case "thepiratebay":
		if topicID.MatchString(ref.id) {
			return "https://apibay.org/t.php?id=" + ref.id
		}
	case "nyaasi":
		if topicID.MatchString(ref.id) {
			return "https://nyaa.si/view/" + ref.id
		}
	case "therarbg":
		if rarbgSlug.MatchString(ref.id) && !strings.HasSuffix(ref.id, "/.") && !strings.HasSuffix(ref.id, "/..") {
			return "https://therarbg.to/post-detail/" + ref.id + "/"
		}
	case "yts":
		if ytsSlug.MatchString(ref.id) {
			return "https://yts.pw/movies/" + ref.id
		}
	}
	return ""
}
func bayDescription(body []byte, ref listingRef) (string, string) {
	var v struct {
		ID    json.Number
		Hash  string `json:"info_hash"`
		Descr string
	}
	if json.Unmarshal(body, &v) != nil || v.ID.String() != ref.id || canonicalHash(v.Hash) != ref.hash || ref.hash == "" || len(v.Descr) > 96000 {
		return "", ""
	}
	return v.Descr, ref.hash
}
func hasClass(n *html.Node, k string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), k)
}
func nodeText(n *html.Node) string {
	var s strings.Builder
	for v := range n.Descendants() {
		if v.Type == html.TextNode {
			s.WriteString(v.Data)
			s.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(s.String()), " ")
}

// YTS lists several encodes on the same page. Match the magnet to a
// unique displayed size, then use only that size's technical data.
// Its external subtitle search link says nothing about internal tracks.
func ytsDescription(doc *html.Node, hash string) (string, string) {
	if hash == "" {
		return "", ""
	}
	var size, fields string
	bySize := map[string][]string{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "div" {
			continue
		}
		switch {
		case hasClass(n, "modal-torrent"):
			var match bool
			var label string
			for v := range n.Descendants() {
				if v.Data == "a" && strings.HasPrefix(attr(v, "href"), "magnet:?") {
					if src, err := magnetSource(attr(v, "href")); err == nil && src.Hash == hash {
						match = true
					}
				}
				if v.Data == "p" && hasClass(v, "quality-size") {
					label = nodeText(v)
				}
			}
			if match {
				if size != "" && size != label {
					return "", ""
				}
				size = label
			}
		case hasClass(n, "tech-spec-info"):
			var label, lang, runtime string
			for v := range n.Descendants() {
				if v.Data != "span" || v.Parent == nil || !hasClass(v.Parent, "tech-spec-element") {
					continue
				}
				switch attr(v, "title") {
				case "File Size":
					label = nodeText(v.Parent)
				case "Language":
					lang = nodeText(v.Parent)
				case "Runtime":
					runtime = nodeText(v.Parent)
				}
			}
			bySize[label] = append(bySize[label], "Audio: "+lang+"\nRuntime: "+runtime)
		}
	}
	if size != "" && len(bySize[size]) == 1 {
		fields = bySize[size][0]
	}
	if fields == "" {
		return "", ""
	}
	return fields, hash
}
