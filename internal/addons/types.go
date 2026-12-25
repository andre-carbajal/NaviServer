package addons

import (
	"errors"
	"time"
)

const (
	modrinthBaseURL   = "https://api.modrinth.com/v2"
	curseForgeBaseURL = "https://api.curseforge.com/v1"

	minecraftGameID        = 432
	addonListCacheDuration = 2 * time.Minute

	addonProvenanceSchemaVersion = 1
)

var errCurseForgeKeyMissing = errors.New("CurseForge API key is not configured in Minecraft Java plugin settings")

func IsCurseForgeKeyMissing(err error) bool {
	return errors.Is(err, errCurseForgeKeyMissing)
}

type AddonSource string

type AddonStatus string

type AddonType string

type ReleaseType string

const (
	AddonSourceModrinth   AddonSource = "modrinth"
	AddonSourceCurseForge AddonSource = "curseforge"
	AddonSourceManual     AddonSource = "manual"

	AddonStatusInstalled       AddonStatus = "installed"
	AddonStatusUpdateAvailable AddonStatus = "update_available"
	AddonStatusUnknownSource   AddonStatus = "unknown_source"

	AddonTypeMod    AddonType = "mod"
	AddonTypePlugin AddonType = "plugin"

	ReleaseTypeRelease ReleaseType = "release"
	ReleaseTypeBeta    ReleaseType = "beta"
	ReleaseTypeAlpha   ReleaseType = "alpha"
	ReleaseTypeUnknown ReleaseType = "unknown"
)

type Dependency struct {
	ProjectID   string `json:"projectId"`
	FileID      int64  `json:"fileId,omitempty"`
	Name        string `json:"name,omitempty"`
	Required    bool   `json:"required"`
	Source      string `json:"source"`
	Description string `json:"description,omitempty"`
}

type AddonVersion struct {
	VersionID    string      `json:"versionId"`
	VersionName  string      `json:"versionName"`
	VersionLabel string      `json:"versionLabel"`
	ReleaseType  ReleaseType `json:"releaseType"`
	PublishedAt  string      `json:"publishedAt,omitempty"`
	DownloadURL  string      `json:"downloadUrl"`
	Filename     string      `json:"filename"`
	Source       AddonSource `json:"source"`
	FileID       int64       `json:"fileId,omitempty"`
}

type Addon struct {
	ID                  string        `json:"id"`
	Name                string        `json:"name"`
	FileName            string        `json:"fileName"`
	Path                string        `json:"path"`
	IconURL             string        `json:"iconUrl,omitempty"`
	Source              AddonSource   `json:"source"`
	Type                AddonType     `json:"type"`
	Status              AddonStatus   `json:"status"`
	ProjectID           string        `json:"projectId,omitempty"`
	ProjectSlug         string        `json:"projectSlug,omitempty"`
	ProjectName         string        `json:"projectName,omitempty"`
	ProjectURL          string        `json:"projectUrl,omitempty"`
	VersionID           string        `json:"versionId,omitempty"`
	VersionName         string        `json:"versionName,omitempty"`
	VersionLabel        string        `json:"versionLabel,omitempty"`
	ReleaseType         ReleaseType   `json:"releaseType,omitempty"`
	HashSHA1            string        `json:"hashSha1,omitempty"`
	HashSHA512          string        `json:"hashSha512,omitempty"`
	CurseFingerprint    uint32        `json:"curseFingerprint,omitempty"`
	Size                int64         `json:"size"`
	ModifiedAt          string        `json:"modifiedAt"`
	Latest              *AddonVersion `json:"latest,omitempty"`
	MissingDependencies []Dependency  `json:"missingDependencies,omitempty"`
	Disabled            bool          `json:"disabled"`
}

type ListResponse struct {
	AddonType AddonType `json:"addonType"`
	Items     []Addon   `json:"items"`
}

type SearchRequest struct {
	Query        string   `json:"query"`
	Source       string   `json:"source"`
	Offset       int      `json:"offset"`
	Limit        int      `json:"limit"`
	GameVersion  string   `json:"gameVersion,omitempty"`
	Categories   []string `json:"categories,omitempty"`
	ReleaseTypes []string `json:"releaseTypes,omitempty"`
}

type AddonCategory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
}

type CategoriesResponse struct {
	Source     AddonSource     `json:"source"`
	Categories []AddonCategory `json:"categories"`
}

type VersionsRequest struct {
	Source       AddonSource `json:"source"`
	ProjectID    string      `json:"projectId"`
	GameVersion  string      `json:"gameVersion,omitempty"`
	ReleaseTypes []string    `json:"releaseTypes,omitempty"`
}

type VersionsResponse struct {
	Versions []AddonVersion `json:"versions"`
}

type SearchResponse struct {
	Items      []SearchResult `json:"items"`
	HasMore    bool           `json:"hasMore"`
	NextOffset int            `json:"nextOffset"`
}

type SearchResult struct {
	Source      AddonSource    `json:"source"`
	ProjectID   string         `json:"projectId"`
	ProjectSlug string         `json:"projectSlug,omitempty"`
	ProjectName string         `json:"projectName"`
	AuthorName  string         `json:"authorName,omitempty"`
	Description string         `json:"description,omitempty"`
	ProjectURL  string         `json:"projectUrl,omitempty"`
	IconURL     string         `json:"iconUrl,omitempty"`
	Downloads   int64          `json:"downloads,omitempty"`
	Latest      *AddonVersion  `json:"latest,omitempty"`
	Versions    []AddonVersion `json:"versions,omitempty"`
}

type InstallRequest struct {
	Source              AddonSource `json:"source"`
	ProjectID           string      `json:"projectId"`
	VersionID           string      `json:"versionId,omitempty"`
	FileID              int64       `json:"fileId,omitempty"`
	IncludeDependencies bool        `json:"includeDependencies"`
}

type UpdateAllResult struct {
	Updated []Addon `json:"updated"`
	Failed  []struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	} `json:"failed"`
}

type addonCacheEntry struct {
	key       string
	expiresAt time.Time
	response  *ListResponse
}

type categoryCacheEntry struct {
	expiresAt  time.Time
	categories []AddonCategory
}

type persistentAddonCache struct {
	SchemaVersion int                             `json:"schemaVersion"`
	ServerID      string                          `json:"serverId"`
	Loader        string                          `json:"loader"`
	Version       string                          `json:"version"`
	AddonType     AddonType                       `json:"addonType"`
	GeneratedAt   string                          `json:"generatedAt"`
	Entries       map[string]persistentAddonEntry `json:"entries"`
}

type persistentAddonEntry struct {
	Size           int64 `json:"size"`
	ModifiedAtUnix int64 `json:"modifiedAtUnix"`
	Addon          Addon `json:"addon"`
}

type addonProvenanceStore struct {
	SchemaVersion int                             `json:"schemaVersion"`
	UpdatedAt     string                          `json:"updatedAt"`
	Entries       map[string]addonProvenanceEntry `json:"entries"`
}

type addonProvenanceEntry struct {
	Source         AddonSource `json:"source"`
	ProjectID      string      `json:"projectId,omitempty"`
	VersionID      string      `json:"versionId,omitempty"`
	FileID         int64       `json:"fileId,omitempty"`
	Size           int64       `json:"size"`
	ModifiedAtUnix int64       `json:"modifiedAtUnix"`
}

type scannedAddonFile struct {
	fileName    string
	fullPath    string
	relPath     string
	size        int64
	modifiedAt  time.Time
	sha1        string
	sha512      string
	fingerprint uint32
	disabled    bool
}
