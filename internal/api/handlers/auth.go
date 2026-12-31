package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"naviserver/internal/audit"
	"naviserver/internal/auth"
	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"naviserver/internal/storage"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type LoginRequest struct {
	Username     string `json:"username"`
	Password     string `json:"password"`
	TOTPCode     string `json:"totp_code,omitempty"`
	RecoveryCode string `json:"recovery_code,omitempty"`
}

type LoginResponse struct {
	Token          string       `json:"token"`
	User           *domain.User `json:"user,omitempty"`
	Requires2FA    bool         `json:"requires_2fa,omitempty"`
	ChallengeToken string       `json:"challenge_token,omitempty"`
}

type RegisterRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

const (
	minSetupPasswordLength = 8
	errUserNotFound        = "User not found"
)

type AuthHandler struct {
	*BaseHandler
	setupMu sync.Mutex
}

func (h *AuthHandler) secureAuthCookie(r *http.Request) bool {
	if r != nil && r.TLS != nil {
		return true
	}
	if h.Config == nil || !h.Config.API.TrustProxy || r == nil {
		return false
	}

	forwardedProto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])
	return strings.EqualFold(forwardedProto, "https")
}

func (h *AuthHandler) setAuthCookie(w http.ResponseWriter, r *http.Request, cookie *http.Cookie) {
	cookie.Secure = true
	if h.secureAuthCookie(r) {
		http.SetCookie(w, cookie)
		return
	}

	// Direct HTTP is retained for local deployments. Serialize the cookie as
	// secure first, then remove only the Secure attribute for that explicit case.
	serialized := strings.Replace(cookie.String(), "; Secure", "", 1)
	w.Header().Add("Set-Cookie", serialized)
}

func (h *AuthHandler) issueSession(w http.ResponseWriter, r *http.Request, user *domain.User) (string, error) {
	now := time.Now().UTC()
	expiresAt := now.Add(time.Hour * 24 * 7)
	jti := uuid.NewString()

	if h.Store != nil {
		sess := &domain.UserSession{
			ID:         jti,
			UserID:     user.ID,
			UserAgent:  r.UserAgent(),
			IPAddress:  audit.ClientIP(r, h.trustProxy()),
			CreatedAt:  now,
			LastUsedAt: now,
			ExpiresAt:  expiresAt,
		}
		if err := h.Store.CreateSession(sess); err != nil {
			return "", err
		}
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id":  user.ID,
		"username": user.Username,
		"role":     user.Role,
		"jti":      jti,
		"exp":      expiresAt.Unix(),
	})

	tokenString, err := token.SignedString([]byte(h.Config.JWTSecret))
	if err != nil {
		return "", err
	}

	h.setAuthCookie(w, r, &http.Cookie{
		Name:     "token",
		Value:    tokenString,
		Expires:  expiresAt,
		HttpOnly: true,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
	})

	return tokenString, nil
}

func (h *AuthHandler) verifyUser2FACode(user *domain.User, totpCode, recoveryCode string) bool {
	if totpCode != "" && auth.ValidateTOTPCode(user.TOTPSecret, totpCode, time.Now().UTC()) {
		return true
	}
	candidate := recoveryCode
	if candidate == "" {
		candidate = totpCode
	}
	if candidate != "" && len(user.RecoveryCodes) > 0 {
		if remaining, ok := auth.ConsumeRecoveryCode(user.RecoveryCodes, candidate); ok {
			user.RecoveryCodes = remaining
			if h.Store != nil {
				_ = h.Store.UpdateUserRecoveryCodes(user.ID, remaining)
			}
			return true
		}
	}
	return false
}

