package addons

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type modrinthDependency struct {
	VersionID      string `json:"version_id"`
	ProjectID      string `json:"project_id"`
	FileName       string `json:"file_name"`
	DependencyType string `json:"dependency_type"`
}

type modrinthFile struct {
	Hashes  map[string]string `json:"hashes"`
	URL     string            `json:"url"`
	Name    string            `json:"filename"`
	Primary bool              `json:"primary"`
}

type modrinthVersion struct {
	VersionID     string               `json:"id"`
	ProjectID     string               `json:"project_id"`
	VersionName   string               `json:"name"`
	VersionNumber string               `json:"version_number"`
	VersionType   string               `json:"version_type"`
	DatePublished string               `json:"date_published"`
	Files         []modrinthFile       `json:"files"`
	Dependencies  []modrinthDependency `json:"dependencies"`
	ProjectTitle  string               `json:"project_title"`
	ProjectSlug   string               `json:"project_slug"`
}

func (v modrinthVersion) PrimaryFileURL() string {
	for _, file := range v.Files {
		if file.Primary && file.URL != "" {
			return file.URL
		}
	}
	if len(v.Files) > 0 {
		return v.Files[0].URL
	}
	return ""
}

func (v modrinthVersion) PrimaryFilename() string {
	for _, file := range v.Files {
		if file.Primary && file.Name != "" {
			return file.Name
		}
	}
	if len(v.Files) > 0 {
		return v.Files[0].Name
	}
	return ""
}

type modrinthSearchResponse struct {
	Hits []struct {
		ProjectID   string   `json:"project_id"`
		Slug        string   `json:"slug"`
		Title       string   `json:"title"`
		Author      string   `json:"author"`
		Description string   `json:"description"`
		IconURL     string   `json:"icon_url"`
		Downloads   int64    `json:"downloads"`
		LatestID    string   `json:"latest_version"`
		ProjectType string   `json:"project_type"`
		Categories  []string `json:"categories"`
	} `json:"hits"`
	Offset    int `json:"offset"`
	Limit     int `json:"limit"`
	TotalHits int `json:"total_hits"`
}

