package logging

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	EnvLogLevel  = "NAVISERVER_LOG_LEVEL"
	EnvLogFormat = "NAVISERVER_LOG_FORMAT"
	EnvLogColor  = "NAVISERVER_LOG_COLOR"
)

// Options controls logger initialization.
type Options struct {
	Level  slog.Level
	Format string // "text" or "json"
	Color  bool
	Output io.Writer
}

var (
	configMu      sync.RWMutex
	currentFormat           = "text"
	currentColor            = false
	currentLevel            = slog.LevelInfo
	currentOutput io.Writer = os.Stderr
)

// Init configures the global slog default logger and stdlib log bridge from environment variables.
func Init() *slog.Logger {
	return InitWithOptions(OptionsFromEnv())
}

// OptionsFromEnv reads logging configuration from NAVISERVER_LOG_* environment variables.
func OptionsFromEnv() Options {
	level := ParseLevel(os.Getenv(EnvLogLevel))
	format := ParseFormat(os.Getenv(EnvLogFormat))
	color := ResolveColor(os.Getenv(EnvLogColor), os.Stderr)
	return Options{
		Level:  level,
		Format: format,
		Color:  color,
		Output: os.Stderr,
	}
}

// InitWithOptions configures the global slog default logger with explicit options.
func InitWithOptions(opts Options) *slog.Logger {
	if opts.Output == nil {
		opts.Output = os.Stderr
	}
	format := ParseFormat(opts.Format)

	configMu.Lock()
	currentFormat = format
	currentColor = opts.Color
	currentLevel = opts.Level
	currentOutput = opts.Output
	configMu.Unlock()

	h := NewHandler(opts.Output, Options{
		Level:  opts.Level,
		Format: format,
		Color:  opts.Color,
		Output: opts.Output,
	})
	root := slog.New(h)
	slog.SetDefault(root)
	return root
}

// NewHandler constructs either a ConsoleHandler ("text") or slog.JSONHandler ("json").
func NewHandler(w io.Writer, opts Options) slog.Handler {
	if w == nil {
		w = os.Stderr
	}
	if ParseFormat(opts.Format) == "json" {
		return slog.NewJSONHandler(w, &slog.HandlerOptions{
			Level:       opts.Level,
			ReplaceAttr: RedactAttr,
		})
	}
	return NewConsoleHandler(w, ConsoleOptions{
		Level:       opts.Level,
		Color:       opts.Color,
		ReplaceAttr: RedactAttr,
	})
}

// Component returns a logger tagged with the given subsystem component name.
func Component(name string) *slog.Logger {
	return slog.Default().With("component", name)
}

// StdLogger returns a *log.Logger that forwards messages to the given component at the given level.
// Useful for http.Server.ErrorLog and other stdlib hooks.
func StdLogger(component string, level slog.Level) *log.Logger {
	return slog.NewLogLogger(Component(component).Handler(), level)
}

// ParseLevel parses NAVISERVER_LOG_LEVEL values (debug, info, warn, error). Defaults to slog.LevelInfo.
func ParseLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// ParseFormat parses NAVISERVER_LOG_FORMAT values (text, json). Defaults to "text".
func ParseFormat(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "json") {
		return "json"
	}
	return "text"
}

// ResolveColor determines whether ANSI color output should be enabled.
func ResolveColor(mode string, w io.Writer) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "always", "true", "1":
		return true
	case "never", "false", "0":
		return false
	default: // "auto"
		if _, noColor := os.LookupEnv("NO_COLOR"); noColor {
			return false
		}
		f, ok := w.(*os.File)
		if !ok {
			return false
		}
		info, err := f.Stat()
		if err != nil {
			return false
		}
		return (info.Mode() & os.ModeCharDevice) != 0
	}
}

var sensitiveKeySubstrings = []string{
	"token",
	"secret",
	"password",
	"authorization",
	"cookie",
	"api_key",
	"apikey",
	"jwt",
	"totp",
	"recovery",
}

// IsSensitiveKey reports whether a log attribute key may contain a secret value.
func IsSensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "" {
		return false
	}
	for _, sub := range sensitiveKeySubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}

