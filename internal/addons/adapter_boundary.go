package addons

import (
	"naviserver/internal/domain"
	"net/http"
)

// NewAdapterManager reuses addon behavior with an explicit server/root, no daemon DB access.
func NewAdapterManager(srv *domain.Server, root, curseForgeKey string, client *http.Client) *Manager {
	m := NewManager(nil, nil)
	m.adapterServer = srv
	m.adapterRoot = root
	m.adapterCurseForgeKey = curseForgeKey
	if client != nil {
		m.httpClient = client
	}
	return m
}

// EffectiveAdapterCurseForgeKey is for the trusted subprocess bridge, never an HTTP response.
func (m *Manager) EffectiveAdapterCurseForgeKey() string { return m.resolveCurseForgeAPIKey() }
