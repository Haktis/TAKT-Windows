package main

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// GitHub's numeric repository ID survives a rename. Never read a download
// URL from a release description, the browser, or a saved setting.
const releaseAPI = "https://api.github.com/repositories/1515556249/releases"
const packageName = "TAKT-Windows-x64.zip"
const maxPackage = 768 << 20

//go:embed windows/version.txt
var buildTag string

//go:embed windows/update.pub
var updateKey []byte

type releaseAsset struct {
	ID                  int64
	Name, Digest, State string
	Size                int64
}
type publishedBuild struct {
	Tag    string `json:"tag_name"`
	Draft  bool
	Assets []releaseAsset
}
type upgrade struct {
	version            string
	archive, signature releaseAsset
}

func currentVersion() string { return strings.TrimSpace(buildTag) }

func newestRelease(list []publishedBuild, installed string) *upgrade {
	var next *upgrade
	for _, r := range list {
		if r.Draft || !semver.IsValid(r.Tag) || r.Tag != semver.Canonical(r.Tag) || len(r.Tag) > 56 ||
			semver.Compare(r.Tag, installed) <= 0 || (next != nil && semver.Compare(r.Tag, next.version) <= 0) {
			continue
		}
		v := &upgrade{version: r.Tag}
		for _, file := range r.Assets {
			if file.State != "uploaded" || file.ID <= 0 {
				continue
			}
			switch file.Name {
			case packageName:
				v.archive = file
			case packageName + ".sig":
				v.signature = file
			}
		}
		if v.archive.Size > 0 && v.archive.Size <= maxPackage && v.signature.Size == ed25519.SignatureSize {
			next = v
		}
	}
	return next
}

func updateHTTP(p *portableSettings) *http.Client {
	c := p.client(false)
	c.Timeout = 0 // The caller limits the check and the full download separately.
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil ||
			!oneOf(req.URL.Host, "api.github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github.com") {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return c
}

func releaseBody(ctx context.Context, c *http.Client, id int64) (io.ReadCloser, error) {
	path, accept := releaseAPI+"?per_page=30", "application/vnd.github+json"
	if id > 0 {
		path = fmt.Sprintf("%s/assets/%d", releaseAPI, id)
		accept = "application/octet-stream"
	}
	req, err := http.NewRequestWithContext(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "TAKT-Windows/"+currentVersion())
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("release response %d", res.StatusCode)
	}
	return res.Body, nil
}

func (v *upgrade) authenticated(sig []byte) bool {
	key, _ := pem.Decode(updateKey)
	if key == nil {
		return false
	}
	raw, err := x509.ParsePKIXPublicKey(key.Bytes)
	pub, ok := raw.(ed25519.PublicKey)
	sum, valid := strings.CutPrefix(v.archive.Digest, "sha256:")
	data, decodeErr := hex.DecodeString(sum)
	if err != nil || !ok || !valid || decodeErr != nil || len(data) != sha256.Size {
		return false
	}
	payload := packageName + "\n" + v.version + "\n" + sum + "\n"
	return ed25519.Verify(pub, []byte(payload), sig)
}

func checkRelease(ctx context.Context, c *http.Client, installed string) (*upgrade, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	reader, err := releaseBody(ctx, c, 0)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	var list []publishedBuild
	if err = json.NewDecoder(io.LimitReader(reader, 5<<20)).Decode(&list); err != nil {
		return nil, err
	}
	next := newestRelease(list, installed)
	if next == nil {
		return nil, nil
	}
	s, err := releaseBody(ctx, c, next.signature.ID)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	sig, err := io.ReadAll(io.LimitReader(s, ed25519.SignatureSize+1))
	if err != nil || !next.authenticated(sig) {
		return nil, errors.New("release signature rejected")
	}
	return next, nil
}

type downloadMeter struct {
	size, got int64
	report    func(int)
}

func (m *downloadMeter) Write(b []byte) (int, error) {
	prev := m.got * 100 / m.size
	m.got += int64(len(b))
	if pct := m.got * 100 / m.size; pct != prev {
		m.report(int(pct))
	}
	return len(b), nil
}

func (v *upgrade) download(ctx context.Context, c *http.Client, root string, progress func(int)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	body, err := releaseBody(ctx, c, v.archive.ID)
	if err != nil {
		return "", err
	}
	defer body.Close()
	stage, err := os.MkdirTemp(root, ".takt-update-")
	if err != nil {
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(stage)
		}
	}()
	archive := filepath.Join(stage, "update.zip")
	f, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	meter := &downloadMeter{size: v.archive.Size, report: progress}
	n, err := io.Copy(io.MultiWriter(f, hash, meter), io.LimitReader(body, v.archive.Size+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil || n != v.archive.Size || "sha256:"+hex.EncodeToString(hash.Sum(nil)) != v.archive.Digest {
		return "", errors.New("incomplete or invalid update")
	}
	if err = unpackUpdate(ctx, archive, stage); err != nil {
		return "", err
	}
	if err = os.Remove(archive); err != nil {
		return "", err
	}
	ok = true
	return stage, nil
}

// Only the distribution files are replaceable. User data and unrelated files
// stay in place, even when upgrading a folder with extra content.
var managedFiles = []string{"runtime", "licenses", "README.md", "CHANGELOG.md", "TAKT.exe"}

func unpackUpdate(ctx context.Context, archive, stage string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	remaining := int64(2 << 30)
	for _, file := range z.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name, prefixed := strings.CutPrefix(file.Name, "TAKT/")
		top, _, child := strings.Cut(name, "/")
		if !prefixed || !fs.ValidPath(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, ":\\") ||
			!oneOf(top, managedFiles...) || child != oneOf(top, "runtime", "licenses") || !file.Mode().IsRegular() ||
			file.UncompressedSize64 > uint64(remaining) {
			return errors.New("unexpected update content")
		}
		dest := filepath.Join(stage, "TAKT", filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		r, e := file.Open()
		if e != nil {
			return e
		}
		f, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if e != nil {
			r.Close()
			return e
		}
		n, e := io.Copy(f, io.LimitReader(r, remaining+1))
		r.Close()
		if e2 := f.Close(); e == nil {
			e = e2
		}
		if e != nil || n > remaining {
			return errors.New("update extraction failed")
		}
		remaining -= n
	}
	for _, name := range append([]string{"runtime/media/mpv.exe", "runtime/TorrServer.exe", "runtime/Jackett/JackettConsole.exe"}, managedFiles...) {
		info, err := os.Stat(filepath.Join(stage, "TAKT", name))
		if err != nil || info.IsDir() != oneOf(name, "runtime", "licenses") {
			return errors.New("incomplete update")
		}
	}
	return nil
}
