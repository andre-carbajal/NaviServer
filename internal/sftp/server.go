package sftp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"naviserver/internal/audit"
	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"naviserver/internal/storage"

	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"
)

const (
	SettingEnabled     = "sftp_enabled"
	SettingBindAddress = "sftp_bind_address"
	SettingPort        = "sftp_port"

	EnvEnabled     = "NAVISERVER_SFTP_ENABLED"
	EnvBindAddress = "NAVISERVER_SFTP_BIND_ADDRESS"
	EnvPort        = "NAVISERVER_SFTP_PORT"

	DefaultBindAddress = "0.0.0.0"
	DefaultPort        = 2022
)

type Config struct {
	Enabled     bool   `json:"enabled"`
	BindAddress string `json:"bind_address"`
	Port        int    `json:"port"`
}

type Status struct {
	Enabled         bool   `json:"enabled"`
	BindAddress     string `json:"bind_address"`
	Port            int    `json:"port"`
	Running         bool   `json:"running"`
	HostFingerprint string `json:"host_fingerprint"`
}

const (
	sftpPasswordRateLimitMax    = 10
	sftpPasswordRateLimitWindow = time.Minute
)

type Server struct {
	store       *storage.GormStore
	serversPath string
	configDir   string
	audit       *audit.Logger

	hostSigner      ssh.Signer
	hostFingerprint string

	mu           sync.Mutex
	cfg          Config
	running      bool
	listener     net.Listener
	activeConns  map[net.Conn]struct{}
	wg           sync.WaitGroup
	pwAttemptMu  sync.Mutex
	pwAttempts   map[string][]time.Time
	pwAttemptOps int
}

func NewServer(store *storage.GormStore, serversPath, configDir string, auditLogger *audit.Logger) (*Server, error) {
	signer, fp, err := LoadOrGenerateHostKey(configDir)
	if err != nil {
		return nil, err
	}

	s := &Server{
		store:           store,
		serversPath:     serversPath,
		configDir:       configDir,
		audit:           auditLogger,
		hostSigner:      signer,
		hostFingerprint: fp,
		activeConns:     make(map[net.Conn]struct{}),
		pwAttempts:      make(map[string][]time.Time),
		cfg: Config{
			Enabled:     false,
			BindAddress: DefaultBindAddress,
			Port:        DefaultPort,
		},
	}

	if store != nil {
		s.cfg = s.LoadConfig()
	}

	return s, nil
}

// LoadConfig reads SFTP settings from the Setting table and applies optional environment overrides.
func (s *Server) LoadConfig() Config {
	cfg := Config{
		Enabled:     false,
		BindAddress: DefaultBindAddress,
		Port:        DefaultPort,
	}

	if s.store != nil {
		if val, err := s.store.GetSetting(SettingEnabled); err == nil {
			if parsed, err := strconv.ParseBool(strings.TrimSpace(val)); err == nil {
				cfg.Enabled = parsed
			}
		}
		if val, err := s.store.GetSetting(SettingBindAddress); err == nil && strings.TrimSpace(val) != "" {
			cfg.BindAddress = strings.TrimSpace(val)
		}
		if val, err := s.store.GetSetting(SettingPort); err == nil {
			if parsed, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && parsed > 0 && parsed <= 65535 {
				cfg.Port = parsed
			}
		}
	}

	if envVal := strings.TrimSpace(os.Getenv(EnvEnabled)); envVal != "" {
		if parsed, err := strconv.ParseBool(envVal); err == nil {
			cfg.Enabled = parsed
		}
	}
	if envVal := strings.TrimSpace(os.Getenv(EnvBindAddress)); envVal != "" {
		cfg.BindAddress = envVal
	}
	if envVal := strings.TrimSpace(os.Getenv(EnvPort)); envVal != "" {
		if parsed, err := strconv.Atoi(envVal); err == nil && parsed > 0 && parsed <= 65535 {
			cfg.Port = parsed
		}
	}

	return cfg
}

// SaveConfig persists SFTP settings into the Setting table.
func (s *Server) SaveConfig(cfg Config) error {
	if s.store == nil {
		return nil
	}
	if err := s.store.SetSetting(SettingEnabled, strconv.FormatBool(cfg.Enabled)); err != nil {
		return err
	}
	if err := s.store.SetSetting(SettingBindAddress, cfg.BindAddress); err != nil {
		return err
	}
	if err := s.store.SetSetting(SettingPort, strconv.Itoa(cfg.Port)); err != nil {
		return err
	}
	return nil
}

func (s *Server) HostFingerprint() string {
	return s.hostFingerprint
}

func (s *Server) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{
		Enabled:         s.cfg.Enabled,
		BindAddress:     s.cfg.BindAddress,
		Port:            s.cfg.Port,
		Running:         s.running,
		HostFingerprint: s.hostFingerprint,
	}
}

