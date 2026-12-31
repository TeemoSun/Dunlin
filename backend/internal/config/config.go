// Package config loads Dunlin's runtime configuration from environment
// variables. Every knob is documented in backend/README.md; no configuration
// file is read.
package config

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/teemosun/dunlin/backend/internal/logging"
)

// EnvPrefix is prepended to every environment variable Dunlin reads.
const EnvPrefix = "DUNLIN_"

// Argon2Params are the Argon2id parameters used for password hashing.
type Argon2Params struct {
	// MemoryKiB is the memory cost in KiB (Argon2 "m").
	MemoryKiB uint32
	// Iterations is the time cost (Argon2 "t").
	Iterations uint32
	// Parallelism is the degree of parallelism (Argon2 "p").
	Parallelism uint8
	// SaltLength is the random salt length in bytes.
	SaltLength uint32
	// KeyLength is the derived key length in bytes.
	KeyLength uint32
}

// Config is the full runtime configuration. All fields are populated from
// environment variables by Load/LoadFrom; Default holds the defaults.
type Config struct {
	ListenAddr string
	DataDir    string
	DBPath     string
	LogLevel   slog.Level
	// LogFile is the optional JSON log file path. Empty (the default) keeps
	// logging on stdout.
	LogFile string
	// LogMaxSize is the rotation threshold for LogFile, in bytes.
	LogMaxSize int64
	// LogMaxBackups is how many rotated files to keep (0 keeps none).
	LogMaxBackups int
	// LogCompress gzips rotated backups.
	LogCompress bool

	// PublicURL is the canonical browser-facing origin (scheme://host[:port]),
	// without a trailing slash. Empty means "derive from the request".
	PublicURL string
	// TrustedProxies lists the reverse proxies whose X-Forwarded-For and
	// X-Forwarded-Proto headers are trusted. Empty disables proxy header use.
	TrustedProxies []netip.Prefix
	// CookieSecure is one of "auto", "true" or "false".
	CookieSecure string

	SessionTTL      time.Duration
	SetupToken      string
	EncryptionKey   []byte
	UnlockOnStart   bool
	ShutdownTimeout time.Duration

	LoginMaxAttempts     int
	LoginLockDuration    time.Duration
	LoginIPMaxFailures   int
	LoginIPWindow        time.Duration
	LoginIPBlockDuration time.Duration

	// SSHConnectTimeout bounds a whole SSH connection attempt, including
	// proxy setup and jump hosts.
	SSHConnectTimeout time.Duration
	// HostKeyPendingTTL is how long a pending-host-key confirmation token
	// (returned when a server's key has not been trusted yet) stays valid.
	HostKeyPendingTTL time.Duration

	// Monitoring settings.

	// MonitoringEnabled turns the background SSH collector on or off. The
	// read API keeps working when collection is disabled.
	MonitoringEnabled bool
	// MonitoringInterval is the nominal collection period per host.
	MonitoringInterval time.Duration
	// MonitoringRetention is how long base samples and Top-N process
	// snapshots are kept; both share the same period.
	MonitoringRetention time.Duration
	// MonitoringTopN is how many processes are stored per sample (0 stores
	// none).
	MonitoringTopN int
	// MonitoringConcurrency bounds simultaneous collections (and SSH
	// connections opened by the collector).
	MonitoringConcurrency int
	// MonitoringTimeout bounds one whole collection (dial + exec + parse).
	MonitoringTimeout time.Duration
	// MonitoringSampleWindow is the in-command sampling window (whole
	// seconds) for CPU, disk and network deltas.
	MonitoringSampleWindow time.Duration
	// MonitoringMaxBackoff caps the per-host exponential retry delay after
	// failed collections.
	MonitoringMaxBackoff time.Duration
	// MonitoringCleanupInterval is how often expired rows are pruned.
	MonitoringCleanupInterval time.Duration
	// MonitoringPruneBatch is how many expired samples are deleted per
	// transaction (and host) during retention cleanup.
	MonitoringPruneBatch int

	// Terminal session settings.

	// TerminalHeartbeatInterval is how often the WebSocket sends an
	// application-level ping frame to the browser.
	TerminalHeartbeatInterval time.Duration
	// TerminalHeartbeatTimeout is how long a WebSocket may stay silent (no
	// pong or any other client message) before it is treated as dead and the
	// session is suspended.
	TerminalHeartbeatTimeout time.Duration
	// TerminalSSHKeepaliveInterval is how often a keepalive request is sent
	// to the SSH server for every live session, attached or suspended.
	TerminalSSHKeepaliveInterval time.Duration
	// TerminalSSHKeepaliveTimeout is how long a keepalive request may go
	// unanswered before the SSH connection is considered lost.
	TerminalSSHKeepaliveTimeout time.Duration
	// TerminalReplayBytes bounds the raw output ring buffer replayed to a
	// reattaching browser (older output is dropped first).
	TerminalReplayBytes int
	// TerminalOutputBufferBytes bounds the per-attachment outbound queue.
	// When a browser stops reading, the SSH reader is throttled (backpressure)
	// and, if the queue stays full for too long, the attachment is dropped
	// and the session suspended.
	TerminalOutputBufferBytes int
	// TerminalScrollbackLines bounds the server-side VT scrollback buffer.
	// The default is deliberately modest: each cell costs ~112 B in the VT
	// emulator, so 5000 lines can add ~44 MiB per session (see bench/memprobe).
	TerminalScrollbackLines int
	// TerminalMaxSessions bounds the number of live (running + suspended)
	// terminal sessions. Ended sessions are records only and do not count.
	TerminalMaxSessions int

	// SFTP file-management settings.

	// SFTPMaxUploadBytes bounds one uploaded file (and one upload request).
	SFTPMaxUploadBytes int64
	// SFTPMaxDownloadBytes bounds one downloaded file, including previews.
	SFTPMaxDownloadBytes int64
	// SFTPZipMaxBytes bounds the total uncompressed size of a zip download.
	SFTPZipMaxBytes int64
	// SFTPZipMaxFiles bounds the number of entries in a zip download.
	SFTPZipMaxFiles int
	// SFTPListMaxEntries bounds how many directory entries one listing returns.
	SFTPListMaxEntries int
	// SFTPPreviewMaxBytes bounds the inline text read for a preview.
	SFTPPreviewMaxBytes int64
	// SFTPMaxConcurrent bounds simultaneous SFTP requests; excess requests get
	// a retryable 429 instead of queuing on the server.
	SFTPMaxConcurrent int
	// SFTPOpTimeout bounds non-transfer SFTP operations (list/stat/mkdir/...).
	SFTPOpTimeout time.Duration
	// SFTPTransferTimeout bounds one upload, download, zip or copy request.
	SFTPTransferTimeout time.Duration

	Argon2 Argon2Params
}

