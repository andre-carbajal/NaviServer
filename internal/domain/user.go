package domain

import "time"

const (
	PermConsoleRead     = "console.read"
	PermConsoleWrite    = "console.write"
	PermPowerControl    = "power.control"
	PermFilesRead       = "files.read"
	PermFilesWrite      = "files.write"
	PermBackupsRead     = "backups.read"
	PermBackupsManage   = "backups.manage"
	PermAddonsManage    = "addons.manage"
	PermSettingsEdit    = "settings.edit"
	PermSchedulesManage = "schedules.manage"
	PermLinksManage     = "links.manage"
)

var AllPermissions = []string{
	PermConsoleRead,
	PermConsoleWrite,
	PermPowerControl,
	PermFilesRead,
	PermFilesWrite,
	PermBackupsRead,
	PermBackupsManage,
	PermAddonsManage,
	PermSettingsEdit,
	PermSchedulesManage,
	PermLinksManage,
}

var validPermissionSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(AllPermissions))
	for _, p := range AllPermissions {
		m[p] = struct{}{}
	}
	return m
}()

func IsValidPermission(perm string) bool {
	_, ok := validPermissionSet[perm]
	return ok
}

func IsValidAPIKeyScope(scope string) bool {
	if scope == "*" || scope == "admin" {
		return true
	}
	return IsValidPermission(scope)
}

func LegacyToGranularPermissions(canViewConsole, canControlPower bool) []string {
	set := make(map[string]struct{})
	if canViewConsole {
		for _, p := range []string{
			PermConsoleRead,
			PermConsoleWrite,
			PermFilesRead,
			PermFilesWrite,
			PermAddonsManage,
			PermLinksManage,
		} {
			set[p] = struct{}{}
		}
	}
	if canControlPower {
		for _, p := range []string{
			PermPowerControl,
			PermBackupsRead,
			PermBackupsManage,
		} {
			set[p] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for _, p := range AllPermissions {
		if _, ok := set[p]; ok {
			out = append(out, p)
		}
	}
	return out
}

type User struct {
	ID            string   `json:"id"`
	Username      string   `json:"username"`
	Password      string   `json:"-"`
	Role          string   `json:"role"`
	TOTPEnabled   bool     `json:"totp_enabled"`
	TOTPSecret    string   `json:"-"`
	RecoveryCodes []string `json:"-"`
}

type Permission struct {
	UserID          string   `json:"userId"`
	ServerID        string   `json:"serverId"`
	CanViewConsole  bool     `json:"canViewConsole"`
	CanControlPower bool     `json:"canControlPower"`
	Permissions     []string `json:"permissions"`
}

// Normalize reconciles granular permissions and legacy boolean flags.
// If Permissions is non-nil and non-empty, legacy booleans are synced from it.
// If Permissions is nil (or empty while legacy flags are true), granular permissions
// are derived from the legacy flags.
func (p *Permission) Normalize() {
	if len(p.Permissions) > 0 {
		set := make(map[string]struct{}, len(p.Permissions))
		for _, perm := range p.Permissions {
			if IsValidPermission(perm) {
				set[perm] = struct{}{}
			}
		}
		normalized := make([]string, 0, len(set))
		for _, perm := range AllPermissions {
			if _, ok := set[perm]; ok {
				normalized = append(normalized, perm)
			}
		}
		p.Permissions = normalized
		p.CanViewConsole = p.hasInSlice(PermConsoleRead) || p.hasInSlice(PermConsoleWrite)
		p.CanControlPower = p.hasInSlice(PermPowerControl)
		return
	}

	if p.Permissions == nil && (p.CanViewConsole || p.CanControlPower) {
		p.Permissions = LegacyToGranularPermissions(p.CanViewConsole, p.CanControlPower)
		return
	}

	if p.CanViewConsole || p.CanControlPower {
		p.Permissions = LegacyToGranularPermissions(p.CanViewConsole, p.CanControlPower)
		return
	}

	p.Permissions = []string{}
}

func (p *Permission) hasInSlice(perm string) bool {
	for _, item := range p.Permissions {
		if item == perm {
			return true
		}
	}
	return false
}

func (p *Permission) Has(perm string) bool {
	if p == nil {
		return false
	}
	if len(p.Permissions) > 0 {
		return p.hasInSlice(perm)
	}
	if p.CanViewConsole || p.CanControlPower {
		derived := LegacyToGranularPermissions(p.CanViewConsole, p.CanControlPower)
		for _, item := range derived {
			if item == perm {
				return true
			}
		}
	}
	return false
}

func (p *Permission) HasAny() bool {
	if p == nil {
		return false
	}
	return len(p.Permissions) > 0 || p.CanViewConsole || p.CanControlPower
}

func AdminPermission(userID, serverID string) Permission {
	perms := make([]string, len(AllPermissions))
	copy(perms, AllPermissions)
	return Permission{
		UserID:          userID,
		ServerID:        serverID,
		CanViewConsole:  true,
		CanControlPower: true,
		Permissions:     perms,
	}
}

type PublicLink struct {
	Token    string `json:"token"`
	ServerID string `json:"serverId"`
	Action   string `json:"action"`
}

type UserSession struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	UserAgent  string     `json:"user_agent"`
	IPAddress  string     `json:"ip_address"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt time.Time  `json:"last_used_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	Current    bool       `json:"current"`
}

type UserAPIKey struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	KeyHash    string     `json:"-"`
	Scopes     []string   `json:"scopes"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type UserSSHKey struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id"`
	Name        string     `json:"name"`
	PublicKey   string     `json:"public_key"`
	Fingerprint string     `json:"fingerprint"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}
