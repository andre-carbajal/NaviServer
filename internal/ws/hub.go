package ws

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"naviserver/internal/logging"

	"github.com/gorilla/websocket"
)

type Hub struct {
	clients    map[*Client]bool
	broadcast  chan []byte
	register   chan *Client
	unregister chan *Client
	stop       chan struct{}
	stopOnce   sync.Once

	history        [][]byte
	maxHistory     int
	clearHistory   chan struct{}
	setHistorySize chan int

	snapshotRequests chan *Client

	mu             sync.RWMutex
	allowedOrigins []string

	commandMu      sync.RWMutex
	commandChannel chan []byte
	commandDone    chan struct{}
}

func NewHubWithHistorySize(maxHistory int) *Hub {
	if maxHistory < 0 {
		maxHistory = 0
	}
	h := &Hub{
		broadcast:        make(chan []byte, 4096),
		register:         make(chan *Client),
		unregister:       make(chan *Client),
		clients:          make(map[*Client]bool),
		stop:             make(chan struct{}),
		maxHistory:       maxHistory,
		clearHistory:     make(chan struct{}, 1),
		setHistorySize:   make(chan int, 1),
		snapshotRequests: make(chan *Client, 8),
	}
	if maxHistory > 0 {
		h.history = make([][]byte, 0, maxHistory)
	}
	return h
}

func (h *Hub) SetAllowedOrigins(origins []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(origins) == 0 {
		h.allowedOrigins = nil
		return
	}
	copied := make([]string, 0, len(origins))
	for _, raw := range origins {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			copied = append(copied, trimmed)
		}
	}
	h.allowedOrigins = copied
}

func (h *Hub) checkOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	originURL, err := url.Parse(origin)
	if err != nil || originURL.Scheme == "" || originURL.Hostname() == "" {
		return false
	}

	h.mu.RLock()
	allowedOrigins := h.allowedOrigins
	h.mu.RUnlock()
	for _, allowed := range allowedOrigins {
		if origin == allowed {
			return true
		}
	}

	requestHost := r.Host
	if host, _, err := net.SplitHostPort(r.Host); err == nil {
		requestHost = host
	}
	if strings.EqualFold(originURL.Hostname(), requestHost) {
		return true
	}
	return isLocalhostOrigin(requestHost) && isLocalhostOrigin(originURL.Hostname())
}

func isLocalhostOrigin(hostname string) bool {
	switch strings.ToLower(hostname) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

func (h *Hub) GetHistorySnapshot() [][]byte {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if len(h.history) == 0 {
		return nil
	}
	copyHist := make([][]byte, len(h.history))
	copy(copyHist, h.history)
	return copyHist
}

// StartCommandSession gives each process an unbuffered command channel so input cannot leak into a later run.
func (h *Hub) StartCommandSession() <-chan []byte {
	h.commandMu.Lock()
	defer h.commandMu.Unlock()
	if h.commandDone != nil {
		close(h.commandDone)
	}
	h.commandChannel = make(chan []byte)
	h.commandDone = make(chan struct{})
	return h.commandChannel
}

func (h *Hub) StopCommandSession(commands <-chan []byte) {
	h.commandMu.Lock()
	defer h.commandMu.Unlock()
	if h.commandChannel != commands {
		return
	}
	close(h.commandDone)
	h.commandChannel = nil
	h.commandDone = nil
}

func (h *Hub) SendCommand(command []byte) bool {
	h.commandMu.RLock()
	commands, done := h.commandChannel, h.commandDone
	h.commandMu.RUnlock()
	if commands == nil {
		return false
	}
	select {
	case commands <- command:
		return true
	case <-done:
		return false
	}
}

func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = true

		case client := <-h.unregister:
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
			}

		case client := <-h.snapshotRequests:
			h.handleSnapshotRequest(client)

		case message := <-h.broadcast:
			h.handleBroadcast(message)

		case newSize := <-h.setHistorySize:
			h.handleSetHistorySize(newSize)

		case <-h.clearHistory:
			h.mu.Lock()
			h.history = nil
			h.mu.Unlock()

		case <-h.stop:
			for client := range h.clients {
				close(client.send)
				delete(h.clients, client)
			}
			h.mu.Lock()
			h.history = nil
			h.mu.Unlock()
			return
		}
	}
}

