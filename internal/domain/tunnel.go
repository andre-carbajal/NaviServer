package domain

import "time"

const (
	TunnelProviderPlayit = "playit"
)

const (
	TunnelStatusStopped  = "stopped"
	TunnelStatusStarting = "starting"
	TunnelStatusRunning  = "running"
	TunnelStatusError    = "error"
)

func IsValidTunnelProvider(provider string) bool {
	return provider == TunnelProviderPlayit
}

type PlayitAgent struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	PlayitAgentID string    `json:"playit_agent_id"`
	Secret        string    `json:"-"`
	HasSecret     bool      `json:"has_secret"`
	BinaryPath    string    `json:"binary_path,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type PlayitAgentView struct {
	PlayitAgent
	Status    string       `json:"status"`
	LastError string       `json:"last_error"`
	StartedAt *time.Time   `json:"started_at,omitempty"`
	Tunnels   []TunnelView `json:"tunnels"`
}

type Tunnel struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Provider       string    `json:"provider"`
	ServerID       *string   `json:"server_id"`
	AgentID        *string   `json:"agent_id,omitempty"`
	PlayitTunnelID string    `json:"playit_tunnel_id,omitempty"`
	Protocol       string    `json:"protocol,omitempty"`
	BinaryPath     string    `json:"binary_path"`
	LocalPort      int       `json:"local_port"`
	Hostname       string    `json:"hostname"`
	Args           []string  `json:"args"`
	Enabled        bool      `json:"enabled"`
	AutoStart      bool      `json:"auto_start"`
	Secret         string    `json:"-"`
	HasSecret      bool      `json:"has_secret"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type TunnelView struct {
	Tunnel
	Status        string     `json:"status"`
	PublicAddress string     `json:"public_address"`
	LastError     string     `json:"last_error"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
}
