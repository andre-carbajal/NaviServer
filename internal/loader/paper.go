package loader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"naviserver/internal/domain"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const PaperAPIURL = "https://fill.papermc.io/v3/projects/paper"

var paperAPIURL = PaperAPIURL

type PaperVersionsResponse struct {
	Versions map[string][]string `json:"versions"`
}

type paperBuildDownload struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Checksums struct {
		SHA256 string `json:"sha256"`
	} `json:"checksums"`
}

type paperBuild struct {
	ID        int                           `json:"id"`
	Channel   string                        `json:"channel"`
	Downloads map[string]paperBuildDownload `json:"downloads"`
}

type PaperLoader struct{ Context context.Context }

func NewPaperLoader() *PaperLoader {
	return &PaperLoader{}
}

func (l *PaperLoader) GetSupportedVersions(options LoaderOptions) ([]string, error) {
	return l.getVersions()
}

func (l *PaperLoader) GetMetadata(options LoaderOptions) (*LoaderMetadata, error) {
	versions, err := l.getVersions()
	if err != nil {
		return nil, err
	}
	latest := ""
	if len(versions) > 0 {
		latest = versions[0]
	}
	md := &LoaderMetadata{
		LatestVersion:     latest,
		MinecraftVersions: versions,
	}
	if options.MCVersion != "" {
		builds, err := l.getBuilds(options.MCVersion, options.IncludeUnstable)
		if err == nil {
			md.BuildVersions = builds
		}
		return md, nil
	}
	for i := 0; i < len(versions) && i < 10; i++ {
		builds, err := l.getBuilds(versions[i], options.IncludeUnstable)
		if err == nil && len(builds) > 0 {
			md.LatestVersion = versions[i]
			md.BuildVersions = builds
			if !options.IncludeUnstable {
				md.MinecraftVersions = versions[i:]
			}
			return md, nil
		}
	}
	return md, nil
}

func (l *PaperLoader) Load(options LoaderOptions, destDir string, progressChan chan<- domain.ProgressEvent) (string, error) {
	versions, err := l.getVersions()
	if err != nil {
		return "", fmt.Errorf("error getting Paper versions: %w", err)
	}
	if len(versions) == 0 {
		return "", fmt.Errorf("no Paper versions found")
	}

	versionID := options.MCVersion
	if versionID == "" {
		for i := 0; i < len(versions) && i < 10; i++ {
			builds, buildErr := l.getBuildDetails(versions[i])
			if buildErr == nil && len(paperBuildsForOptions(builds, options.IncludeUnstable)) > 0 {
				versionID = versions[i]
				break
			}
		}
		if versionID == "" {
			versionID = versions[0]
		}
	}
	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: fmt.Sprintf("Searching for version %s...", versionID)}
	}

	versionExists := false
	for _, v := range versions {
		if v == versionID {
			versionExists = true
			break
		}
	}

	if !versionExists {
		return "", fmt.Errorf("version %s not found in Paper", versionID)
	}

	builds, err := l.getBuildDetails(versionID)
	if err != nil {
		return "", fmt.Errorf("error getting Paper builds: %w", err)
	}
	builds = paperBuildsForOptions(builds, options.IncludeUnstable)
	if len(builds) == 0 {
		return "", fmt.Errorf("no compatible builds found for version %s", versionID)
	}

	selectedBuild := options.BuildVersion
	if selectedBuild == "" {
		if progressChan != nil {
			progressChan <- domain.ProgressEvent{Message: "Getting latest build..."}
		}
		selectedBuild = fmt.Sprintf("%d", builds[0].ID)
	}

	var build *paperBuild
	for i := range builds {
		if fmt.Sprintf("%d", builds[i].ID) == selectedBuild {
			build = &builds[i]
			break
		}
	}
	if build == nil {
		return "", fmt.Errorf("invalid Paper build version: %s", selectedBuild)
	}

	download, ok := build.Downloads["server:default"]
	if !ok || strings.TrimSpace(download.URL) == "" {
		return "", fmt.Errorf("paper build %s does not provide a server download", selectedBuild)
	}
	if !validSHA256(download.Checksums.SHA256) {
		return "", fmt.Errorf("paper build %s does not provide a valid SHA-256 checksum", selectedBuild)
	}

	finalPath := filepath.Join(destDir, "server.jar")
	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: fmt.Sprintf("Downloading Paper server.jar from: %s", download.URL)}
	}

	err = l.downloadFile(download.URL, finalPath, download.Checksums.SHA256, progressChan)
	if err != nil {
		return "", err
	}

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: "Installation completed.", Progress: 100}
	}
	return versionID, nil
}

