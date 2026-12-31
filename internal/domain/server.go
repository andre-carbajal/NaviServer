package domain

import (
	"encoding/json"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"time"
)

type ServerMetadata struct {
	Loader           string `json:"loader,omitempty"`
	LoaderVersion    string `json:"loaderVersion,omitempty"`
	BuildVersion     string `json:"buildVersion,omitempty"`
	InstallerVersion string `json:"installerVersion,omitempty"`
}

type Server struct {
	Endpoints               []sdk.Endpoint    `json:"endpoints,omitempty"`
	Consent                 json.RawMessage   `json:"-"`
	ConfigurationRevision   uint64            `json:"configurationRevision"`
	Capabilities            *sdk.Capabilities `json:"capabilities,omitempty"`
	Metadata                *ServerMetadata   `json:"metadata,omitempty" gorm:"-"`
	PluginID                string            `json:"pluginId,omitempty"`
	ProviderID              string            `json:"providerId,omitempty" gorm:"-"`
	TypeID                  string            `json:"typeId,omitempty"`
	RecipeID                string            `json:"recipeId,omitempty"`
	RecipeVersion           string            `json:"recipeVersion,omitempty"`
	RecipeDigest            string            `json:"recipeDigest,omitempty"`
	Configuration           json.RawMessage   `json:"-"`
	PluginAvailable         bool              `json:"pluginAvailable"`
	ID                      string            `json:"id"`
	Name                    string            `json:"name"`
	FolderName              string            `json:"folderName"`
	Version                 string            `json:"version"`
	Port                    int               `json:"port"`
	Status                  string            `json:"status"`
	CreatedAt               time.Time         `json:"created_at"`
	AutoBackupEnabled       bool              `json:"autoBackupEnabled"`
	AutoBackupIntervalValue int               `json:"autoBackupIntervalValue"`
	AutoBackupIntervalUnit  string            `json:"autoBackupIntervalUnit"`
	AutoBackupMaxBackups    int               `json:"autoBackupMaxBackups"`
	AutoBackupLastRunAt     *time.Time        `json:"autoBackupLastRunAt,omitempty"`
	Permissions             *Permission       `json:"permissions,omitempty"`
}

type BackupInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type ProgressEvent struct {
	ServerID     string  `json:"serverId"`
	Message      string  `json:"message"`
	Progress     float64 `json:"progress"`
	CurrentBytes int64   `json:"currentBytes"`
	TotalBytes   int64   `json:"totalBytes"`
}

type ServerStats struct {
	PlayerObservation *sdk.PlayerStats `json:"playerObservation,omitempty"`
	Additional        map[string]any   `json:"additional,omitempty"`
	CPU               float64          `json:"cpu"`
	RAM               uint64           `json:"ram"`
	Disk              int64            `json:"disk"`
	OnlinePlayers     int              `json:"onlinePlayers"`
	MaxPlayers        int              `json:"maxPlayers"`
	UptimeSeconds     int64            `json:"uptimeSeconds"`
	Players           []Player         `json:"players"`
}

type Player struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

type ServerStatsSample struct {
	Timestamp     time.Time `json:"timestamp"`
	CPUPercent    float64   `json:"cpu_percent"`
	MemoryBytes   uint64    `json:"memory_bytes"`
	DiskBytes     uint64    `json:"disk_bytes"`
	PlayersOnline int       `json:"players_online"`
	PlayersMax    int       `json:"players_max"`
}