// RedactAttr is a slog ReplaceAttr function that masks sensitive keys with "***".
func RedactAttr(_ []string, a slog.Attr) slog.Attr {
	if IsSensitiveKey(a.Key) {
		return slog.String(a.Key, "***")
	}
	if a.Value.Kind() == slog.KindGroup {
		attrs := a.Value.Group()
		redacted := make([]slog.Attr, len(attrs))
		for i, child := range attrs {
			redacted[i] = RedactAttr(nil, child)
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(redacted...)}
	}
	return a
}

// SanitizeURL removes sensitive query parameters (such as token=) from a URL or request path+query string.
func SanitizeURL(raw string) string {
	if raw == "" || !strings.Contains(raw, "?") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		// Fallback: strip query string completely if unparseable
		if idx := strings.IndexByte(raw, '?'); idx >= 0 {
			return raw[:idx]
		}
		return raw
	}
	q := u.Query()
	changed := false
	for key := range q {
		if IsSensitiveKey(key) {
			q.Del(key)
			changed = true
		}
	}
	if !changed {
		return raw
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// SanitizeRequestPath formats a request's path and sanitized query string without sensitive query parameters.
func SanitizeRequestPath(u *url.URL) string {
	if u == nil {
		return ""
	}
	if u.RawQuery == "" {
		return u.Path
	}
	return SanitizeURL(u.Path + "?" + u.RawQuery)
}

// ConsoleOptions configures ConsoleHandler.
type ConsoleOptions struct {
	Level       slog.Leveler
	Color       bool
	ReplaceAttr func(groups []string, a slog.Attr) slog.Attr
}

// ConsoleHandler is a concise, human-friendly slog.Handler writing aligned single-line records.
// Format: 15:04:05.000 INF [component] message key=val
type ConsoleHandler struct {
	mu        *sync.Mutex
	w         io.Writer
	opts      ConsoleOptions
	component string
	preAttrs  []slog.Attr
	groups    []string
}

// NewConsoleHandler creates a ConsoleHandler writing to w.
func NewConsoleHandler(w io.Writer, opts ConsoleOptions) *ConsoleHandler {
	if opts.Level == nil {
		opts.Level = slog.LevelInfo
	}
	return &ConsoleHandler{
		mu:   &sync.Mutex{},
		w:    w,
		opts: opts,
	}
}

func (h *ConsoleHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.opts.Level.Level()
}

func (h *ConsoleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	clone := *h
	clone.preAttrs = make([]slog.Attr, len(h.preAttrs), len(h.preAttrs)+len(attrs))
	copy(clone.preAttrs, h.preAttrs)
	for _, a := range attrs {
		if len(h.groups) == 0 && a.Key == "component" {
			clone.component = a.Value.String()
			continue
		}
		clone.preAttrs = append(clone.preAttrs, wrapGroups(h.groups, a))
	}
	return &clone
}

func (h *ConsoleHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	clone := *h
	clone.groups = make([]string, len(h.groups)+1)
	copy(clone.groups, h.groups)
	clone.groups[len(h.groups)] = name
	return &clone
}

func wrapGroups(groups []string, a slog.Attr) slog.Attr {
	for i := len(groups) - 1; i >= 0; i-- {
		a = slog.Group(groups[i], a)
	}
	return a
}

const (
	ansiReset  = "\x1b[0m"
	ansiDim    = "\x1b[2m"
	ansiGray   = "\x1b[90m"
	ansiCyan   = "\x1b[36m"
	ansiYellow = "\x1b[33m"
	ansiRed    = "\x1b[31m"
)

func (h *ConsoleHandler) Handle(_ context.Context, r slog.Record) error {
	var buf bytes.Buffer

	ts := r.Time
	if ts.IsZero() {
		ts = time.Now()
	}
	if h.opts.Color {
		buf.WriteString(ansiDim)
		buf.WriteString(ts.Format("15:04:05.000"))
		buf.WriteString(ansiReset)
	} else {
		buf.WriteString(ts.Format("15:04:05.000"))
	}
	buf.WriteByte(' ')

	levelTag, levelColor := formatLevel(r.Level)
	if h.opts.Color && levelColor != "" {
		buf.WriteString(levelColor)
		buf.WriteString(levelTag)
		buf.WriteString(ansiReset)
	} else {
		buf.WriteString(levelTag)
	}

	comp := h.component
	var recordAttrs []slog.Attr
	r.Attrs(func(a slog.Attr) bool {
		if len(h.groups) == 0 && a.Key == "component" {
			comp = a.Value.String()
			return true
		}
		recordAttrs = append(recordAttrs, wrapGroups(h.groups, a))
		return true
	})

	if comp != "" {
		buf.WriteByte(' ')
		if h.opts.Color {
			buf.WriteString(ansiDim)
			buf.WriteByte('[')
			buf.WriteString(comp)
			buf.WriteByte(']')
			buf.WriteString(ansiReset)
		} else {
			buf.WriteByte('[')
			buf.WriteString(comp)
			buf.WriteByte(']')
		}
	}

	if r.Message != "" {
		buf.WriteByte(' ')
		buf.WriteString(r.Message)
	}

	for _, a := range h.preAttrs {
		h.appendAttr(&buf, nil, a)
	}
	for _, a := range recordAttrs {
		h.appendAttr(&buf, nil, a)
	}

	buf.WriteByte('\n')

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.w.Write(buf.Bytes())
	return err
}

func formatLevel(l slog.Level) (string, string) {
	switch {
	case l < slog.LevelInfo:
		return "DBG", ansiGray
	case l < slog.LevelWarn:
		return "INF", ansiCyan
	case l < slog.LevelError:
		return "WRN", ansiYellow
	default:
		return "ERR", ansiRed
	}
}

func (h *ConsoleHandler) appendAttr(buf *bytes.Buffer, groups []string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}
	if a.Value.Kind() == slog.KindGroup {
		attrs := a.Value.Group()
		if len(attrs) == 0 {
			return
		}
		nextGroups := groups
		if a.Key != "" {
			nextGroups = append(append([]string(nil), groups...), a.Key)
		}
		for _, child := range attrs {
			h.appendAttr(buf, nextGroups, child)
		}
		return
	}

	if h.opts.ReplaceAttr != nil {
		a = h.opts.ReplaceAttr(groups, a)
		a.Value = a.Value.Resolve()
		if a.Equal(slog.Attr{}) {
			return
		}
	}

	buf.WriteByte(' ')
	key := a.Key
	if len(groups) > 0 {
		key = strings.Join(groups, ".") + "." + key
	}
	if h.opts.Color {
		buf.WriteString(ansiDim)
		buf.WriteString(key)
		buf.WriteByte('=')
		buf.WriteString(ansiReset)
	} else {
		buf.WriteString(key)
		buf.WriteByte('=')
	}
	appendValue(buf, a.Value)
}

