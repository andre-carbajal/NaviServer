package ws

import (
	"fmt"
	"sync"
	"time"
)

type HubManager struct {
	hubs               map[string]*Hub
	mu                 sync.Mutex
	defaultHistorySize int
	allowedOrigins     []string
}

func NewHubManager(defaultHistorySize int) *HubManager {
	return &HubManager{
		hubs:               make(map[string]*Hub),
		defaultHistorySize: defaultHistorySize,
	}
}

func (m *HubManager) SetAllowedOrigins(origins []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := make([]string, len(origins))
	copy(copied, origins)
	m.allowedOrigins = copied
	for _, hub := range m.hubs {
		if hub != nil {
			hub.SetAllowedOrigins(copied)
		}
	}
}

func ProgressHubKey(ownerID, requestID string) string {
	return fmt.Sprintf("progress:%d:%s%d:%s", len(ownerID), ownerID, len(requestID), requestID)
}

func (m *HubManager) GetHub(serverID string) *Hub {
	m.mu.Lock()
	defer m.mu.Unlock()

	if hub, ok := m.hubs[serverID]; ok {
		return hub
	}

	hub := NewHubWithHistorySize(m.defaultHistorySize)
	if len(m.allowedOrigins) > 0 {
		hub.SetAllowedOrigins(m.allowedOrigins)
	}
	go hub.Run()
	m.hubs[serverID] = hub
	return hub
}

func (m *HubManager) GetProgressHub(ownerID, requestID string) *Hub {
	return m.GetHub(ProgressHubKey(ownerID, requestID))
}

func (m *HubManager) RemoveProgressHub(ownerID, requestID string) {
	m.RemoveHub(ProgressHubKey(ownerID, requestID))
}

func (m *HubManager) ScheduleRemoveProgressHub(ownerID, requestID string, delay time.Duration) {
	if m == nil {
		return
	}
	if delay <= 0 {
		m.RemoveProgressHub(ownerID, requestID)
		return
	}
	key := ProgressHubKey(ownerID, requestID)
	m.mu.Lock()
	hub, ok := m.hubs[key]
	m.mu.Unlock()
	if !ok {
		return
	}
	time.AfterFunc(delay, func() {
		m.mu.Lock()
		current, exists := m.hubs[key]
		if exists && current == hub {
			delete(m.hubs, key)
			m.mu.Unlock()
			hub.ClearLogs()
			hub.Stop()
			return
		}
		m.mu.Unlock()
	})
}

func (m *HubManager) RemoveHub(serverID string) {
	m.mu.Lock()
	hub, ok := m.hubs[serverID]
	if ok {
		delete(m.hubs, serverID)
	}
	m.mu.Unlock()

	if ok && hub != nil {
		hub.ClearLogs()
		hub.Stop()
	}
}

func (m *HubManager) SetDefaultHistorySize(size int) {
	if size < 0 {
		size = 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.defaultHistorySize = size
	for _, hub := range m.hubs {
		if hub != nil {
			hub.SetHistorySize(size)
		}
	}
}
