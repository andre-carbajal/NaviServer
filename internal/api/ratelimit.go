package api

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"naviserver/internal/audit"
	"naviserver/internal/logging"
)

const (
	DefaultAuthRateLimitMax    = 10
	DefaultAuthRateLimitWindow = time.Minute

	DefaultPublicRateLimitMax    = 30
	DefaultPublicRateLimitWindow = time.Minute
)

type RateLimitRule struct {
	MaxRequests int
	Window      time.Duration
}

type RateLimitConfig struct {
	Auth   RateLimitRule
	Public RateLimitRule
}

func DefaultRateLimitConfig() RateLimitConfig {
	cfg := RateLimitConfig{
		Auth: RateLimitRule{
			MaxRequests: DefaultAuthRateLimitMax,
			Window:      DefaultAuthRateLimitWindow,
		},
		Public: RateLimitRule{
			MaxRequests: DefaultPublicRateLimitMax,
			Window:      DefaultPublicRateLimitWindow,
		},
	}

	if v := envPositiveInt("NAVISERVER_RATE_LIMIT_AUTH_MAX"); v > 0 {
		cfg.Auth.MaxRequests = v
	}
	if v := envPositiveInt("NAVISERVER_RATE_LIMIT_AUTH_WINDOW_SECONDS"); v > 0 {
		cfg.Auth.Window = time.Duration(v) * time.Second
	}
	if v := envPositiveInt("NAVISERVER_RATE_LIMIT_PUBLIC_MAX"); v > 0 {
		cfg.Public.MaxRequests = v
	}
	if v := envPositiveInt("NAVISERVER_RATE_LIMIT_PUBLIC_WINDOW_SECONDS"); v > 0 {
		cfg.Public.Window = time.Duration(v) * time.Second
	}

	return cfg
}

func envPositiveInt(key string) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
	now     func() time.Time
	ops     int
}

func NewRateLimiter() *RateLimiter {
	return &RateLimiter{
		buckets: make(map[string][]time.Time),
		now:     time.Now,
	}
}

// Allow checks whether a request for key is within maxRequests per window.
// If rejected, retryAfter indicates how long the caller should wait.
func (rl *RateLimiter) Allow(key string, maxRequests int, window time.Duration) (bool, time.Duration) {
	if maxRequests <= 0 || window <= 0 {
		return true, 0
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	cutoff := now.Add(-window)

	entries := rl.buckets[key]
	pruned := entries[:0]
	for _, ts := range entries {
		if ts.After(cutoff) {
			pruned = append(pruned, ts)
		}
	}

	if len(pruned) >= maxRequests {
		rl.buckets[key] = pruned
		oldest := pruned[0]
		retryAfter := window - now.Sub(oldest)
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return false, retryAfter
	}

	pruned = append(pruned, now)
	rl.buckets[key] = pruned

	rl.ops++
	if rl.ops%256 == 0 {
		rl.cleanupLocked(now, window)
	}

	return true, 0
}

func (rl *RateLimiter) cleanupLocked(now time.Time, maxWindow time.Duration) {
	cutoff := now.Add(-maxWindow)
	for k, entries := range rl.buckets {
		if len(entries) == 0 || !entries[len(entries)-1].After(cutoff) {
			delete(rl.buckets, k)
		}
	}
}

func (rl *RateLimiter) Middleware(bucketName string, rule RateLimitRule, trustProxy bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rl == nil || rule.MaxRequests <= 0 || rule.Window <= 0 {
			next.ServeHTTP(w, r)
			return
		}
		ip := audit.ClientIP(r, trustProxy)
		if ip == "" {
			ip = "unknown"
		}
		key := bucketName + ":" + ip
		allowed, retryAfter := rl.Allow(key, rule.MaxRequests, rule.Window)
		if !allowed {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			logging.Component("http").Warn("rate limit exceeded",
				"bucket", bucketName,
				"ip", ip,
				"method", r.Method,
				"path", logging.SanitizeRequestPath(r.URL),
				"retry_after_s", seconds,
			)
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":       "Too many requests. Please try again later.",
				"retry_after": seconds,
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}