func (s *Server) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

// StartIfEnabled loads config (including env overrides) and starts the listener if enabled.
func (s *Server) StartIfEnabled() error {
	cfg := s.LoadConfig()
	return s.ApplyConfig(cfg)
}

// ApplyConfig updates the runtime config and starts, restarts, or stops the listener cleanly.
func (s *Server) ApplyConfig(cfg Config) error {
	if strings.TrimSpace(cfg.BindAddress) == "" {
		cfg.BindAddress = DefaultBindAddress
	}
	if cfg.Port < 0 || cfg.Port > 65535 {
		return fmt.Errorf("invalid sftp port: %d", cfg.Port)
	}

	if !cfg.Enabled {
		_ = s.Stop()
		s.mu.Lock()
		s.cfg = cfg
		s.mu.Unlock()
		return nil
	}

	return s.Restart(cfg.BindAddress, cfg.Port)
}

func (s *Server) Start(bindAddress string, port int) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	if strings.TrimSpace(bindAddress) == "" {
		bindAddress = DefaultBindAddress
	}
	addr := net.JoinHostPort(bindAddress, strconv.Itoa(port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("listen sftp on %s: %w", addr, err)
	}

	actualPort := port
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok && port == 0 {
		actualPort = tcpAddr.Port
	}

	s.listener = ln
	s.running = true
	s.cfg = Config{
		Enabled:     true,
		BindAddress: bindAddress,
		Port:        actualPort,
	}
	s.wg.Add(1)
	s.mu.Unlock()

	logging.Component("sftp").Info("SFTP server listening", "addr", ln.Addr().String())
	go s.acceptLoop(ln)
	return nil
}

func (s *Server) Stop() error {
	s.mu.Lock()
	ln := s.listener
	s.listener = nil
	s.running = false
	conns := make([]net.Conn, 0, len(s.activeConns))
	for c := range s.activeConns {
		conns = append(conns, c)
	}
	s.mu.Unlock()

	var firstErr error
	if ln != nil {
		if err := ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			firstErr = err
		}
	}
	for _, c := range conns {
		_ = c.Close()
	}
	s.wg.Wait()
	if ln != nil {
		logging.Component("sftp").Info("SFTP server stopped")
	}
	return firstErr
}

func (s *Server) Restart(bindAddress string, port int) error {
	if err := s.Stop(); err != nil {
		return err
	}
	return s.Start(bindAddress, port)
}

func (s *Server) acceptLoop(ln net.Listener) {
	defer s.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			// Check if we are stopping.
			s.mu.Lock()
			stillRunning := s.running && s.listener == ln
			s.mu.Unlock()
			if !stillRunning {
				return
			}
			continue
		}

		s.mu.Lock()
		s.activeConns[conn] = struct{}{}
		s.wg.Add(1)
		s.mu.Unlock()

		go func(c net.Conn) {
			defer func() {
				s.mu.Lock()
				delete(s.activeConns, c)
				s.mu.Unlock()
				_ = c.Close()
				s.wg.Done()
			}()
			s.handleConn(c)
		}(conn)
	}
}

func (s *Server) buildSSHConfig() *ssh.ServerConfig {
	cfg := &ssh.ServerConfig{
		PasswordCallback:  s.authenticatePassword,
		PublicKeyCallback: s.authenticatePublicKey,
		ServerVersion:     "SSH-2.0-NaviServer-SFTP",
	}
	cfg.AddHostKey(s.hostSigner)
	return cfg
}

