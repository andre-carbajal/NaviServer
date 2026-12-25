package addons

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func (m *Manager) downloadToFile(ctx context.Context, rawURL, targetPath string, extraHeaders map[string]string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("download failed (%d): %s", resp.StatusCode, string(body))
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return err
	}
	tmp := targetPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, targetPath)
}

func (m *Manager) doJSON(ctx context.Context, method, endpoint string, body any, headers map[string]string, out any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", m.userAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := m.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("request failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return err
	}
	return nil
}

func sanitizeCategories(categories []string) []string {
	if len(categories) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(categories))
	out := make([]string, 0, len(categories))
	for _, cat := range categories {
		trimmed := strings.TrimSpace(cat)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func normalizeReleaseTypes(types []string) map[ReleaseType]bool {
	if len(types) == 0 {
		return nil
	}
	allowed := make(map[ReleaseType]bool, len(types))
	for _, raw := range types {
		switch ReleaseType(strings.ToLower(strings.TrimSpace(raw))) {
		case ReleaseTypeRelease:
			allowed[ReleaseTypeRelease] = true
		case ReleaseTypeBeta:
			allowed[ReleaseTypeBeta] = true
		case ReleaseTypeAlpha:
			allowed[ReleaseTypeAlpha] = true
		case ReleaseTypeUnknown:
			allowed[ReleaseTypeUnknown] = true
		}
	}
	if len(allowed) == 0 || len(allowed) == 4 {
		return nil
	}
	return allowed
}

func matchesReleaseTypes(rt ReleaseType, allowed map[ReleaseType]bool) bool {
	if len(allowed) == 0 {
		return true
	}
	switch rt {
	case ReleaseTypeRelease, ReleaseTypeBeta, ReleaseTypeAlpha, ReleaseTypeUnknown:
		return allowed[rt]
	default:
		return allowed[ReleaseTypeUnknown]
	}
}

func filterAddonVersionsByReleaseTypes(versions []AddonVersion, allowed map[ReleaseType]bool) []AddonVersion {
	if len(allowed) == 0 {
		return versions
	}
	filtered := make([]AddonVersion, 0, len(versions))
	for _, version := range versions {
		if matchesReleaseTypes(version.ReleaseType, allowed) {
			filtered = append(filtered, version)
		}
	}
	return filtered
}

func modrinthFacets(loaders []string, mcVersion string, categories ...string) string {
	parts := make([]string, 0, len(loaders)+len(categories)+2)
	if mcVersion != "" {
		parts = append(parts, fmt.Sprintf("[\"versions:%s\"]", mcVersion))
	}
	if len(loaders) > 0 {
		loaderFacets := make([]string, 0, len(loaders))
		for _, loader := range loaders {
			loaderFacets = append(loaderFacets, fmt.Sprintf("\"categories:%s\"", loader))
		}
		parts = append(parts, "["+strings.Join(loaderFacets, ",")+"]")
	}
	for _, cat := range sanitizeCategories(categories) {
		parts = append(parts, fmt.Sprintf("[\"categories:%s\"]", cat))
	}
	if shouldRestrictToServerSide(loaders) {
		parts = append(parts, "[\"server_side:required\",\"server_side:optional\"]")
	}
	if len(parts) == 0 {
		return "[]"
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func shouldRestrictToServerSide(loaders []string) bool {
	for _, loader := range loaders {
		switch strings.ToLower(loader) {
		case "fabric", "forge", "neoforge":
			return true
		}
	}
	return false
}

func encodeQuery(value string) string {
	return url.QueryEscape(value)
}