func appendValue(buf *bytes.Buffer, v slog.Value) {
	switch v.Kind() {
	case slog.KindString:
		s := v.String()
		if needsQuoting(s) {
			buf.WriteString(strconv.Quote(s))
		} else {
			buf.WriteString(s)
		}
	case slog.KindInt64:
		buf.WriteString(strconv.FormatInt(v.Int64(), 10))
	case slog.KindUint64:
		buf.WriteString(strconv.FormatUint(v.Uint64(), 10))
	case slog.KindFloat64:
		buf.WriteString(strconv.FormatFloat(v.Float64(), 'f', -1, 64))
	case slog.KindBool:
		buf.WriteString(strconv.FormatBool(v.Bool()))
	case slog.KindDuration:
		buf.WriteString(v.Duration().String())
	case slog.KindTime:
		buf.WriteString(v.Time().Format(time.RFC3339))
	default:
		s := fmt.Sprint(v.Any())
		if needsQuoting(s) {
			buf.WriteString(strconv.Quote(s))
		} else {
			buf.WriteString(s)
		}
	}
}

func needsQuoting(s string) bool {
	if s == "" {
		return true
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= ' ' || c == '"' || c == '=' || c == '\\' || c >= 0x7f {
			return true
		}
	}
	return false
}

// PluginStderrWriter returns a line-buffering io.Writer that forwards plugin stderr lines
// to the [plugin] logger at WARN level.
func PluginStderrWriter(pluginID string) io.Writer {
	return &lineLogWriter{
		pluginID: pluginID,
	}
}

