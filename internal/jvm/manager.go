package jvm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"naviserver/internal/logging"
)

const (
	defaultAdoptiumBaseURL  = "https://api.adoptium.net"
	defaultGitHubAPIBaseURL = "https://api.github.com"
)

type Manager struct {
	RuntimesPath     string
	Context          context.Context
	HTTPClient       *http.Client
	AdoptiumBaseURL  string
	GitHubAPIBaseURL string
}

func NewManager(runtimesPath string) *Manager {
	return &Manager{RuntimesPath: runtimesPath}
}

func (m *Manager) EnsureJava(version int) (string, error) {
	installDir := filepath.Join(m.RuntimesPath, fmt.Sprintf("java-%d", version))

	javaBinName := "java"
	if runtime.GOOS == "windows" {
		javaBinName = "java.exe"
	}

	isValid := func(path string) bool {
		ok, _ := validateJavaVersion(path, version)
		return ok
	}

	if fi, err := os.Stat(installDir); err == nil && fi.IsDir() {
		if found, err := findJavaBin(installDir, javaBinName); err == nil {
			if isValid(found) {
				if abs, err := filepath.Abs(found); err == nil {
					if err := restrictJavaBinary(abs); err != nil {
						return "", fmt.Errorf("could not restrict Java binary permissions: %w", err)
					}
					return abs, nil
				}
			}
		}
	}

	logging.Component("jvm").Info("Java runtime not found; starting automatic installation", "version", version, "os", runtime.GOOS, "arch", runtime.GOARCH)

	if err := m.downloadAndInstall(version, installDir); err != nil {
		_ = os.RemoveAll(installDir)
		return "", err
	}

	finalBin, err := findJavaBin(installDir, javaBinName)
	if err != nil {
		return "", err
	}

	absPath, err := filepath.Abs(finalBin)
	if err != nil {
		return "", fmt.Errorf("could not get absolute path: %w", err)
	}

	if err := restrictJavaBinary(absPath); err != nil {
		return "", fmt.Errorf("could not restrict Java binary permissions: %w", err)
	}

	return absPath, nil
}

func restrictJavaBinary(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	return os.Chmod(path, 0700)
}

func (m *Manager) downloadAndInstall(version int, destDir string) error {
	osName := runtime.GOOS
	arch := runtime.GOARCH

	var ext string
	var apiOS string

	switch osName {
	case "windows":
		apiOS = "windows"
		ext = ".zip"
	case "darwin":
		apiOS = "mac"
		ext = ".tar.gz"
	case "linux":
		apiOS = "linux"
		ext = ".tar.gz"
	default:
		return fmt.Errorf("unsupported operating system: %s", osName)
	}

	switch arch {
	case "amd64":
		arch = "x64"
	case "arm64":
		arch = "aarch64"
	default:
		return fmt.Errorf("unsupported architecture: %s", arch)
	}

	adoptiumBase := strings.TrimRight(strings.TrimSpace(m.AdoptiumBaseURL), "/")
	if adoptiumBase == "" {
		adoptiumBase = defaultAdoptiumBaseURL
	}
	url := fmt.Sprintf(
		"%s/v3/binary/latest/%d/ga/%s/%s/jre/hotspot/normal/eclipse",
		adoptiumBase, version, apiOS, arch,
	)

	logging.Component("jvm").Info("downloading JRE", "version", version, "url", url)

	tmpFile, err := os.CreateTemp("", "jdk-*"+ext)
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	defer func(p string) { _ = os.Remove(p) }(tmpPath)

	ctx := m.Context
	if ctx == nil {
		ctx = context.Background()
	}
	client := m.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}

	resp, err := m.fetchArchive(ctx, client, url)
	if err != nil {
		fallbackURL, fbErr := m.resolveTemurinGitHubAssetURL(ctx, client, version, apiOS, arch, ext)
		if fbErr != nil {
			return fmt.Errorf("%w (GitHub fallback failed: %v)", err, fbErr)
		}
		logging.Component("jvm").Warn("Adoptium API unavailable; falling back to GitHub Releases", "version", version, "url", fallbackURL, "error", err)
		resp, err = m.fetchArchive(ctx, client, fallbackURL)
		if err != nil {
			return fmt.Errorf("Temurin GitHub download failed: %w", err)
		}
	}
	defer func() { _ = resp.Body.Close() }()

	copyErr := func() error {
		_, err := io.Copy(tmpFile, resp.Body)
		if err != nil {
			_ = tmpFile.Close()
			return err
		}
		if closeErr := tmpFile.Close(); closeErr != nil {
			return fmt.Errorf("error closing temp file: %w", closeErr)
		}
		return nil
	}()
	if copyErr != nil {
		return copyErr
	}

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return err
	}

	logging.Component("jvm").Info("unpacking JRE archive", "version", version, "format", ext)

	if ext == ".zip" {
		if err := Unzip(tmpPath, destDir); err != nil {
			return fmt.Errorf("unzip error: %w", err)
		}
	} else {
		if err := Untar(tmpPath, destDir); err != nil {
			return fmt.Errorf("untar error: %w", err)
		}
	}

	return nil
}