// Default returns the built-in defaults. EncryptionKey is nil here and must be
// supplied through DUNLIN_ENCRYPTION_KEY.
func Default() Config {
	return Config{
		ListenAddr:                   "127.0.0.1:8080",
		DataDir:                      "./data",
		DBPath:                       "",
		LogLevel:                     slog.LevelInfo,
		LogFile:                      "",
		LogMaxSize:                   logging.DefaultMaxSize,
		LogMaxBackups:                logging.DefaultMaxBackups,
		LogCompress:                  false,
		PublicURL:                    "",
		TrustedProxies:               nil,
		CookieSecure:                 "auto",
		SessionTTL:                   168 * time.Hour,
		SetupToken:                   "",
		EncryptionKey:                nil,
		UnlockOnStart:                false,
		ShutdownTimeout:              10 * time.Second,
		LoginMaxAttempts:             5,
		LoginLockDuration:            15 * time.Minute,
		LoginIPMaxFailures:           20,
		LoginIPWindow:                15 * time.Minute,
		LoginIPBlockDuration:         15 * time.Minute,
		SSHConnectTimeout:            10 * time.Second,
		HostKeyPendingTTL:            10 * time.Minute,
		TerminalHeartbeatInterval:    15 * time.Second,
		TerminalHeartbeatTimeout:     45 * time.Second,
		TerminalSSHKeepaliveInterval: 15 * time.Second,
		TerminalSSHKeepaliveTimeout:  45 * time.Second,
		TerminalReplayBytes:          2 << 20,
		TerminalOutputBufferBytes:    256 << 10,
		TerminalScrollbackLines:      1000,
		TerminalMaxSessions:          16,
		SFTPMaxUploadBytes:           1 << 30,
		SFTPMaxDownloadBytes:         1 << 30,
		SFTPZipMaxBytes:              1 << 30,
		SFTPZipMaxFiles:              2000,
		SFTPListMaxEntries:           5000,
		SFTPPreviewMaxBytes:          256 << 10,
		SFTPMaxConcurrent:            8,
		SFTPOpTimeout:                30 * time.Second,
		SFTPTransferTimeout:          30 * time.Minute,
		MonitoringEnabled:            true,
		MonitoringInterval:           60 * time.Second,
		MonitoringRetention:          8760 * time.Hour,
		MonitoringTopN:               5,
		MonitoringConcurrency:        4,
		MonitoringTimeout:            20 * time.Second,
		MonitoringSampleWindow:       time.Second,
		MonitoringMaxBackoff:         15 * time.Minute,
		MonitoringCleanupInterval:    30 * time.Minute,
		MonitoringPruneBatch:         500,
		Argon2: Argon2Params{
			MemoryKiB:   64 * 1024,
			Iterations:  3,
			Parallelism: 2,
			SaltLength:  16,
			KeyLength:   32,
		},
	}
}

