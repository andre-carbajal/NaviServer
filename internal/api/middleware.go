package api

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
	"time"

	"naviserver/internal/audit"
	"naviserver/internal/auth"
	"naviserver/internal/domain"
	"naviserver/internal/logging"

	"github.com/golang-jwt/jwt/v5"
)

func (api *Server) AuthMiddleware(next http.Handler, requiredRole string, secretKey string) http.Handler {
	trustProxy := api.Config != nil && api.Config.API.TrustProxy
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authLog := logging.Component("auth")
		ip := audit.ClientIP(r, trustProxy)
		path := logging.SanitizeRequestPath(r.URL)

		if r.Header.Get("X-NaviServer-Client") == "CLI" {
			if api.isValidCLIToken(r.Header.Get("X-NaviServer-CLI-Token")) {
				setRequestLogUser(r.Context(), "cli")
				ctx := context.WithValue(r.Context(), domain.UserContextKey, map[string]string{
					"id":        "cli",
					"username":  "cli",
					"role":      "admin",
					"auth_type": "cli",
				})
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			authLog.Warn("invalid CLI token", "ip", ip, "path", path)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		var tokenString string
		cookie, err := r.Cookie("token")
		if err == nil {
			tokenString = cookie.Value
		}

		if tokenString == "" {
			authHeader := r.Header.Get("Authorization")
			if authHeader != "" {
				parts := strings.SplitN(authHeader, " ", 2)
				if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
					tokenString = strings.TrimSpace(parts[1])
				}
			}
		}

		if tokenString == "" {
			tokenString = r.URL.Query().Get("token")
		}

		if tokenString == "" {
			authLog.Debug("missing auth credentials", "ip", ip, "path", path)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Personal API Key authentication (Authorization: Bearer nvs_...)
		if strings.HasPrefix(tokenString, "nvs_") {
			api.authenticateAPIKey(w, r, next, requiredRole, tokenString)
			return
		}

		token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
			}
			return []byte(secretKey), nil
		})

		if err != nil || !token.Valid {
			authLog.Warn("invalid JWT token", "ip", ip, "path", path)
			http.Error(w, "Invalid token", http.StatusUnauthorized)
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			authLog.Warn("invalid JWT claims", "ip", ip, "path", path)
			http.Error(w, "Invalid token claims", http.StatusUnauthorized)
			return
		}

		// Reject 2FA challenge tokens from accessing authenticated routes.
		if tokenType, _ := claims["type"].(string); tokenType == "2fa_challenge" {
			authLog.Warn("rejected 2FA challenge token on protected route", "ip", ip, "path", path)
			http.Error(w, "Invalid token", http.StatusUnauthorized)
			return
		}

		userID, ok := claims["user_id"].(string)
		if !ok {
			authLog.Warn("missing user ID in JWT", "ip", ip, "path", path)
			http.Error(w, "Invalid user ID in token", http.StatusUnauthorized)
			return
		}

		role, ok := claims["role"].(string)
		if !ok {
			authLog.Warn("missing role in JWT", "ip", ip, "path", path)
			http.Error(w, "Invalid role in token", http.StatusUnauthorized)
			return
		}

		username, _ := claims["username"].(string)
		jti, _ := claims["jti"].(string)

		// Enforce session revocation when store is available and token carries a jti.
		if api.Store != nil && jti != "" {
			revoked, err := api.Store.IsSessionRevoked(jti)
			if err != nil || revoked {
				authLog.Warn("rejected revoked session", "user", username, "ip", ip, "path", path)
				http.Error(w, "Session revoked", http.StatusUnauthorized)
				return
			}
			_ = api.Store.TouchSession(jti, time.Now().UTC())
		}

		if requiredRole != "" && role != requiredRole {
			if requiredRole == "admin" && role != "admin" {
				authLog.Warn("forbidden route access", "user", username, "role", role, "required_role", requiredRole, "ip", ip, "path", path)
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
		}

		userMap := map[string]string{
			"id":        userID,
			"role":      role,
			"auth_type": "jwt",
		}
		if username != "" {
			userMap["username"] = username
			setRequestLogUser(r.Context(), username)
		} else {
			setRequestLogUser(r.Context(), userID)
		}
		if jti != "" {
			userMap["jti"] = jti
		}

		ctx := context.WithValue(r.Context(), domain.UserContextKey, userMap)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (api *Server) authenticateAPIKey(w http.ResponseWriter, r *http.Request, next http.Handler, requiredRole string, rawKey string) {
	trustProxy := api.Config != nil && api.Config.API.TrustProxy
	authLog := logging.Component("auth")
	ip := audit.ClientIP(r, trustProxy)
	path := logging.SanitizeRequestPath(r.URL)

	if api.Store == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	keyHash := auth.HashAPIKey(rawKey)
	apiKey, err := api.Store.GetAPIKeyByHash(keyHash)
	if err != nil || apiKey == nil {
		authLog.Warn("invalid API key", "ip", ip, "path", path)
		http.Error(w, "Invalid API key", http.StatusUnauthorized)
		return
	}

	if apiKey.ExpiresAt != nil && time.Now().UTC().After(*apiKey.ExpiresAt) {
		authLog.Warn("expired API key", "key_id", apiKey.ID, "ip", ip, "path", path)
		http.Error(w, "API key expired", http.StatusUnauthorized)
		return
	}

	user, err := api.Store.GetUserByID(apiKey.UserID)
	if err != nil || user == nil {
		authLog.Warn("API key owner not found", "key_id", apiKey.ID, "ip", ip, "path", path)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	if requiredRole == "admin" {
		if user.Role != "admin" || !apiKeyHasAdminScope(apiKey.Scopes) {
			authLog.Warn("API key lacks admin scope", "user", user.Username, "key_id", apiKey.ID, "ip", ip, "path", path)
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
	}

	_ = api.Store.TouchAPIKey(apiKey.ID, time.Now().UTC())
	setRequestLogUser(r.Context(), user.Username)

	ctx := context.WithValue(r.Context(), domain.UserContextKey, map[string]string{
		"id":         user.ID,
		"username":   user.Username,
		"role":       user.Role,
		"auth_type":  "api_key",
		"api_key_id": apiKey.ID,
	})
	ctx = context.WithValue(ctx, domain.APIKeyScopesContextKey, apiKey.Scopes)

	next.ServeHTTP(w, r.WithContext(ctx))
}

func apiKeyHasAdminScope(scopes []string) bool {
	for _, s := range scopes {
		if s == "*" || s == "admin" {
			return true
		}
	}
	return false
}

func (api *Server) isValidCLIToken(token string) bool {
	if api.Config == nil {
		return false
	}

	expected := strings.TrimSpace(api.Config.CLIToken)
	provided := strings.TrimSpace(token)
	if expected == "" || provided == "" {
		return false
	}

	if len(expected) != len(provided) {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}