func (s *Server) handleConn(rawConn net.Conn) {
	sshCfg := s.buildSSHConfig()
	sshConn, chans, reqs, err := ssh.NewServerConn(rawConn, sshCfg)
	if err != nil {
		return
	}
	defer func() { _ = sshConn.Close() }()

	// Reject all global requests (including tcpip-forward).
	go func() {
		for req := range reqs {
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}()

	ext := sshConn.Permissions.Extensions
	meta := sessionMeta{
		UserID:   ext["user_id"],
		Username: ext["username"],
		ServerID: ext["server_id"],
		RemoteIP: ext["remote_ip"],
		CanWrite: ext["can_write"] == "true",
	}
	serverRoot := ext["server_root"]

	for newChannel := range chans {
		// Reject everything except "session" (blocks direct-tcpip, forwarded-tcpip, etc.).
		if newChannel.ChannelType() != "session" {
			_ = newChannel.Reject(ssh.Prohibited, "only sftp sessions are allowed")
			continue
		}

		channel, requests, err := newChannel.Accept()
		if err != nil {
			continue
		}

		go s.handleSessionChannel(channel, requests, serverRoot, meta)
	}
}

func (s *Server) handleSessionChannel(channel ssh.Channel, requests <-chan *ssh.Request, serverRoot string, meta sessionMeta) {
	defer func() { _ = channel.Close() }()

	sftpStarted := false
	for req := range requests {
		switch req.Type {
		case "subsystem":
			subsys := parseSubsystemName(req.Payload)
			if subsys != "sftp" || sftpStarted {
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
				continue
			}

			fsHandler, err := NewFSHandler(serverRoot, meta, s.audit)
			if err != nil {
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
				return
			}

			sftpStarted = true
			if req.WantReply {
				_ = req.Reply(true, nil)
			}

			reqServer := pkgsftp.NewRequestServer(channel, fsHandler.Handlers())
			if err := reqServer.Serve(); err != nil && !errors.Is(err, io.EOF) {
				logging.Component("sftp").Warn("SFTP session ended with error", "user", meta.Username, "server", meta.ServerID, "error", err)
			}
			_ = reqServer.Close()
			return

		default:
			// Explicitly reject shell, exec, pty-req, env, x11-req, etc.
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}
}

func parseSubsystemName(payload []byte) string {
	if len(payload) < 4 {
		return ""
	}
	n := binary.BigEndian.Uint32(payload[:4])
	if int(4+n) > len(payload) {
		return ""
	}
	return string(payload[4 : 4+n])
}

func (s *Server) resolveCredentialsTarget(fullUser string) (*domain.User, *domain.Server, bool, string, error) {
	if s.store == nil {
		return nil, nil, false, "", errors.New("storage unavailable")
	}

	// Split <username>.<serverId>. Try last dot first, then earlier dots if needed.
	var user *domain.User
	var srv *domain.Server
	for idx := strings.LastIndex(fullUser, "."); idx > 0; idx = strings.LastIndex(fullUser[:idx], ".") {
		uName := fullUser[:idx]
		srvID := fullUser[idx+1:]
		if uName == "" || srvID == "" {
			continue
		}
		candidateUser, err := s.store.GetUserByUsername(uName)
		if err != nil {
			return nil, nil, false, "", err
		}
		if candidateUser == nil {
			continue
		}
		candidateSrv, err := s.store.GetServerByID(srvID)
		if err != nil {
			return nil, nil, false, "", err
		}
		if candidateSrv != nil {
			user = candidateUser
			srv = candidateSrv
			break
		}
	}

	if user == nil || srv == nil {
		return nil, nil, false, "", errors.New("invalid username or server")
	}

	// Check Fase 1 RBAC: require admin or files.read to connect.
	canRead := false
	canWrite := false
	if user.Role == "admin" {
		canRead = true
		canWrite = true
	} else {
		perms, err := s.store.GetPermissions(user.ID)
		if err != nil {
			return nil, nil, false, "", err
		}
		for _, p := range perms {
			if p.ServerID == srv.ID {
				canRead = p.Has(domain.PermFilesRead)
				canWrite = p.Has(domain.PermFilesWrite)
				break
			}
		}
	}

	if !canRead {
		return user, srv, false, "", errors.New("insufficient permissions")
	}

	folder := srv.FolderName
	if folder == "" {
		folder = srv.ID
	}
	if folder == "" || folder == "." || folder == ".." || filepath.Base(folder) != folder || strings.ContainsAny(folder, `/\`) {
		return user, srv, false, "", errors.New("invalid server folder")
	}
	serverRoot := filepath.Join(s.serversPath, folder)
	return user, srv, canWrite, serverRoot, nil
}

func remoteIP(conn ssh.ConnMetadata) string {
	if conn == nil || conn.RemoteAddr() == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err == nil && host != "" {
		return host
	}
	return conn.RemoteAddr().String()
}

func (s *Server) recordLoginAudit(action, userID, username, ip, serverID string, meta map[string]any) {
	if s.audit == nil {
		return
	}
	s.audit.RecordWithActor(userID, username, ip, action, "sftp", serverID, serverID, meta)
}

func (s *Server) allowPasswordAttempt(ip string) bool {
	if ip == "" {
		ip = "unknown"
	}
	now := time.Now()
	cutoff := now.Add(-sftpPasswordRateLimitWindow)

	s.pwAttemptMu.Lock()
	defer s.pwAttemptMu.Unlock()
	if s.pwAttempts == nil {
		s.pwAttempts = make(map[string][]time.Time)
	}
	entries := s.pwAttempts[ip]
	pruned := entries[:0]
	for _, ts := range entries {
		if ts.After(cutoff) {
			pruned = append(pruned, ts)
		}
	}
	if len(pruned) >= sftpPasswordRateLimitMax {
		s.pwAttempts[ip] = pruned
		return false
	}
	pruned = append(pruned, now)
	s.pwAttempts[ip] = pruned
	s.pwAttemptOps++
	if s.pwAttemptOps%256 == 0 {
		for k, list := range s.pwAttempts {
			if len(list) == 0 || !list[len(list)-1].After(cutoff) {
				delete(s.pwAttempts, k)
			}
		}
	}
	return true
}

func (s *Server) authenticatePassword(conn ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
	ip := remoteIP(conn)
	fullUser := conn.User()
	if !s.allowPasswordAttempt(ip) {
		logging.Component("sftp").Warn("SFTP password auth rate limited", "user", fullUser, "ip", ip)
		s.recordLoginAudit("sftp.login_failed", "", fullUser, ip, "", map[string]any{
			"auth_method": "password",
			"reason":      "rate_limited",
		})
		return nil, errors.New("authentication failed")
	}
	user, srv, canWrite, serverRoot, err := s.resolveCredentialsTarget(fullUser)
	if err != nil {
		var uid, uname, srvID string
		if user != nil {
			uid = user.ID
			uname = user.Username
		} else {
			uname = fullUser
		}
		if srv != nil {
			srvID = srv.ID
		}
		logging.Component("sftp").Warn("SFTP password auth failed", "user", uname, "server", srvID, "ip", ip, "reason", err.Error())
		s.recordLoginAudit("sftp.login_failed", uid, uname, ip, srvID, map[string]any{
			"auth_method": "password",
			"reason":      err.Error(),
		})
		return nil, errors.New("authentication failed")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), password); err != nil {
		logging.Component("sftp").Warn("SFTP password auth failed", "user", user.Username, "server", srv.ID, "ip", ip, "reason", "invalid_password")
		s.recordLoginAudit("sftp.login_failed", user.ID, user.Username, ip, srv.ID, map[string]any{
			"auth_method": "password",
			"reason":      "invalid_password",
		})
		return nil, errors.New("authentication failed")
	}

	s.recordLoginAudit("sftp.login", user.ID, user.Username, ip, srv.ID, map[string]any{
		"auth_method": "password",
		"can_write":   canWrite,
	})

	return &ssh.Permissions{
		Extensions: map[string]string{
			"user_id":     user.ID,
			"username":    user.Username,
			"server_id":   srv.ID,
			"can_write":   strconv.FormatBool(canWrite),
			"server_root": serverRoot,
			"remote_ip":   ip,
		},
	}, nil
}

func (s *Server) authenticatePublicKey(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
	ip := remoteIP(conn)
	fullUser := conn.User()
	user, srv, canWrite, serverRoot, err := s.resolveCredentialsTarget(fullUser)
	if err != nil {
		var uid, uname, srvID string
		if user != nil {
			uid = user.ID
			uname = user.Username
		} else {
			uname = fullUser
		}
		if srv != nil {
			srvID = srv.ID
		}
		logging.Component("sftp").Warn("SFTP public key auth failed", "user", uname, "server", srvID, "ip", ip, "reason", err.Error())
		s.recordLoginAudit("sftp.login_failed", uid, uname, ip, srvID, map[string]any{
			"auth_method": "publickey",
			"reason":      err.Error(),
		})
		return nil, errors.New("authentication failed")
	}

	fp := ssh.FingerprintSHA256(key)
	keys, err := s.store.ListUserSSHKeys(user.ID)
	if err != nil {
		return nil, errors.New("authentication failed")
	}

	var matched *domain.UserSSHKey
	keyWire := key.Marshal()
	for i := range keys {
		if keys[i].Fingerprint != fp {
			continue
		}
		parsed, _, _, _, parseErr := ssh.ParseAuthorizedKey([]byte(keys[i].PublicKey))
		if parseErr == nil && bytes.Equal(parsed.Marshal(), keyWire) {
			matched = &keys[i]
			break
		}
	}

	if matched == nil {
		logging.Component("sftp").Warn("SFTP public key auth failed", "user", user.Username, "server", srv.ID, "ip", ip, "reason", "unknown_key")
		s.recordLoginAudit("sftp.login_failed", user.ID, user.Username, ip, srv.ID, map[string]any{
			"auth_method": "publickey",
			"fingerprint": fp,
			"reason":      "unknown_key",
		})
		return nil, errors.New("unknown public key")
	}

	_ = s.store.TouchUserSSHKey(matched.ID, time.Now().UTC())

	s.recordLoginAudit("sftp.login", user.ID, user.Username, ip, srv.ID, map[string]any{
		"auth_method": "publickey",
		"key_id":      matched.ID,
		"fingerprint": fp,
		"can_write":   canWrite,
	})

	return &ssh.Permissions{
		Extensions: map[string]string{
			"user_id":     user.ID,
			"username":    user.Username,
			"server_id":   srv.ID,
			"can_write":   strconv.FormatBool(canWrite),
			"server_root": serverRoot,
			"remote_ip":   ip,
		},
	}, nil
}
