package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"strings"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/version"
)

var identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
var semver = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:\+[0-9A-Za-z.-]+)?$`)

func repositoryPath(repository string) (string, error) {
	u, e := url.Parse(repository)
	if e != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("expected canonical https GitHub repository URL")
	}
	p := strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	parts := strings.Split(p, "/")
	if len(parts) != 2 || !identifier.MatchString(strings.ToLower(parts[0])) || !identifier.MatchString(strings.ToLower(parts[1])) {
		return "", errors.New("invalid GitHub repository")
	}
	return p, nil
}

type releaseAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	APIURL string `json:"url"`
}

type release struct {
	Tag        string         `json:"tag_name"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
}

func (m *Manager) fetch(ctx context.Context, address string, limit int64, accept string) ([]byte, error) {
	return m.fetchWithProgress(ctx, address, limit, accept, nil)
}

func (m *Manager) fetchWithProgress(ctx context.Context, address string, limit int64, accept string, onProgress func(readBytes, totalBytes int64)) ([]byte, error) {
	u, e := url.Parse(address)
	if e != nil {
		return nil, errors.New("invalid download URL")
	}
	if u.Scheme != "https" && !strings.HasPrefix(m.APIBase, "http://127.0.0.1:") {
		return nil, errors.New("HTTPS required")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "NaviServer-plugin-manager")
	m.mu.Lock()
	token := m.token
	m.mu.Unlock()
	api, _ := url.Parse(m.APIBase)
	if token != "" && u.Host == api.Host {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, e := m.Client.Do(req)
	if e != nil {
		return nil, errors.New("plugin download request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("plugin download HTTP %d", resp.StatusCode)
	}
	var reader io.Reader = io.LimitReader(resp.Body, limit+1)
	if onProgress != nil {
		total := resp.ContentLength
		reader = &progressReader{reader: reader, total: total, onProgress: onProgress}
	}
	b, e := io.ReadAll(reader)
	if e != nil {
		return nil, errors.New("plugin download read failed")
	}
	if int64(len(b)) > limit {
		return nil, errors.New("plugin download exceeds limit")
	}
	return b, nil
}

type progressReader struct {
	reader     io.Reader
	total      int64
	read       int64
	onProgress func(readBytes, totalBytes int64)
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.reader.Read(buf)
	if n > 0 {
		p.read += int64(n)
		p.onProgress(p.read, p.total)
	}
	return n, err
}

func (m *Manager) resolve(ctx context.Context, repo, version string) (release, error) {
	p, e := repositoryPath(repo)
	if e != nil {
		return release{}, e
	}
	suffix := "latest"
	if version != "" {
		if !sdk.VersionMatches(strings.TrimPrefix(version, "v"), "*") {
			return release{}, errors.New("semantic version required")
		}
		suffix = "tags/" + url.PathEscape(version)
	}
	b, e := m.fetch(ctx, m.APIBase+"/repos/"+p+"/releases/"+suffix, 2<<20, "application/vnd.github+json")
	if e != nil {
		return release{}, e
	}
	var r release
	if e = json.Unmarshal(b, &r); e != nil {
		return r, e
	}
	if r.Draft || !sdk.VersionMatches(strings.TrimPrefix(r.Tag, "v"), "*") || version == "" && (r.Prerelease || !semver.MatchString(r.Tag)) {
		return r, errors.New("eligible release required; prerelease selection must be explicit")
	}
	return r, nil
}

func assetURL(a releaseAsset) string {
	if a.APIURL != "" {
		return a.APIURL
	}
	return a.URL
}

func packageAssets(rel release) (releaseAsset, releaseAsset, error) {
	var packageAsset, checksumAsset releaseAsset
	version := strings.TrimPrefix(rel.Tag, "v")
	suffix := "_" + version + "_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"
	packageCount := 0
	for _, asset := range rel.Assets {
		if strings.HasSuffix(asset.Name, suffix) {
			packageAsset = asset
			packageCount++
		}
	}
	if packageCount != 1 {
		return releaseAsset{}, releaseAsset{}, errors.New("release must contain exactly one package for this version and host")
	}
	checksumCount := 0
	for _, asset := range rel.Assets {
		if asset.Name == packageAsset.Name+".sha256" {
			checksumAsset = asset
			checksumCount++
		}
	}
	if checksumCount != 1 {
		return releaseAsset{}, releaseAsset{}, errors.New("package must contain exactly one SHA256 companion")
	}
	return packageAsset, checksumAsset, nil
}

func newerVersion(old, next string) bool {
	oldVersion, nextVersion := strings.TrimPrefix(old, "v"), strings.TrimPrefix(next, "v")
	if !sdk.VersionMatches(oldVersion, "*") || !sdk.VersionMatches(nextVersion, "*") {
		return false
	}
	a, b := semver.FindStringSubmatch(old), semver.FindStringSubmatch(next)
	if len(a) != 4 || len(b) != 4 || a[1] != b[1] {
		return false
	}
	for i := 2; i < 4; i++ {
		if cmp := version.CompareBestEffort(a[i], b[i]); cmp != 0 {
			return cmp < 0
		}
	}
	return false
}
