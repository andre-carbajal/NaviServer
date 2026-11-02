package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"naviserver/internal/domain"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const NeoForgeAPIURL = "https://maven.neoforged.net/api/maven/versions/releases/net%2Fneoforged%2Fneoforge"

type NeoForgeLoader struct {
	Context context.Context
	APIURL  string
}

func (l *NeoForgeLoader) apiURL() string {
	if l.APIURL != "" {
		return l.APIURL
	}
	return NeoForgeAPIURL
}
func neoForgeUnstable(version string) bool {
	version = strings.ToLower(version)
	return strings.HasPrefix(version, "0.") || strings.Contains(version, "snapshot") || strings.Contains(version, "alpha") || strings.Contains(version, "beta") || strings.Contains(version, "-rc")
}
func NewNeoForgeLoader() *NeoForgeLoader {
	return &NeoForgeLoader{}
}

type NeoForgeVersionsResponse struct {
	Versions []string `json:"versions"`
}

func (l *NeoForgeLoader) getSupportedVersions(includeUnstable bool) ([]string, error) {
	resp, err := requestGet(l.Context, l.apiURL())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API responded with status %d", resp.StatusCode)
	}

	var response NeoForgeVersionsResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, err
	}

	var versionsList []string
	seen := make(map[string]bool)

	for _, version := range response.Versions {
		if !includeUnstable && neoForgeUnstable(version) {
			continue
		}

		parts := strings.Split(version, ".")
		if len(parts) >= 2 {
			majorNum := parts[0]
			var formatted string

			if majorNum == "20" || majorNum == "21" {
				formatted = fmt.Sprintf("1.%s.%s", majorNum, parts[1])
			} else {
				if len(parts) >= 3 {
					formatted = fmt.Sprintf("%s.%s.%s", majorNum, parts[1], parts[2])
				} else {
					formatted = fmt.Sprintf("%s.%s", majorNum, parts[1])
				}
			}

			if !seen[formatted] {
				versionsList = append(versionsList, formatted)
				seen[formatted] = true
			}
		}
	}

	SortVersions(versionsList)
	return versionsList, nil
}

func (l *NeoForgeLoader) GetSupportedVersions(options LoaderOptions) ([]string, error) {
	return l.getSupportedVersions(options.IncludeUnstable)
}

func (l *NeoForgeLoader) GetMetadata(options LoaderOptions) (*LoaderMetadata, error) {
	versions, err := l.getSupportedVersions(options.IncludeUnstable)
	if err != nil {
		return nil, err
	}
	md := &LoaderMetadata{MinecraftVersions: versions}
	if len(versions) > 0 {
		md.LatestVersion = versions[0]
	}
	target := options.MCVersion
	if target == "" && len(versions) > 0 {
		target = versions[0]
	}
	if target != "" {
		md.LoaderVersions, _ = l.getLoaderVersions(target, options.IncludeUnstable)
	}
	return md, nil
}

func (l *NeoForgeLoader) getLoaderVersions(minecraftVersion string, includeUnstable bool) ([]string, error) {
	resp, err := requestGet(l.Context, l.apiURL())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API responded with status %d", resp.StatusCode)
	}

	var response NeoForgeVersionsResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, err
	}

	var loaderVersionsList []string
	parts := strings.Split(minecraftVersion, ".")

	if len(parts) >= 3 {
		if parts[0] == "1" && (parts[1] == "20" || parts[1] == "21") {
			versionPrefix := parts[1] + "." + parts[2] + "."

			for _, version := range response.Versions {
				if strings.HasPrefix(version, versionPrefix) && (includeUnstable || !neoForgeUnstable(version)) {
					loaderVersionsList = append(loaderVersionsList, version)
				}
			}
		} else {
			versionPrefix := parts[0] + "." + parts[1] + "." + parts[2] + "."

			for _, version := range response.Versions {
				if strings.HasPrefix(version, versionPrefix) && (includeUnstable || !neoForgeUnstable(version)) {
					loaderVersionsList = append(loaderVersionsList, version)
				}
			}
		}
	} else if len(parts) == 2 {
		if parts[0] == "1" && (parts[1] == "20" || parts[1] == "21") {
			versionPrefix := parts[1] + ".0."

			for _, version := range response.Versions {
				if strings.HasPrefix(version, versionPrefix) && (includeUnstable || !neoForgeUnstable(version)) {
					loaderVersionsList = append(loaderVersionsList, version)
				}
			}
		} else {
			versionPrefix := parts[0] + "." + parts[1] + "."

			for _, version := range response.Versions {
				if strings.HasPrefix(version, versionPrefix) && (includeUnstable || !neoForgeUnstable(version)) {
					loaderVersionsList = append(loaderVersionsList, version)
				}
			}
		}
	}

	SortVersions(loaderVersionsList)
	return loaderVersionsList, nil
}