func (m *Manager) modrinthVersionsFromHashes(ctx context.Context, items []scannedAddonFile) (map[string]modrinthVersion, error) {
	if len(items) == 0 {
		return map[string]modrinthVersion{}, nil
	}
	hashes := make([]string, 0, len(items))
	for _, item := range items {
		hashes = append(hashes, item.sha1)
	}
	body := map[string]any{
		"hashes":    hashes,
		"algorithm": "sha1",
	}
	response := map[string]modrinthVersion{}
	if err := m.doJSON(ctx, http.MethodPost, modrinthBaseURL+"/version_files", body, nil, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func (m *Manager) modrinthLatestFromHashes(ctx context.Context, items []scannedAddonFile, loaders []string, versions []string) (map[string]modrinthVersion, error) {
	if len(items) == 0 {
		return map[string]modrinthVersion{}, nil
	}
	hashes := make([]string, 0, len(items))
	for _, item := range items {
		hashes = append(hashes, item.sha1)
	}
	body := map[string]any{
		"hashes":        hashes,
		"algorithm":     "sha1",
		"loaders":       loaders,
		"game_versions": versions,
	}
	response := map[string]modrinthVersion{}
	if err := m.doJSON(ctx, http.MethodPost, modrinthBaseURL+"/version_files/update", body, nil, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func (m *Manager) resolveModrinthVersion(ctx context.Context, projectID, versionID string, loaders []string, mcVersion string) (*modrinthVersion, error) {
	if strings.TrimSpace(versionID) != "" {
		var version modrinthVersion
		if err := m.doJSON(ctx, http.MethodGet, modrinthBaseURL+"/version/"+versionID, nil, nil, &version); err != nil {
			return nil, err
		}
		return &version, nil
	}

	versions, err := m.listModrinthVersions(ctx, projectID, loaders, mcVersion)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, nil
	}
	sort.Slice(versions, func(i, j int) bool {
		return versions[i].DatePublished > versions[j].DatePublished
	})
	return &versions[0], nil
}

func (m *Manager) listModrinthVersions(ctx context.Context, projectID string, loaders []string, mcVersion string) ([]modrinthVersion, error) {
	query := fmt.Sprintf(
		"%s/project/%s/version?loaders=%s&game_versions=%s",
		modrinthBaseURL,
		projectID,
		encodeQuery("["+quoteCSV(loaders)+"]"),
		encodeQuery(fmt.Sprintf("[\"%s\"]", mcVersion)),
	)
	versions := make([]modrinthVersion, 0)
	if err := m.doJSON(ctx, http.MethodGet, query, nil, nil, &versions); err != nil {
		return nil, err
	}
	sort.Slice(versions, func(i, j int) bool {
		return versions[i].DatePublished > versions[j].DatePublished
	})
	return versions, nil
}

func quoteCSV(items []string) string {
	quoted := make([]string, 0, len(items))
	for _, item := range items {
		quoted = append(quoted, fmt.Sprintf("\"%s\"", item))
	}
	return strings.Join(quoted, ",")
}

func (m *Manager) searchModrinth(
	ctx context.Context,
	query string,
	loaders []string,
	mcVersion string,
	categories []string,
	releaseTypes map[ReleaseType]bool,
	offset,
	limit int,
) ([]SearchResult, bool, error) {
	trimmedQuery := strings.TrimSpace(query)
	endpoint := modrinthSearchEndpoint(query, loaders, mcVersion, offset, limit, categories...)
	var response modrinthSearchResponse
	if err := m.doJSON(ctx, http.MethodGet, endpoint, nil, nil, &response); err != nil {
		return nil, false, err
	}

	type hitEntry struct {
		result SearchResult
		keep   bool
	}
	entries := make([]hitEntry, len(response.Hits))
	needsVersionLookup := trimmedQuery != "" || len(releaseTypes) > 0

	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)

	for idx, hit := range response.Hits {
		if hit.ProjectType != "mod" && hit.ProjectType != "plugin" {
			continue
		}
		searchResult := SearchResult{
			Source:      AddonSourceModrinth,
			ProjectID:   hit.ProjectID,
			ProjectSlug: hit.Slug,
			ProjectName: hit.Title,
			AuthorName:  hit.Author,
			Description: hit.Description,
			ProjectURL:  "https://modrinth.com/project/" + hit.Slug,
			IconURL:     hit.IconURL,
			Downloads:   hit.Downloads,
		}
		if !needsVersionLookup && hit.LatestID != "" {
			searchResult.Latest = &AddonVersion{
				VersionID:    hit.LatestID,
				VersionName:  "Latest compatible",
				VersionLabel: "latest",
				ReleaseType:  ReleaseTypeRelease,
				Source:       AddonSourceModrinth,
			}
			entries[idx] = hitEntry{result: searchResult, keep: true}
			continue
		}

		wg.Add(1)
		go func(i int, hProjectID string, base SearchResult) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			versions, _ := m.listModrinthVersions(ctx, hProjectID, loaders, mcVersion)
			mapped := filterAddonVersionsByReleaseTypes(mapModrinthVersions(versions), releaseTypes)
			if len(releaseTypes) > 0 && len(mapped) == 0 {
				return
			}
			for vi, ver := range mapped {
				if vi == 0 {
					vCopy := ver
					base.Latest = &vCopy
				}
				base.Versions = append(base.Versions, ver)
				if vi >= 14 {
					break
				}
			}
			entries[i] = hitEntry{result: base, keep: true}
		}(idx, hit.ProjectID, searchResult)
	}
	wg.Wait()

	results := make([]SearchResult, 0, len(response.Hits))
	for _, entry := range entries {
		if entry.keep {
			results = append(results, entry.result)
		}
	}
	hasMore := false
	if response.TotalHits > 0 {
		hasMore = response.Offset+len(response.Hits) < response.TotalHits
	} else {
		hasMore = len(response.Hits) >= limit
	}
	return results, hasMore, nil
}

func modrinthSearchEndpoint(
	query string,
	loaders []string,
	mcVersion string,
	offset,
	limit int,
	categories ...string,
) string {
	values := url.Values{}
	values.Set("limit", strconv.Itoa(limit))
	values.Set("offset", strconv.Itoa(offset))
	values.Set("facets", modrinthFacets(loaders, mcVersion, categories...))

	if strings.TrimSpace(query) == "" {
		values.Set("query", "")
		values.Set("index", "downloads")
	} else {
		values.Set("query", query)
	}

	return fmt.Sprintf("%s/search?%s", modrinthBaseURL, values.Encode())
}

func mapModrinthReleaseType(value string) ReleaseType {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "release":
		return ReleaseTypeRelease
	case "beta":
		return ReleaseTypeBeta
	case "alpha":
		return ReleaseTypeAlpha
	default:
		return ReleaseTypeUnknown
	}
}

