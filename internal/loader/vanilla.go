package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"naviserver/internal/domain"
	"os"
	"path/filepath"
)

const ManifestURL = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"

type Manifest struct {
	Versions []Version `json:"versions"`
}
type Version struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Type    string `json:"type"`
	Release string `json:"releaseTime"`
}
type VersionDetails struct {
	Downloads Downloads `json:"downloads"`
}
type Downloads struct {
	Server DownloadInfo `json:"server"`
}
type DownloadInfo struct {
	URL string `json:"url"`
}

type VanillaLoader struct{ Context context.Context }

func NewVanillaLoader() *VanillaLoader {
	return &VanillaLoader{}
}

func (l *VanillaLoader) GetSupportedVersions(options LoaderOptions) ([]string, error) {
	manifest, err := l.fetchManifest()
	if err != nil {
		return nil, fmt.Errorf("could not get version manifest: %w", err)
	}

	var versions []string
	for _, v := range manifest.Versions {
		if !options.IncludeSnapshots && v.Type == "snapshot" {
			continue
		}
		versions = append(versions, v.ID)
	}

	return versions, nil
}

func (l *VanillaLoader) GetMetadata(options LoaderOptions) (*LoaderMetadata, error) {
	versions, err := l.GetSupportedVersions(options)
	if err != nil {
		return nil, err
	}
	latest := ""
	if len(versions) > 0 {
		latest = versions[0]
	}
	return &LoaderMetadata{
		LatestVersion:     latest,
		MinecraftVersions: versions,
	}, nil
}

func (l *VanillaLoader) Load(options LoaderOptions, destDir string, progressChan chan<- domain.ProgressEvent) (string, error) {
	versionID := options.MCVersion
	if versionID == "" {
		versions, err := l.GetSupportedVersions(options)
		if err != nil {
			return "", fmt.Errorf("could not get version manifest: %w", err)
		}
		if len(versions) == 0 {
			return "", fmt.Errorf("no versions available")
		}
		versionID = versions[0]
	}

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: fmt.Sprintf("Searching for version %s...", versionID)}
	}

	manifest, err := l.fetchManifest()
	if err != nil {
		return "", err
	}

	var versionURL string
	for _, v := range manifest.Versions {
		if v.ID == versionID {
			versionURL = v.URL
			break
		}
	}
	if versionURL == "" {
		return "", fmt.Errorf("version %s not found in Mojang", versionID)
	}

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: "Getting version details..."}
	}
	details, err := l.fetchVersionDetails(versionURL)
	if err != nil {
		return "", err
	}

	finalPath := filepath.Join(destDir, "server.jar")
	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: fmt.Sprintf("Downloading server.jar from: %s", details.Downloads.Server.URL)}
	}

	err = l.downloadFile(details.Downloads.Server.URL, finalPath, progressChan)
	if err != nil {
		return "", err
	}

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: "Installation completed.", Progress: 100}
	}
	return versionID, nil
}

func (l *VanillaLoader) fetchManifest() (*Manifest, error) {
	resp, err := requestGet(l.Context, ManifestURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var m Manifest
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (l *VanillaLoader) fetchVersionDetails(url string) (*VersionDetails, error) {
	resp, err := requestGet(l.Context, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var d VersionDetails
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (l *VanillaLoader) downloadFile(url string, dest string, progressChan chan<- domain.ProgressEvent) error {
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

	if progressChan != nil {
		progressChan <- domain.ProgressEvent{Message: "Starting download..."}
	}

	progressReader := &ProgressReader{
		Reader:       resp.Body,
		Total:        resp.ContentLength,
		ProgressChan: progressChan,
		Message:      "Downloading server.jar",
	}

	_, err = io.Copy(out, progressReader)
	return err
}