func (h *AuthHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	user, err := h.Store.GetUserByUsername(req.Username)
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if user == nil {
		ip := audit.ClientIP(r, h.trustProxy())
		logging.Component("auth").Warn("login failed", "username", req.Username, "reason", "invalid_credentials", "ip", ip)
		h.recordAuditWithActor(r, "", req.Username, "auth.login_failed", "user", "", "", map[string]any{
			"username": req.Username,
			"reason":   "invalid_credentials",
		})
		h.emitWebhook(domain.WebhookEventAuthLoginFailed, "", map[string]any{
			"username": req.Username,
			"reason":   "invalid_credentials",
			"ip":       ip,
		})
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		ip := audit.ClientIP(r, h.trustProxy())
		logging.Component("auth").Warn("login failed", "username", user.Username, "reason", "invalid_credentials", "ip", ip)
		h.recordAuditWithActor(r, user.ID, user.Username, "auth.login_failed", "user", user.ID, "", map[string]any{
			"username": req.Username,
			"reason":   "invalid_credentials",
		})
		h.emitWebhook(domain.WebhookEventAuthLoginFailed, "", map[string]any{
			"username": req.Username,
			"reason":   "invalid_credentials",
			"ip":       ip,
		})
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	if user.TOTPEnabled {
		if strings.TrimSpace(req.TOTPCode) == "" && strings.TrimSpace(req.RecoveryCode) == "" {
			challenge := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
				"type":    "2fa_challenge",
				"user_id": user.ID,
				"exp":     time.Now().UTC().Add(5 * time.Minute).Unix(),
			})
			challengeToken, err := challenge.SignedString([]byte(h.Config.JWTSecret))
			if err != nil {
				http.Error(w, "Error signing challenge token", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(LoginResponse{
				Requires2FA:    true,
				ChallengeToken: challengeToken,
			})
			return
		}

		if !h.verifyUser2FACode(user, req.TOTPCode, req.RecoveryCode) {
			ip := audit.ClientIP(r, h.trustProxy())
			logging.Component("auth").Warn("login failed", "username", user.Username, "reason", "invalid_2fa_code", "ip", ip)
			h.recordAuditWithActor(r, user.ID, user.Username, "auth.login_failed", "user", user.ID, "", map[string]any{
				"username": user.Username,
				"reason":   "invalid_2fa_code",
			})
			h.emitWebhook(domain.WebhookEventAuthLoginFailed, "", map[string]any{
				"username": user.Username,
				"reason":   "invalid_2fa_code",
				"ip":       ip,
			})
			http.Error(w, "Invalid 2FA code", http.StatusUnauthorized)
			return
		}
	}

	if _, err := h.issueSession(w, r, user); err != nil {
		http.Error(w, "Error signing token", http.StatusInternalServerError)
		return
	}

	logging.Component("auth").Info("user logged in", "username", user.Username, "role", user.Role, "totp", user.TOTPEnabled, "ip", audit.ClientIP(r, h.trustProxy()))
	h.recordAuditWithActor(r, user.ID, user.Username, "auth.login", "user", user.ID, "", map[string]any{
		"totp_used": user.TOTPEnabled,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(LoginResponse{
		Token: "",
		User:  user,
	})
}

func (h *AuthHandler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	if h.Store != nil && h.Config != nil && h.Config.JWTSecret != "" {
		var tokenString string
		if cookie, err := r.Cookie("token"); err == nil {
			tokenString = cookie.Value
		}
		if tokenString == "" {
			authHeader := r.Header.Get("Authorization")
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				tokenString = strings.TrimSpace(parts[1])
			}
		}
		if tokenString != "" && !strings.HasPrefix(tokenString, "nvs_") {
			token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
				if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, fmt.Errorf("unexpected signing method")
				}
				return []byte(h.Config.JWTSecret), nil
			})
			if err == nil && token != nil && token.Valid {
				if claims, ok := token.Claims.(jwt.MapClaims); ok {
					if jti, _ := claims["jti"].(string); jti != "" {
						_ = h.Store.RevokeSession(jti)
					}
				}
			}
		}
	}

	h.setAuthCookie(w, r, &http.Cookie{
		Name:     "token",
		Value:    "",
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusOK)
}

func validateSetupPassword(password string) string {
	if utf8.RuneCountInString(password) < minSetupPasswordLength {
		return fmt.Sprintf("Password must be at least %d characters", minSetupPasswordLength)
	}
	var hasUpper, hasLower, hasDigit, hasSpecial bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		case !unicode.IsSpace(r):
			hasSpecial = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit || !hasSpecial {
		return "Password must include uppercase and lowercase letters, numbers, and special characters"
	}
	return ""
}

