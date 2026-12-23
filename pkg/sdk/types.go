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

type AuditLog struct {
	ID            string         `json:"id"`
	Timestamp     time.Time      `json:"timestamp"`
	ActorUserID   string         `json:"actor_user_id"`
	ActorUsername string         `json:"actor_username"`
	ActorIP       string         `json:"actor_ip"`
	Action        string         `json:"action"`
	ResourceType  string         `json:"resource_type"`
	ResourceID    string         `json:"resource_id"`
	ServerID      string         `json:"server_id"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

type AuditLogFilter struct {
	Limit    int
	Offset   int
	Action   string
	Actor    string
	ServerID string
}

type AuditLogListResponse struct {
	Logs   []AuditLog `json:"logs"`
	Total  int64      `json:"total"`
	Limit  int        `json:"limit"`
	Offset int        `json:"offset"`
}

type ScheduleTask struct {
	ID                string `json:"id"`
	ScheduleID        string `json:"schedule_id"`
	SequenceOrder     int    `json:"sequence_order"`
	Action            string `json:"action"`
	Payload           string `json:"payload"`
	ContinueOnFailure bool   `json:"continue_on_failure"`
}

type Schedule struct {
	ID             string         `json:"id"`
	ServerID       string         `json:"server_id"`
	Name           string         `json:"name"`
	CronExpression string         `json:"cron_expression"`
	Enabled        bool           `json:"enabled"`
	OnlyWhenOnline bool           `json:"only_when_online"`
	LastRunAt      *time.Time     `json:"last_run_at"`
	NextRunAt      *time.Time     `json:"next_run_at"`
	LastStatus     string         `json:"last_status"`
	Tasks          []ScheduleTask `json:"tasks"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

type ScheduleTaskRequest struct {
	ID                string `json:"id,omitempty"`
	SequenceOrder     int    `json:"sequence_order"`
	Action            string `json:"action"`
	Payload           string `json:"payload"`
	ContinueOnFailure bool   `json:"continue_on_failure"`
}

type CreateScheduleRequest struct {
	Name           string                `json:"name"`
	CronExpression string                `json:"cron_expression"`
	Enabled        *bool                 `json:"enabled,omitempty"`
	OnlyWhenOnline bool                  `json:"only_when_online"`
	Tasks          []ScheduleTaskRequest `json:"tasks"`
}

type ScheduleRun struct {
	ID            string     `json:"id"`
	ScheduleID    string     `json:"schedule_id"`
	ServerID      string     `json:"server_id"`
	Status        string     `json:"status"`
	Trigger       string     `json:"trigger"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
	ErrorMessage  string     `json:"error_message"`
	TasksExecuted int        `json:"tasks_executed"`
}

type Webhook struct {
	ID        string    `json:"id"`
	ServerID  *string   `json:"server_id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Format    string    `json:"format"`
	Events    []string  `json:"events"`
	Enabled   bool      `json:"enabled"`
	HasSecret bool      `json:"has_secret"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateWebhookRequest struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Format  string   `json:"format,omitempty"`
	Events  []string `json:"events"`
	Enabled *bool    `json:"enabled,omitempty"`
	Secret  *string  `json:"secret,omitempty"`
}

type WebhookDelivery struct {
	ID           string    `json:"id"`
	WebhookID    string    `json:"webhook_id"`
	Event        string    `json:"event"`
	StatusCode   int       `json:"status_code"`
	Success      bool      `json:"success"`
	Attempts     int       `json:"attempts"`
	ErrorMessage string    `json:"error_message"`
	CreatedAt    time.Time `json:"created_at"`
}

type Tunnel struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Provider   string    `json:"provider"`
	ServerID   *string   `json:"server_id"`
	BinaryPath string    `json:"binary_path"`
	LocalPort  int       `json:"local_port"`
	Hostname   string    `json:"hostname"`
	Args       []string  `json:"args"`
	Enabled    bool      `json:"enabled"`
	AutoStart  bool      `json:"auto_start"`
	HasSecret  bool      `json:"has_secret"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type TunnelView struct {
	Tunnel
	Status        string     `json:"status"`
	PublicAddress string     `json:"public_address"`
	LastError     string     `json:"last_error"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
}

type SFTPStatus struct {
	Enabled         bool   `json:"enabled"`
	BindAddress     string `json:"bind_address"`
	Port            int    `json:"port"`
	Running         bool   `json:"running"`
	HostFingerprint string `json:"host_fingerprint"`
}

type EggImportResult struct {
	Recipe          map[string]any `json:"recipe"`
	Warnings        []string       `json:"warnings"`
	ConvertedFields []string       `json:"converted_fields"`
}