// Load reads configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.LookupEnv)
}

// LoadFrom reads configuration using the provided lookup function. It is
// exported so tests can exercise the parser without touching the process
// environment.
func LoadFrom(lookup func(string) (string, bool)) (Config, error) {
	cfg := Default()

	get := func(name string) (string, bool) {
		v, ok := lookup(EnvPrefix + name)
		if !ok || v == "" {
			return "", false
		}
		return v, true
	}

	if v, ok := get("LISTEN_ADDR"); ok {
		cfg.ListenAddr = strings.TrimSpace(v)
		if cfg.ListenAddr == "" {
			return cfg, errors.New("DUNLIN_LISTEN_ADDR must not be blank")
		}
	}
	if v, ok := get("DATA_DIR"); ok {
		cfg.DataDir = strings.TrimSpace(v)
		if cfg.DataDir == "" {
			return cfg, errors.New("DUNLIN_DATA_DIR must not be blank")
		}
	}
	if v, ok := get("DB_PATH"); ok {
		cfg.DBPath = strings.TrimSpace(v)
		if cfg.DBPath == "" {
			return cfg, errors.New("DUNLIN_DB_PATH must not be blank")
		}
	}
	if cfg.DBPath == "" {
		cfg.DBPath = filepath.Join(cfg.DataDir, "dunlin.db")
	}

	if v, ok := get("LOG_LEVEL"); ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "debug":
			cfg.LogLevel = slog.LevelDebug
		case "info":
			cfg.LogLevel = slog.LevelInfo
		case "warn", "warning":
			cfg.LogLevel = slog.LevelWarn
		case "error":
			cfg.LogLevel = slog.LevelError
		default:
			return cfg, errors.New("DUNLIN_LOG_LEVEL must be one of debug, info, warn, error")
		}
	}

	if v, ok := get("LOG_FILE"); ok {
		cfg.LogFile = strings.TrimSpace(v)
		if cfg.LogFile == "" {
			return cfg, errors.New("DUNLIN_LOG_FILE must not be blank")
		}
	}

	if v, ok := get("LOG_MAX_SIZE"); ok {
		parsed, err := parseByteSize(v)
		if err != nil || parsed < 1024 || parsed > 1<<30 {
			return cfg, errors.New("DUNLIN_LOG_MAX_SIZE must be a byte size between 1024 and 1073741824, for example 50MB or 20MiB")
		}
		cfg.LogMaxSize = parsed
	}

	if v, ok := get("LOG_MAX_BACKUPS"); ok {
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || parsed < 0 || parsed > 1000 {
			return cfg, errors.New("DUNLIN_LOG_MAX_BACKUPS must be an integer between 0 and 1000")
		}
		cfg.LogMaxBackups = parsed
	}

	if v, ok := get("LOG_COMPRESS"); ok {
		parsed, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return cfg, errors.New("DUNLIN_LOG_COMPRESS must be true or false")
		}
		cfg.LogCompress = parsed
	}

	if v, ok := get("PUBLIC_URL"); ok {
		origin, err := parsePublicURL(v)
		if err != nil {
			return cfg, fmt.Errorf("DUNLIN_PUBLIC_URL: %w", err)
		}
		cfg.PublicURL = origin
	}

	if v, ok := get("TRUSTED_PROXIES"); ok {
		proxies, err := parseTrustedProxies(v)
		if err != nil {
			return cfg, fmt.Errorf("DUNLIN_TRUSTED_PROXIES: %w", err)
		}
		cfg.TrustedProxies = proxies
	}

	if v, ok := get("COOKIE_SECURE"); ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "auto":
			cfg.CookieSecure = "auto"
		case "true", "1", "yes":
			cfg.CookieSecure = "true"
		case "false", "0", "no":
			cfg.CookieSecure = "false"
		default:
			return cfg, errors.New("DUNLIN_COOKIE_SECURE must be one of auto, true, false")
		}
	}

	for _, d := range []struct {
		name string
		dst  *time.Duration
	}{
		{"SESSION_TTL", &cfg.SessionTTL},
		{"SHUTDOWN_TIMEOUT", &cfg.ShutdownTimeout},
		{"LOGIN_LOCK_DURATION", &cfg.LoginLockDuration},
		{"LOGIN_IP_WINDOW", &cfg.LoginIPWindow},
		{"LOGIN_IP_BLOCK_DURATION", &cfg.LoginIPBlockDuration},
		{"SSH_CONNECT_TIMEOUT", &cfg.SSHConnectTimeout},
		{"HOST_KEY_PENDING_TTL", &cfg.HostKeyPendingTTL},
		{"TERMINAL_HEARTBEAT_INTERVAL", &cfg.TerminalHeartbeatInterval},
		{"TERMINAL_HEARTBEAT_TIMEOUT", &cfg.TerminalHeartbeatTimeout},
		{"TERMINAL_SSH_KEEPALIVE_INTERVAL", &cfg.TerminalSSHKeepaliveInterval},
		{"TERMINAL_SSH_KEEPALIVE_TIMEOUT", &cfg.TerminalSSHKeepaliveTimeout},
		{"SFTP_OP_TIMEOUT", &cfg.SFTPOpTimeout},
		{"SFTP_TRANSFER_TIMEOUT", &cfg.SFTPTransferTimeout},
		{"MONITORING_INTERVAL", &cfg.MonitoringInterval},
		{"MONITORING_RETENTION", &cfg.MonitoringRetention},
		{"MONITORING_TIMEOUT", &cfg.MonitoringTimeout},
		{"MONITORING_SAMPLE_WINDOW", &cfg.MonitoringSampleWindow},
		{"MONITORING_MAX_BACKOFF", &cfg.MonitoringMaxBackoff},
		{"MONITORING_CLEANUP_INTERVAL", &cfg.MonitoringCleanupInterval},
	} {
		if v, ok := get(d.name); ok {
			parsed, err := time.ParseDuration(strings.TrimSpace(v))
			if err != nil {
				return cfg, fmt.Errorf("DUNLIN_%s must be a Go duration such as 15m or 168h", d.name)
			}
			if parsed <= 0 {
				return cfg, fmt.Errorf("DUNLIN_%s must be greater than zero", d.name)
			}
			if strings.HasPrefix(d.name, "SFTP_") && parsed > 24*time.Hour {
				return cfg, fmt.Errorf("DUNLIN_%s must be at most 24h", d.name)
			}
			*d.dst = parsed
		}
	}

	// Monitoring sanity bounds: the collector sleeps for the sample window in
	// every remote script, so the window must stay well below the interval,
	// and the retention period bounds what the database has to hold.
	if cfg.MonitoringInterval < time.Second || cfg.MonitoringInterval > 24*time.Hour {
		return cfg, errors.New("DUNLIN_MONITORING_INTERVAL must be a Go duration between 1s and 24h")
	}
	if cfg.MonitoringRetention < time.Hour || cfg.MonitoringRetention > 10*365*24*time.Hour {
		return cfg, errors.New("DUNLIN_MONITORING_RETENTION must be a Go duration between 1h and 87600h (10 years)")
	}
	if cfg.MonitoringTimeout < time.Second || cfg.MonitoringTimeout > 10*time.Minute {
		return cfg, errors.New("DUNLIN_MONITORING_TIMEOUT must be a Go duration between 1s and 10m")
	}
	if cfg.MonitoringSampleWindow < time.Second || cfg.MonitoringSampleWindow > time.Minute {
		return cfg, errors.New("DUNLIN_MONITORING_SAMPLE_WINDOW must be a whole-second Go duration between 1s and 1m")
	}
	if cfg.MonitoringSampleWindow > cfg.MonitoringInterval {
		return cfg, errors.New("DUNLIN_MONITORING_SAMPLE_WINDOW must not be greater than DUNLIN_MONITORING_INTERVAL")
	}
	if cfg.MonitoringSampleWindow%time.Second != 0 {
		return cfg, errors.New("DUNLIN_MONITORING_SAMPLE_WINDOW must be a whole number of seconds")
	}
	if cfg.MonitoringMaxBackoff < cfg.MonitoringInterval || cfg.MonitoringMaxBackoff > 24*time.Hour {
		return cfg, errors.New("DUNLIN_MONITORING_MAX_BACKOFF must be a Go duration between DUNLIN_MONITORING_INTERVAL and 24h")
	}
	if cfg.MonitoringCleanupInterval < time.Second || cfg.MonitoringCleanupInterval > 24*time.Hour {
		return cfg, errors.New("DUNLIN_MONITORING_CLEANUP_INTERVAL must be a Go duration between 1s and 24h")
	}

	if v, ok := get("SETUP_TOKEN"); ok {
		if len([]rune(v)) < 16 {
			return cfg, errors.New("DUNLIN_SETUP_TOKEN must be at least 16 characters when set")
		}
		cfg.SetupToken = v
	}

	if v, ok := get("ENCRYPTION_KEY"); ok {
		key, err := parseEncryptionKey(v)
		if err != nil {
			return cfg, fmt.Errorf("DUNLIN_ENCRYPTION_KEY: %w", err)
		}
		cfg.EncryptionKey = key
	}

	if v, ok := get("MONITORING_ENABLED"); ok {
		parsed, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return cfg, errors.New("DUNLIN_MONITORING_ENABLED must be true or false")
		}
		cfg.MonitoringEnabled = parsed
	}

	if v, ok := get("UNLOCK_ON_START"); ok {
		parsed, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return cfg, errors.New("DUNLIN_UNLOCK_ON_START must be true or false")
		}
		cfg.UnlockOnStart = parsed
	}

	for _, n := range []struct {
		name string
		dst  *int
		min  int
		max  int
	}{
		{"LOGIN_MAX_ATTEMPTS", &cfg.LoginMaxAttempts, 1, 1000},
		{"LOGIN_IP_MAX_FAILURES", &cfg.LoginIPMaxFailures, 1, 1000000},
		{"TERMINAL_REPLAY_BYTES", &cfg.TerminalReplayBytes, 1024, 64 << 20},
		{"TERMINAL_OUTPUT_BUFFER_BYTES", &cfg.TerminalOutputBufferBytes, 1024, 16 << 20},
		{"TERMINAL_SCROLLBACK_LINES", &cfg.TerminalScrollbackLines, 1, 100000},
		{"TERMINAL_MAX_SESSIONS", &cfg.TerminalMaxSessions, 1, 1000},
		{"SFTP_ZIP_MAX_FILES", &cfg.SFTPZipMaxFiles, 1, 100000},
		{"SFTP_LIST_MAX_ENTRIES", &cfg.SFTPListMaxEntries, 1, 100000},
		{"SFTP_MAX_CONCURRENT", &cfg.SFTPMaxConcurrent, 1, 64},
		{"MONITORING_TOP_N", &cfg.MonitoringTopN, 0, 100},
		{"MONITORING_CONCURRENCY", &cfg.MonitoringConcurrency, 1, 64},
		{"MONITORING_PRUNE_BATCH", &cfg.MonitoringPruneBatch, 1, 10000},
	} {
		if v, ok := get(n.name); ok {
			parsed, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || parsed < n.min || parsed > n.max {
				return cfg, fmt.Errorf("DUNLIN_%s must be an integer between %d and %d", n.name, n.min, n.max)
			}
			*n.dst = parsed
		}
	}

	for _, n := range []struct {
		name string
		dst  *int64
		min  int64
		max  int64
	}{
		{"SFTP_MAX_UPLOAD_BYTES", &cfg.SFTPMaxUploadBytes, 1024, 1 << 40},
		{"SFTP_MAX_DOWNLOAD_BYTES", &cfg.SFTPMaxDownloadBytes, 1024, 1 << 40},
		{"SFTP_ZIP_MAX_BYTES", &cfg.SFTPZipMaxBytes, 1024, 1 << 40},
		{"SFTP_PREVIEW_MAX_BYTES", &cfg.SFTPPreviewMaxBytes, 1024, 16 << 20},
	} {
		if v, ok := get(n.name); ok {
			parsed, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err != nil || parsed < n.min || parsed > n.max {
				return cfg, fmt.Errorf("DUNLIN_%s must be an integer between %d and %d", n.name, n.min, n.max)
			}
			*n.dst = parsed
		}
	}
	for _, n := range []struct {
		name string
		dst  *uint32
		min  uint32
		max  uint32
	}{
		{"ARGON2_MEMORY_KIB", &cfg.Argon2.MemoryKiB, 1024, 1024 * 1024},
		{"ARGON2_ITERATIONS", &cfg.Argon2.Iterations, 1, 100},
	} {
		if v, ok := get(n.name); ok {
			parsed, err := strconv.ParseUint(strings.TrimSpace(v), 10, 32)
			if err != nil || uint32(parsed) < n.min || uint32(parsed) > n.max {
				return cfg, fmt.Errorf("DUNLIN_%s must be an integer between %d and %d", n.name, n.min, n.max)
			}
			*n.dst = uint32(parsed)
		}
	}
	if v, ok := get("ARGON2_PARALLELISM"); ok {
		parsed, err := strconv.ParseUint(strings.TrimSpace(v), 10, 8)
		if err != nil || parsed < 1 || parsed > 64 {
			return cfg, errors.New("DUNLIN_ARGON2_PARALLELISM must be an integer between 1 and 64")
		}
		cfg.Argon2.Parallelism = uint8(parsed)
	}

	if cfg.EncryptionKey == nil {
		return cfg, errors.New("DUNLIN_ENCRYPTION_KEY is required: provide 32 random bytes encoded as base64 (for example: openssl rand -base64 32)")
	}
	return cfg, nil
}