func (h *AuthHandler) HandleSetup(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, errInvalidJSON, http.StatusBadRequest)
		return
	}

	if req.Username == "" || req.Password == "" {
		http.Error(w, "Username and password required", http.StatusBadRequest)
		return
	}

	if strings.Contains(req.Username, " ") {
		http.Error(w, "Username cannot contain spaces", http.StatusBadRequest)
		return
	}

	if msg := validateSetupPassword(req.Password); msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	h.setupMu.Lock()
	defer h.setupMu.Unlock()

	users, err := h.Store.ListUsers()
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if len(users) > 0 {
		http.Error(w, "Setup already completed", http.StatusForbidden)
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Error hashing password", http.StatusInternalServerError)
		return
	}

	newUser := &domain.User{
		ID:       uuid.NewString(),
		Username: req.Username,
		Password: string(hashedPassword),
		Role:     "admin",
	}

	if err := h.Store.CreateInitialAdminUser(newUser); err != nil {
		if errors.Is(err, storage.ErrSetupAlreadyCompleted) {
			http.Error(w, "Setup already completed", http.StatusForbidden)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if _, err := h.issueSession(w, r, newUser); err != nil {
		http.Error(w, "Error signing token", http.StatusInternalServerError)
		return
	}

	logging.Component("auth").Info("initial admin setup completed", "username", newUser.Username, "ip", audit.ClientIP(r, h.trustProxy()))
	h.recordAuditWithActor(r, newUser.ID, newUser.Username, "user.created", "user", newUser.ID, "", map[string]any{
		"role":  "admin",
		"setup": true,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(LoginResponse{
		Token: "",
		User:  newUser,
	})
}

func (h *AuthHandler) HandleCheckSetup(w http.ResponseWriter, r *http.Request) {
	users, err := h.Store.ListUsers()
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{
		"setup_needed": len(users) == 0,
	})
}

func (h *AuthHandler) HandleMe(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	userID := ctxData["id"]
	user, err := h.Store.GetUserByID(userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if user == nil {
		http.Error(w, errUserNotFound, http.StatusNotFound)
		return
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(user)
}

// --- 2FA / TOTP Endpoints ---

func (h *AuthHandler) Handle2FAStatus(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	user, err := h.Store.GetUserByID(ctxData["id"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if user == nil {
		http.Error(w, errUserNotFound, http.StatusNotFound)
		return
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(map[string]any{
		"enabled":                  user.TOTPEnabled,
		"recovery_codes_remaining": len(user.RecoveryCodes),
	})
}

func (h *AuthHandler) Handle2FASetup(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	user, err := h.Store.GetUserByID(ctxData["id"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if user == nil {
		http.Error(w, errUserNotFound, http.StatusNotFound)
		return
	}

	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		http.Error(w, "Failed to generate TOTP secret", http.StatusInternalServerError)
		return
	}

	if err := h.Store.SetUserTOTPSecret(user.ID, secret); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	otpauthURL := auth.BuildOTPAuthURL("NaviServer", user.Username, secret)
	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(map[string]string{
		"secret":      secret,
		"otpauth_url": otpauthURL,
	})
}

func (h *AuthHandler) Handle2FAEnable(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, errInvalidJSON, http.StatusBadRequest)
		return
	}

	user, err := h.Store.GetUserByID(ctxData["id"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if user == nil {
		http.Error(w, errUserNotFound, http.StatusNotFound)
		return
	}
	if user.TOTPSecret == "" {
		http.Error(w, "2FA setup has not been initiated", http.StatusBadRequest)
		return
	}

	if !auth.ValidateTOTPCode(user.TOTPSecret, req.Code, time.Now().UTC()) {
		logging.Component("auth").Warn("2FA enable failed", "username", user.Username, "reason", "invalid_totp_code", "ip", audit.ClientIP(r, h.trustProxy()))
		http.Error(w, "Invalid TOTP code", http.StatusUnauthorized)
		return
	}

	plainCodes, hashes, err := auth.GenerateRecoveryCodes(10)
	if err != nil {
		http.Error(w, "Failed to generate recovery codes", http.StatusInternalServerError)
		return
	}

	if err := h.Store.EnableUserTOTP(user.ID, hashes); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	logging.Component("auth").Info("2FA enabled", "username", user.Username, "ip", audit.ClientIP(r, h.trustProxy()))
	h.recordAudit(r, "auth.2fa_enabled", "user", user.ID, "", nil)

	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(map[string]any{
		"recovery_codes": plainCodes,
	})
}

func (h *AuthHandler) Handle2FADisable(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, errInvalidJSON, http.StatusBadRequest)
		return
	}

	user, err := h.Store.GetUserByID(ctxData["id"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if user == nil {
		http.Error(w, errUserNotFound, http.StatusNotFound)
		return
	}
	if !user.TOTPEnabled {
		http.Error(w, "2FA is not enabled", http.StatusBadRequest)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		logging.Component("auth").Warn("2FA disable failed", "username", user.Username, "reason", "invalid_password", "ip", audit.ClientIP(r, h.trustProxy()))
		http.Error(w, "Invalid password", http.StatusUnauthorized)
		return
	}

	if !h.verifyUser2FACode(user, req.Code, req.Code) {
		logging.Component("auth").Warn("2FA disable failed", "username", user.Username, "reason", "invalid_2fa_code", "ip", audit.ClientIP(r, h.trustProxy()))
		http.Error(w, "Invalid 2FA code", http.StatusUnauthorized)
		return
	}

	if err := h.Store.DisableUserTOTP(user.ID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	logging.Component("auth").Info("2FA disabled", "username", user.Username, "ip", audit.ClientIP(r, h.trustProxy()))
	h.recordAudit(r, "auth.2fa_disabled", "user", user.ID, "", nil)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{
		"disabled": true,
	})
}

func (h *AuthHandler) Handle2FAVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChallengeToken string `json:"challenge_token"`
		Code           string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.ChallengeToken) == "" || strings.TrimSpace(req.Code) == "" {
		http.Error(w, "challenge_token and code are required", http.StatusBadRequest)
		return
	}

	token, err := jwt.Parse(req.ChallengeToken, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(h.Config.JWTSecret), nil
	})
	if err != nil || !token.Valid {
		http.Error(w, "Invalid or expired challenge token", http.StatusUnauthorized)
		return
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || claims["type"] != "2fa_challenge" {
		http.Error(w, "Invalid challenge token", http.StatusUnauthorized)
		return
	}

	userID, _ := claims["user_id"].(string)
	user, err := h.Store.GetUserByID(userID)
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if user == nil || !user.TOTPEnabled {
		http.Error(w, "Invalid challenge token", http.StatusUnauthorized)
		return
	}

	if !h.verifyUser2FACode(user, req.Code, req.Code) {
		ip := audit.ClientIP(r, h.trustProxy())
		logging.Component("auth").Warn("2FA verification failed", "username", user.Username, "reason", "invalid_2fa_code", "ip", ip)
		h.recordAuditWithActor(r, user.ID, user.Username, "auth.login_failed", "user", user.ID, "", map[string]any{
			"username": user.Username,
			"reason":   "invalid_2fa_code",
		})
		h.emitWebhook(domain.WebhookEventAuthLoginFailed, "", map[string]any{
			"username": user.Username,
			"reason":   "invalid_2fa_code",
			"ip":       ip,
		})
		http.Error(w, "Invalid 2FA code", http.StatusUnauthorized)
		return
	}

	tokenString, err := h.issueSession(w, r, user)
	if err != nil {
		http.Error(w, "Error signing token", http.StatusInternalServerError)
		return
	}

	logging.Component("auth").Info("user logged in via 2FA", "username", user.Username, "role", user.Role, "ip", audit.ClientIP(r, h.trustProxy()))
	h.recordAuditWithActor(r, user.ID, user.Username, "auth.login", "user", user.ID, "", map[string]any{
		"totp_used": true,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(LoginResponse{
		Token: tokenString,
		User:  user,
	})
}

// --- Session Management Endpoints ---

func (h *AuthHandler) HandleListSessions(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	sessions, err := h.Store.ListActiveSessions(ctxData["id"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	currentJTI := ctxData["jti"]
	for i := range sessions {
		if currentJTI != "" && sessions[i].ID == currentJTI {
			sessions[i].Current = true
		}
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(sessions)
}

func (h *AuthHandler) HandleRevokeSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing session ID", http.StatusBadRequest)
		return
	}

	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	sess, err := h.Store.GetSession(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if sess == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}
	if sess.UserID != ctxData["id"] && ctxData["role"] != "admin" {
		http.Error(w, errForbidden, http.StatusForbidden)
		return
	}

	if err := h.Store.RevokeSession(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "auth.session_revoked", "session", id, "", map[string]any{
		"target_user_id": sess.UserID,
	})

	w.WriteHeader(http.StatusNoContent)
}

// --- Personal API Keys Endpoints ---

func (h *AuthHandler) HandleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	keys, err := h.Store.ListAPIKeys(ctxData["id"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(keys)
}

func (h *AuthHandler) HandleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	var req struct {
		Name          string   `json:"name"`
		Scopes        []string `json:"scopes"`
		ExpiresInDays *int     `json:"expires_in_days,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, errInvalidJSON, http.StatusBadRequest)
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		http.Error(w, "API key name is required", http.StatusBadRequest)
		return
	}

	if len(req.Scopes) == 0 {
		http.Error(w, "At least one scope is required", http.StatusBadRequest)
		return
	}

	validScopes := make([]string, 0, len(req.Scopes))
	seen := make(map[string]struct{}, len(req.Scopes))
	for _, s := range req.Scopes {
		s = strings.TrimSpace(s)
		if !domain.IsValidAPIKeyScope(s) {
			http.Error(w, "Invalid scope: "+s, http.StatusBadRequest)
			return
		}
		if _, dup := seen[s]; !dup {
			seen[s] = struct{}{}
			validScopes = append(validScopes, s)
		}
	}

	var expiresAt *time.Time
	if req.ExpiresInDays != nil {
		if *req.ExpiresInDays <= 0 {
			http.Error(w, "expires_in_days must be positive", http.StatusBadRequest)
			return
		}
		t := time.Now().UTC().Add(time.Duration(*req.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &t
	}

	plaintextKey, prefix, keyHash, err := auth.GenerateAPIKey()
	if err != nil {
		http.Error(w, "Failed to generate API key", http.StatusInternalServerError)
		return
	}

	apiKey := &domain.UserAPIKey{
		ID:        uuid.NewString(),
		UserID:    ctxData["id"],
		Name:      req.Name,
		Prefix:    prefix,
		KeyHash:   keyHash,
		Scopes:    validScopes,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now().UTC(),
	}

	if err := h.Store.CreateAPIKey(apiKey); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "auth.api_key_created", "api_key", apiKey.ID, "", map[string]any{
		"name":   apiKey.Name,
		"prefix": apiKey.Prefix,
		"scopes": apiKey.Scopes,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{
		"api_key": apiKey,
		"key":     plaintextKey,
	})
}

func (h *AuthHandler) HandleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing API key ID", http.StatusBadRequest)
		return
	}

	ctxData, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	key, err := h.Store.GetAPIKeyByID(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if key == nil {
		http.Error(w, "API key not found", http.StatusNotFound)
		return
	}
	if key.UserID != ctxData["id"] && ctxData["role"] != "admin" {
		http.Error(w, errForbidden, http.StatusForbidden)
		return
	}

	if err := h.Store.DeleteAPIKey(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "auth.api_key_revoked", "api_key", id, "", map[string]any{
		"name":   key.Name,
		"prefix": key.Prefix,
	})

	w.WriteHeader(http.StatusNoContent)
}