func (l *NeoForgeLoader) Load(options LoaderOptions, destDir string, progressChan chan<- domain.ProgressEvent) (string, error) {
	versionID := options.MCVersion
	if versionID == "" {
		versions, err := l.getSupportedVersions(options.IncludeUnstable)
		if err != nil || len(versions) == 0 {
			return "", fmt.Errorf("error getting NeoForge versions: %w", err)
		}
		versionID = versions[0]
	}
	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: fmt.Sprintf("Searching for version %s...", versionID)}
	}

	supportedVersions, err := l.getSupportedVersions(options.IncludeUnstable)
	if err != nil {
		return "", fmt.Errorf("error getting NeoForge versions: %w", err)
	}

	versionExists := false
	for _, v := range supportedVersions {
		if v == versionID {
			versionExists = true
			break
		}
	}

	if !versionExists {
		return "", fmt.Errorf("version %s not found in NeoForge", versionID)
	}

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: "Getting loader versions..."}
	}
	loaderVersions, err := l.getLoaderVersions(versionID, options.IncludeUnstable)
	if err != nil {
		return "", fmt.Errorf("error getting NeoForge loader versions: %w", err)
	}
	if len(loaderVersions) == 0 {
		return "", fmt.Errorf("no loader versions found for NeoForge on minecraft version %s", versionID)
	}

	latestLoaderVersion := loaderVersions[0]
	if options.LoaderVersion != "" {
		latestLoaderVersion = options.LoaderVersion
	}

	downloadURL := fmt.Sprintf("https://maven.neoforged.net/releases/net/neoforged/neoforge/%s/neoforge-%s-installer.jar", latestLoaderVersion, latestLoaderVersion)

	installerPath := filepath.Join(destDir, "installer.jar")
	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: fmt.Sprintf("Downloading NeoForge installer.jar from: %s", downloadURL)}
	}

	err = l.downloadFile(downloadURL, installerPath, progressChan)
	if err != nil {
		return "", err
	}

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: "Running NeoForge installer..."}
	}
	cmd, err := installerCommand(options.JavaPath, destDir, options.Context)
	if err != nil {
		return "", fmt.Errorf("cannot prepare NeoForge installer: %w", err)
	}

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("error running NeoForge installer: %w", err)
	}

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: "Cleaning up installation files..."}
	}
	if err := os.Remove(installerPath); err != nil {
		return "", fmt.Errorf("error removing installer: %w", err)
	}

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: "NeoForge installation completed.", Progress: 100}
	}
	return versionID, nil
}

func (l *NeoForgeLoader) downloadFile(url string, dest string, progressChan chan<- domain.ProgressEvent) error {
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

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

	progressReader := &ProgressReader{
		Reader:       resp.Body,
		Total:        resp.ContentLength,
		ProgressChan: progressChan,
		Message:      "Downloading NeoForge installer.jar",
	}

	_, err = io.Copy(out, progressReader)
	return err
}