type lineLogWriter struct {
	mu       sync.Mutex
	pluginID string
	buf      bytes.Buffer
}

func (w *lineLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	n, _ := w.buf.Write(p)
	for {
		data := w.buf.Bytes()
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimSpace(string(data[:idx]))
		w.buf.Next(idx + 1)
		if line != "" {
			Component("plugin").Warn("plugin stderr", "plugin", w.pluginID, "line", line)
		}
	}
	return n, nil
}

// Flush emits any remaining partial line buffered in the writer.
func (w *lineLogWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	line := strings.TrimSpace(w.buf.String())
	w.buf.Reset()
	if line != "" {
		Component("plugin").Warn("plugin stderr", "plugin", w.pluginID, "line", line)
	}
}

// GormLogWriter implements gorm.io/gorm/logger.Writer by forwarding messages to the [db] logger.
type GormLogWriter struct{}

// GormWriter returns a GORM-compatible logger.Writer that routes messages through [db].
func GormWriter() GormLogWriter {
	return GormLogWriter{}
}

// Printf implements gorm.io/gorm/logger.Writer.
func (GormLogWriter) Printf(format string, args ...any) {
	msg := strings.TrimSpace(fmt.Sprintf(format, args...))
	if msg == "" {
		return
	}
	// Collapse multi-line GORM output into a single clean log line.
	msg = strings.Join(strings.Fields(msg), " ")
	Component("db").Error(msg)
}

// BannerInfo summarizes daemon runtime state for the startup banner.
type BannerInfo struct {
	Version            string
	Mode               string
	Dev                bool
	ListenURL          string
	BindAddr           string
	ConfigDir          string
	DatabasePath       string
	Plugins            []string
	SFTPStatus         string
	AutoStartedTunnels int
}

// StartupBanner logs a concise startup summary block in text mode, or a structured INFO record in json mode.
func StartupBanner(info BannerInfo) {
	configMu.RLock()
	format := currentFormat
	color := currentColor
	level := currentLevel
	out := currentOutput
	configMu.RUnlock()

	if level > slog.LevelInfo {
		return
	}

	if format == "json" {
		Component("daemon").Info("naviserver ready",
			"version", info.Version,
			"mode", info.Mode,
			"dev", info.Dev,
			"url", info.ListenURL,
			"bind", info.BindAddr,
			"config_dir", info.ConfigDir,
			"db", info.DatabasePath,
			"plugins", strings.Join(info.Plugins, ","),
			"sftp", info.SFTPStatus,
			"auto_tunnels", info.AutoStartedTunnels,
		)
		return
	}

	modeLabel := info.Mode
	if info.Dev {
		modeLabel += " (dev)"
	}
	pluginsLabel := "none"
	if len(info.Plugins) > 0 {
		pluginsLabel = strings.Join(info.Plugins, ", ")
	}
	sftpLabel := info.SFTPStatus
	if sftpLabel == "" {
		sftpLabel = "disabled"
	}

	var b strings.Builder
	title := fmt.Sprintf("NaviServer %s (%s)", info.Version, modeLabel)
	if color {
		b.WriteString("\n" + ansiCyan + title + ansiReset + "\n")
	} else {
		b.WriteString("\n" + title + "\n")
	}
	fmt.Fprintf(&b, "  URL:      %s (bind %s)\n", info.ListenURL, info.BindAddr)
	fmt.Fprintf(&b, "  Config:   %s\n", info.ConfigDir)
	fmt.Fprintf(&b, "  Database: %s\n", info.DatabasePath)
	fmt.Fprintf(&b, "  Plugins:  %s\n", pluginsLabel)
	fmt.Fprintf(&b, "  SFTP:     %s\n", sftpLabel)
	if info.AutoStartedTunnels > 0 {
		fmt.Fprintf(&b, "  Tunnels:  %d auto-started\n", info.AutoStartedTunnels)
	}
	b.WriteByte('\n')

	_, _ = io.WriteString(out, b.String())
}