func (l *PaperLoader) getVersions() ([]string, error) {
	resp, err := requestGet(l.Context, paperAPIURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API responded with status %d", resp.StatusCode)
	}

	var response PaperVersionsResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, err
	}

	return stablePaperVersions(response.Versions), nil
}

func stablePaperVersions(groups map[string][]string) []string {
	seen := make(map[string]bool)
	versions := make([]string, 0)
	for _, groupedVersions := range groups {
		for _, version := range groupedVersions {
			if strings.Contains(version, "-") || seen[version] {
				continue
			}
			versions = append(versions, version)
			seen[version] = true
		}
	}
	SortVersions(versions)
	return versions
}

func (l *PaperLoader) getBuilds(version string, includeUnstable bool) ([]string, error) {
	builds, err := l.getBuildDetails(version)
	if err != nil {
		return nil, err
	}
	builds = paperBuildsForOptions(builds, includeUnstable)
	if len(builds) == 0 {
		return nil, fmt.Errorf("no compatible builds found for version %s", version)
	}
	buildVersions := make([]string, 0, len(builds))
	for _, build := range builds {
		buildVersions = append(buildVersions, fmt.Sprintf("%d", build.ID))
	}
	return buildVersions, nil
}

func paperBuildsForOptions(builds []paperBuild, includeUnstable bool) []paperBuild {
	if includeUnstable {
		return builds
	}
	return stablePaperBuilds(builds)
}

func stablePaperBuilds(builds []paperBuild) []paperBuild {
	stable := make([]paperBuild, 0, len(builds))
	for _, build := range builds {
		if build.Channel == "STABLE" {
			stable = append(stable, build)
		}
	}
	return stable
}

func validSHA256(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (l *PaperLoader) getBuildDetails(version string) ([]paperBuild, error) {
	url := fmt.Sprintf("%s/versions/%s/builds", paperAPIURL, version)
	resp, err := requestGet(l.Context, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API responded with status %d", resp.StatusCode)
	}

	builds := make([]paperBuild, 0)
	if err := json.NewDecoder(resp.Body).Decode(&builds); err != nil {
		return nil, err
	}
	return builds, nil
}

func (l *PaperLoader) downloadFile(url string, dest string, checksum string, progressChan chan<- domain.ProgressEvent) error {
	if !validSHA256(checksum) {
		return fmt.Errorf("invalid Paper SHA-256 checksum")
	}
	resp, err := requestGet(l.Context, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("error downloading file: status %d", resp.StatusCode)
	}

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: "Starting download..."}
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			_ = out.Close()
			_ = os.Remove(dest)
		}
	}()

	progressReader := &ProgressReader{
		Reader:       resp.Body,
		Total:        resp.ContentLength,
		ProgressChan: progressChan,
		Message:      "Downloading Paper server.jar",
	}
	hash := sha256.New()
	if _, err = io.Copy(io.MultiWriter(out, hash), progressReader); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	if !strings.EqualFold(checksum, hex.EncodeToString(hash.Sum(nil))) {
		return fmt.Errorf("Paper server download SHA-256 mismatch")
	}
	keep = true
	return nil
}