func mapModrinthVersions(versions []modrinthVersion) []AddonVersion {
	mapped := make([]AddonVersion, 0, len(versions))
	for _, version := range versions {
		mapped = append(mapped, AddonVersion{
			VersionID:    version.VersionID,
			VersionName:  version.VersionName,
			VersionLabel: version.VersionNumber,
			ReleaseType:  mapModrinthReleaseType(version.VersionType),
			PublishedAt:  version.DatePublished,
			DownloadURL:  version.PrimaryFileURL(),
			Filename:     version.PrimaryFilename(),
			Source:       AddonSourceModrinth,
		})
	}
	return mapped
}

type modrinthCategoryTag struct {
	Name        string `json:"name"`
	ProjectType string `json:"project_type"`
	Header      string `json:"header"`
}

func formatCategoryLabel(slug string) string {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "worldgen":
		return "World Gen"
	case "game-mechanics":
		return "Game Mechanics"
	case "cursed":
		return "Cursed"
	case "mobs":
		return "Mobs"
	case "economy":
		return "Economy"
	case "minigame":
		return "Minigame"
	}
	parts := strings.FieldsFunc(slug, func(r rune) bool {
		return r == '-' || r == '_'
	})
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + strings.ToLower(part[1:])
	}
	return strings.Join(parts, " ")
}

func (m *Manager) listModrinthCategories(ctx context.Context, addonType AddonType) ([]AddonCategory, error) {
	var tags []modrinthCategoryTag
	if err := m.doJSON(ctx, http.MethodGet, modrinthBaseURL+"/tag/category", nil, nil, &tags); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(tags))
	categories := make([]AddonCategory, 0, len(tags))
	for _, tag := range tags {
		if strings.ToLower(strings.TrimSpace(tag.Header)) != "categories" {
			continue
		}
		pt := strings.ToLower(strings.TrimSpace(tag.ProjectType))
		if pt != "mod" && !(addonType == AddonTypePlugin && pt == "plugin") {
			continue
		}
		slug := strings.TrimSpace(tag.Name)
		if slug == "" {
			continue
		}
		if _, exists := seen[slug]; exists {
			continue
		}
		seen[slug] = struct{}{}
		categories = append(categories, AddonCategory{
			ID:   slug,
			Name: formatCategoryLabel(slug),
			Slug: slug,
		})
	}
	sort.Slice(categories, func(i, j int) bool {
		return strings.ToLower(categories[i].Name) < strings.ToLower(categories[j].Name)
	})
	return categories, nil
}

func (m *Manager) getModrinthProjectIcon(ctx context.Context, projectID string) (string, error) {
	var response struct {
		IconURL string `json:"icon_url"`
	}
	if err := m.doJSON(
		ctx,
		http.MethodGet,
		modrinthBaseURL+"/project/"+projectID,
		nil,
		nil,
		&response,
	); err != nil {
		return "", err
	}
	return response.IconURL, nil
}
