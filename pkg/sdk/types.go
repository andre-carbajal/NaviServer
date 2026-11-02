package sdk

import (
	pluginsdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"time"
)

type Server struct {
	Endpoints             []pluginsdk.Endpoint    `json:"endpoints,omitempty"`
	Capabilities          *pluginsdk.Capabilities `json:"capabilities,omitempty"`
	ConfigurationRevision uint64                  `json:"configurationRevision,omitempty"`
	PluginID              string                  `json:"pluginId,omitempty"`
	ProviderID            string                  `json:"providerId,omitempty"`
	TypeID                string                  `json:"typeId,omitempty"`
	PluginAvailable       bool                    `json:"pluginAvailable,omitempty"`
	RecipeID              string                  `json:"recipeId,omitempty"`
	RecipeVersion         string                  `json:"recipeVersion,omitempty"`
	RecipeDigest          string                  `json:"recipeDigest,omitempty"`
	ID                    string                  `json:"id"`
	Name                  string                  `json:"name"`
	Version               string                  `json:"version"`
	Loader                string                  `json:"loader"`
	Port                  int                     `json:"port"`
	RAM                   int                     `json:"ram"`
	Status                string                  `json:"status"`
	CreatedAt             time.Time               `json:"created_at"`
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
	CPU  float64 `json:"cpu"`
	RAM  uint64  `json:"ram"`
	Disk int64   `json:"disk"`
}

type UpdateInfo struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	UpdateAvailable bool   `json:"update_available"`
	ReleaseURL      string `json:"release_url"`
}

type PortRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type CreateServerRequest struct {
	Name          string        `json:"name"`
	Version       string        `json:"version,omitempty"`
	Loader        string        `json:"loader"`
	LoaderOptions LoaderOptions `json:"loaderOptions,omitempty"`
	Ram           int           `json:"ram"`
	RequestID     string        `json:"requestId"`
}

type RecipeRef struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

type ConsentRequirement struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Version string `json:"version"`
}

type ConsentReceipt struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

type RecipeProvisionRequest struct {
	RequestID     string           `json:"requestId"`
	Name          string           `json:"name"`
	PluginID      string           `json:"pluginId"`
	TypeID        string           `json:"typeId"`
	Configuration map[string]any   `json:"configuration"`
	Consent       []ConsentReceipt `json:"consent"`
	Recipe        RecipeRef        `json:"recipe"`
}

type OperationAccepted struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type PluginJob struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	PluginID  string  `json:"pluginId"`
	ServerID  string  `json:"serverId,omitempty"`
	State     string  `json:"state"`
	Progress  float64 `json:"progress"`
	Message   string  `json:"message"`
	ErrorCode string  `json:"errorCode,omitempty"`
	Error     string  `json:"error,omitempty"`
	Result    any     `json:"result,omitempty"`
}

type LoaderOptions struct {
	MCVersion        string `json:"mcVersion,omitempty"`
	IncludeSnapshots bool   `json:"includeSnapshots,omitempty"`
	IncludeUnstable  bool   `json:"includeUnstable,omitempty"`
	BuildVersion     string `json:"buildVersion,omitempty"`
	LoaderVersion    string `json:"loaderVersion,omitempty"`
	InstallerVersion string `json:"installerVersion,omitempty"`
}

type LoaderMetadata struct {
	LatestVersion     string   `json:"latestVersion,omitempty"`
	MinecraftVersions []string `json:"minecraftVersions,omitempty"`
	BuildVersions     []string `json:"buildVersions,omitempty"`
	LoaderVersions    []string `json:"loaderVersions,omitempty"`
	InstallerVersions []string `json:"installerVersions,omitempty"`
}

type RestoreBackupRequest struct {
	TargetServerID   string `json:"targetServerId,omitempty"`
	NewServerName    string `json:"newServerName,omitempty"`
	NewServerVersion string `json:"newServerVersion,omitempty"`
	NewServerLoader  string `json:"newServerLoader,omitempty"`
	NewServerRam     int    `json:"newServerRam,omitempty"`
}

type LogBufferSettings struct {
	LogBufferSize int `json:"log_buffer_size"`
}

type PublicAddressSettings struct {
	PublicIP string `json:"public_ip"`
}

type NetworkInterfaces struct {
	Interfaces []string `json:"interfaces"`
}

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type Permission struct {
	UserID          string `json:"userId"`
	ServerID        string `json:"serverId"`
	CanViewConsole  bool   `json:"canViewConsole"`
	CanControlPower bool   `json:"canControlPower"`
}