func findJavaBin(root, binName string) (string, error) {
	var foundPath string
	walkErr := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Name() == binName {
			if info.Mode()&0111 != 0 || runtime.GOOS == "windows" {
				foundPath = path
				return io.EOF
			}
		}
		return nil
	})

	if walkErr != nil && walkErr != io.EOF {
		return "", fmt.Errorf("error walking %s: %w", root, walkErr)
	}

	if foundPath != "" {
		return foundPath, nil
	}
	return "", fmt.Errorf("binary %s not found after installation", binName)
}

func validateJavaVersion(javaPath string, required int) (bool, error) {
	cmd := exec.Command(javaPath, "-version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, nil
	}
	s := string(out)
	re := regexp.MustCompile(`version\s+"([^"]+)"`)
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return false, nil
	}
	verStr := m[1]
	parts := strings.Split(verStr, ".")
	var major int
	if len(parts) > 0 {
		if parts[0] == "1" && len(parts) > 1 {
			sec := parts[1]
			num := regexp.MustCompile(`\d+`).FindString(sec)
			if num == "" {
				return false, nil
			}
			major, _ = strconv.Atoi(num)
		} else {
			num := regexp.MustCompile(`\d+`).FindString(parts[0])
			if num == "" {
				return false, nil
			}
			major, _ = strconv.Atoi(num)
		}
	}

	return major >= required, nil
}

func (m *Manager) fetchArchive(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "NaviServer/3.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("network error: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("Adoptium API error: %d", resp.StatusCode)
	}
	return resp, nil
}

func (m *Manager) resolveTemurinGitHubAssetURL(ctx context.Context, client *http.Client, version int, apiOS, arch, ext string) (string, error) {
	ghBase := strings.TrimRight(strings.TrimSpace(m.GitHubAPIBaseURL), "/")
	if ghBase == "" {
		ghBase = defaultGitHubAPIBaseURL
	}
	releaseURL := fmt.Sprintf("%s/repos/adoptium/temurin%d-binaries/releases/latest", ghBase, version)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "NaviServer/3.0")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API error: %d", resp.StatusCode)
	}

	var release struct {
		Assets []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&release); err != nil {
		return "", err
	}

	jreNeedle := fmt.Sprintf("jre_%s_%s_hotspot_", arch, apiOS)
	jdkNeedle := fmt.Sprintf("jdk_%s_%s_hotspot_", arch, apiOS)
	var jdkFallback string
	for _, asset := range release.Assets {
		if !strings.HasSuffix(asset.Name, ext) || strings.TrimSpace(asset.BrowserDownloadURL) == "" {
			continue
		}
		if strings.Contains(asset.Name, jreNeedle) {
			return asset.BrowserDownloadURL, nil
		}
		if jdkFallback == "" && strings.Contains(asset.Name, jdkNeedle) {
			jdkFallback = asset.BrowserDownloadURL
		}
	}
	if jdkFallback != "" {
		return jdkFallback, nil
	}
	return "", fmt.Errorf("no Temurin Java %d asset found for %s/%s (%s)", version, apiOS, arch, ext)
}
