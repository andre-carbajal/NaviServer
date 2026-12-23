package domain

import "time"

const (
	TunnelProviderCloudflared = "cloudflared"
	TunnelProviderPlayit      = "playit"
	TunnelProviderFRP         = "frp"
)

const (
	TunnelStatusStopped  = "stopped"
	TunnelStatusStarting = "starting"
	TunnelStatusRunning  = "running"
	TunnelStatusError    = "error"
)

func IsValidTunnelProvider(provider string) bool {
	switch provider {
	case TunnelProviderCloudflared, TunnelProviderPlayit, TunnelProviderFRP:
		return true
	default:
		return false
	}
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
	Secret     string    `json:"-"`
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