func (h *Hub) handleSnapshotRequest(client *Client) {
	h.mu.RLock()
	if len(h.history) > 0 {
		copyHist := make([][]byte, len(h.history))
		copy(copyHist, h.history)
		h.mu.RUnlock()
		replay := make(chan []byte, len(copyHist))
		for _, msg := range copyHist {
			replay <- msg
		}
		close(replay)
		client.replay = replay
	} else {
		h.mu.RUnlock()
	}
	h.clients[client] = true
	close(client.ready)
}

func (h *Hub) handleBroadcast(message []byte) {
	msgCopy := append([]byte(nil), message...)
	if h.maxHistory > 0 {
		h.mu.Lock()
		h.history = append(h.history, msgCopy)
		if len(h.history) > h.maxHistory {
			h.history = h.history[1:]
		}
		h.mu.Unlock()
	}

	for client := range h.clients {
		select {
		case client.send <- msgCopy:
		default:
			close(client.send)
			delete(h.clients, client)
		}
	}
}

func (h *Hub) handleSetHistorySize(newSize int) {
	if newSize <= 0 {
		h.maxHistory = 0
		h.mu.Lock()
		h.history = nil
		h.mu.Unlock()
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.history == nil {
		h.history = make([][]byte, 0, newSize)
	} else {
		if len(h.history) > newSize {
			h.history = h.history[len(h.history)-newSize:]
		}
		if cap(h.history) < newSize {
			newHist := make([][]byte, len(h.history), newSize)
			copy(newHist, h.history)
			h.history = newHist
		}
	}
	h.maxHistory = newSize
}

func (h *Hub) Stop() {
	h.commandMu.Lock()
	if h.commandDone != nil {
		close(h.commandDone)
		h.commandChannel = nil
		h.commandDone = nil
	}
	h.commandMu.Unlock()
	h.stopOnce.Do(func() {
		close(h.stop)
	})
}

func (h *Hub) ClearLogs() {
	select {
	case h.clearHistory <- struct{}{}:
	default:
	}
}

func (h *Hub) SetHistorySize(size int) {
	if size < 0 {
		size = 0
	}
	select {
	case h.setHistorySize <- size:
	case <-h.stop:
	default:
		go func() {
			select {
			case h.setHistorySize <- size:
			case <-h.stop:
			}
		}()
	}
}

func (h *Hub) Broadcast(message []byte) {
	select {
	case h.broadcast <- message:
	case <-h.stop:
	}
}

func (h *Hub) ServeWs(w http.ResponseWriter, r *http.Request) {
	h.ServeWsWithWritePermission(w, r, true)
}

func (h *Hub) ServeWsWithWritePermission(w http.ResponseWriter, r *http.Request, canWrite bool) {
	upgrader := websocket.Upgrader{
		CheckOrigin: h.checkOrigin,
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		logging.Component("ws").Warn("websocket upgrade failed", "path", logging.SanitizeRequestPath(r.URL), "error", err)
		return
	}
	client := &Client{
		hub:      h,
		conn:     conn,
		canWrite: canWrite,
		send:     make(chan []byte, 256),
		control:  make(chan []byte, 4),
		ready:    make(chan struct{}),
	}

	select {
	case h.snapshotRequests <- client:
	case <-h.stop:
		_ = conn.Close()
		return
	}
	select {
	case <-client.ready:
	case <-h.stop:
		_ = conn.Close()
		return
	}

	go client.writePump()
	go client.readPump()
}