// parsePublicURL validates and normalizes the browser-facing origin.
func parsePublicURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", errors.New("must be a valid URL such as https://dunlin.example.com")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("must use http or https")
	}
	if u.Host == "" {
		return "", errors.New("must include a host")
	}
	if u.User != nil {
		return "", errors.New("must not include user information")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("must not include a query string or fragment")
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("must not include a path; sub-path deployment is not supported")
	}
	return scheme + "://" + strings.ToLower(u.Host), nil
}

func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			p, err := netip.ParsePrefix(part)
			if err != nil {
				return nil, fmt.Errorf("invalid CIDR %q", part)
			}
			out = append(out, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("invalid IP address or CIDR %q", part)
		}
		addr = addr.Unmap().WithZone("")
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	if len(out) == 0 {
		return nil, errors.New("must list at least one IP address or CIDR")
	}
	return out, nil
}

// parseByteSize parses a log rotation size such as "50MB", "20MiB", "1GB" or
// a bare integer meaning MiB. Binary suffixes (KiB/MiB/GiB) use 1024 and
// decimal suffixes (KB/MB/GB) use 1000. A "B" suffix means bytes. Sizes are
// validated against a lower/upper bound by the caller.
func parseByteSize(raw string) (int64, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return 0, errors.New("empty size")
	}
	mult := int64(1 << 20) // Bare numbers are MiB.
	units := []struct {
		suffix string
		mult   int64
	}{
		{"KIB", 1 << 10},
		{"MIB", 1 << 20},
		{"GIB", 1 << 30},
		{"KB", 1000},
		{"MB", 1000 * 1000},
		{"GB", 1000 * 1000 * 1000},
		{"B", 1},
	}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			s = strings.TrimSpace(strings.TrimSuffix(s, u.suffix))
			mult = u.mult
			break
		}
	}
	value, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", raw)
	}
	if value < 0 || value > (1<<62)/mult {
		return 0, fmt.Errorf("size %q is out of range", raw)
	}
	return value * mult, nil
}

func parseEncryptionKey(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(s); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if len(s) == 64 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	return nil, errors.New("must be exactly 32 random bytes encoded as base64 (or 64 hex characters)")
}
