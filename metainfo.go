package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"strconv"
)

// Recover the identity before adding a .torrent. Sending an upload to a
// running engine without checking the hash first could replace someone
// else's metadata. The BitTorrent v1 ID uses the original encoded info
// dictionary, including fields TAKT doesn't understand.
func torrentHash(data []byte) (string, error) {
	bad := errors.New("Unrecognized .torrent file")
	if len(data) < 3 || len(data) > torrentLimit || data[0] != 'd' {
		return "", bad
	}
	i := 1
	var info []byte
	for i < len(data) && data[i] != 'e' {
		key, end, ok := bstring(data, i)
		if !ok || end >= len(data) {
			return "", bad
		}
		i, ok = skipValue(data, end, 0)
		if !ok {
			return "", bad
		}
		if bytes.Equal(key, []byte("info")) {
			if info != nil || data[end] != 'd' || i-end < 3 {
				return "", bad
			}
			info = data[end:i]
		}
	}
	if i+1 != len(data) || info == nil {
		return "", bad
	}
	digest := sha1.Sum(info)
	return hex.EncodeToString(digest[:]), nil
}

// Keep memory bounded by the upload limit, never by lengths in the file.
func bstring(b []byte, i int) ([]byte, int, bool) {
	start := i
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		i++
	}
	if start == i || i == len(b) || b[i] != ':' {
		return nil, 0, false
	}
	length, err := strconv.Atoi(string(b[start:i]))
	i++
	if err != nil || length > len(b)-i {
		return nil, 0, false
	}
	return b[i : i+length], i + length, true
}
func skipValue(b []byte, i, depth int) (int, bool) {
	if depth > 64 || i >= len(b) {
		return 0, false
	}
	switch b[i] {
	case 'i':
		i++
		if i < len(b) && b[i] == '-' {
			i++
		}
		start := i
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
		return i + 1, start < i && i < len(b) && b[i] == 'e'
	case 'l', 'd':
		dict := b[i] == 'd'
		i++
		for i < len(b) && b[i] != 'e' {
			var ok bool
			if dict {
				_, i, ok = bstring(b, i)
				if !ok {
					return 0, false
				}
			}
			i, ok = skipValue(b, i, depth+1)
			if !ok {
				return 0, false
			}
		}
		return i + 1, i < len(b)
	default:
		_, end, ok := bstring(b, i)
		return end, ok
	}
}
