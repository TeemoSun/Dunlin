package config

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func lookup(m map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := m[key]
		return v, ok
	}
}

func testKey() string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x5a}, 32))
}

func requireKeyEnv(extra map[string]string) map[string]string {
	env := map[string]string{"DUNLIN_ENCRYPTION_KEY": testKey()}
	for k, v := range extra {
		env[k] = v
	}
	return env
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookup(requireKeyEnv(nil)))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.ListenAddr != "127.0.0.1:8080" {
		t.Errorf("ListenAddr = %q", cfg.ListenAddr)
	}
	if cfg.DataDir != "./data" || cfg.DBPath != "data/dunlin.db" {
		t.Errorf("DataDir/DBPath = %q / %q", cfg.DataDir, cfg.DBPath)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v", cfg.LogLevel)
	}
	if cfg.PublicURL != "" || len(cfg.TrustedProxies) != 0 {
		t.Errorf("PublicURL/TrustedProxies = %q / %v", cfg.PublicURL, cfg.TrustedProxies)
	}
	if cfg.CookieSecure != "auto" {
		t.Errorf("CookieSecure = %q", cfg.CookieSecure)
	}
	if cfg.SessionTTL != 168*time.Hour {
		t.Errorf("SessionTTL = %v", cfg.SessionTTL)
	}
	if cfg.SessionTTL != time.Hour*24*7 {
		t.Errorf("SessionTTL = %v", cfg.SessionTTL)
	}
	if cfg.SetupToken != "" || cfg.UnlockOnStart {
		t.Errorf("SetupToken/UnlockOnStart = %q / %v", cfg.SetupToken, cfg.UnlockOnStart)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v", cfg.ShutdownTimeout)
	}
	if cfg.LoginMaxAttempts != 5 || cfg.LoginLockDuration != 15*time.Minute {
		t.Errorf("login lock defaults = %d / %v", cfg.LoginMaxAttempts, cfg.LoginLockDuration)
	}
	if cfg.LoginIPMaxFailures != 20 || cfg.LoginIPWindow != 15*time.Minute || cfg.LoginIPBlockDuration != 15*time.Minute {
		t.Errorf("login IP defaults = %d / %v / %v", cfg.LoginIPMaxFailures, cfg.LoginIPWindow, cfg.LoginIPBlockDuration)
	}
	if cfg.SSHConnectTimeout != 10*time.Second || cfg.HostKeyPendingTTL != 10*time.Minute {
		t.Errorf("SSH defaults = %v / %v", cfg.SSHConnectTimeout, cfg.HostKeyPendingTTL)
	}
	if cfg.TerminalHeartbeatInterval != 15*time.Second || cfg.TerminalHeartbeatTimeout != 45*time.Second ||
		cfg.TerminalSSHKeepaliveInterval != 15*time.Second || cfg.TerminalSSHKeepaliveTimeout != 45*time.Second {
		t.Errorf("terminal heartbeat defaults = %v / %v / %v / %v",
			cfg.TerminalHeartbeatInterval, cfg.TerminalHeartbeatTimeout,
			cfg.TerminalSSHKeepaliveInterval, cfg.TerminalSSHKeepaliveTimeout)
	}
	if cfg.TerminalReplayBytes != 2<<20 || cfg.TerminalOutputBufferBytes != 256<<10 ||
		cfg.TerminalScrollbackLines != 1000 || cfg.TerminalMaxSessions != 16 {
		t.Errorf("terminal buffer defaults = %d / %d / %d / %d",
			cfg.TerminalReplayBytes, cfg.TerminalOutputBufferBytes,
			cfg.TerminalScrollbackLines, cfg.TerminalMaxSessions)
	}
	if cfg.SFTPMaxUploadBytes != 1<<30 || cfg.SFTPMaxDownloadBytes != 1<<30 ||
		cfg.SFTPZipMaxBytes != 1<<30 || cfg.SFTPZipMaxFiles != 2000 ||
		cfg.SFTPListMaxEntries != 5000 || cfg.SFTPPreviewMaxBytes != 256<<10 ||
		cfg.SFTPMaxConcurrent != 8 || cfg.SFTPOpTimeout != 30*time.Second ||
		cfg.SFTPTransferTimeout != 30*time.Minute {
		t.Errorf("sftp defaults = %+v", cfg)
	}
	wantArgon := Argon2Params{MemoryKiB: 65536, Iterations: 3, Parallelism: 2, SaltLength: 16, KeyLength: 32}
	if cfg.Argon2 != wantArgon {
		t.Errorf("Argon2 = %+v, want %+v", cfg.Argon2, wantArgon)
	}
	if len(cfg.EncryptionKey) != 32 || cfg.EncryptionKey[0] != 0x5a {
		t.Errorf("EncryptionKey not decoded: %v", cfg.EncryptionKey)
	}
}

func TestLoadOverrides(t *testing.T) {
	rawKey := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x11}, 32))
	env := map[string]string{
		"DUNLIN_ENCRYPTION_KEY":                  rawKey,
		"DUNLIN_LISTEN_ADDR":                     "0.0.0.0:9000",
		"DUNLIN_DATA_DIR":                        "/var/lib/dunlin",
		"DUNLIN_DB_PATH":                         "/var/lib/dunlin/custom.db",
		"DUNLIN_LOG_LEVEL":                       "DEBUG",
		"DUNLIN_LOG_FILE":                        "/var/log/dunlin/dunlin.log",
		"DUNLIN_LOG_MAX_SIZE":                    "20MB",
		"DUNLIN_LOG_MAX_BACKUPS":                 "7",
		"DUNLIN_LOG_COMPRESS":                    "true",
		"DUNLIN_PUBLIC_URL":                      "https://Dunlin.Example.com/",
		"DUNLIN_TRUSTED_PROXIES":                 "127.0.0.1, 10.0.0.0/8,::1",
		"DUNLIN_COOKIE_SECURE":                   "true",
		"DUNLIN_SESSION_TTL":                     "24h",
		"DUNLIN_SETUP_TOKEN":                     "setup-token-1234567890",
		"DUNLIN_UNLOCK_ON_START":                 "true",
		"DUNLIN_SHUTDOWN_TIMEOUT":                "3s",
		"DUNLIN_LOGIN_MAX_ATTEMPTS":              "7",
		"DUNLIN_LOGIN_LOCK_DURATION":             "2m",
		"DUNLIN_LOGIN_IP_MAX_FAILURES":           "9",
		"DUNLIN_LOGIN_IP_WINDOW":                 "1m",
		"DUNLIN_LOGIN_IP_BLOCK_DURATION":         "4m",
		"DUNLIN_ARGON2_MEMORY_KIB":               "2048",
		"DUNLIN_ARGON2_ITERATIONS":               "2",
		"DUNLIN_ARGON2_PARALLELISM":              "1",
		"DUNLIN_SSH_CONNECT_TIMEOUT":             "4s",
		"DUNLIN_HOST_KEY_PENDING_TTL":            "3m",
		"DUNLIN_TERMINAL_HEARTBEAT_INTERVAL":     "5s",
		"DUNLIN_TERMINAL_HEARTBEAT_TIMEOUT":      "20s",
		"DUNLIN_TERMINAL_SSH_KEEPALIVE_INTERVAL": "6s",
		"DUNLIN_TERMINAL_SSH_KEEPALIVE_TIMEOUT":  "22s",
		"DUNLIN_TERMINAL_REPLAY_BYTES":           "4096",
		"DUNLIN_TERMINAL_OUTPUT_BUFFER_BYTES":    "8192",
		"DUNLIN_TERMINAL_SCROLLBACK_LINES":       "1234",
		"DUNLIN_TERMINAL_MAX_SESSIONS":           "7",
		"DUNLIN_SFTP_MAX_UPLOAD_BYTES":           "2048",
		"DUNLIN_SFTP_MAX_DOWNLOAD_BYTES":         "4096",
		"DUNLIN_SFTP_ZIP_MAX_BYTES":              "8192",
		"DUNLIN_SFTP_ZIP_MAX_FILES":              "12",
		"DUNLIN_SFTP_LIST_MAX_ENTRIES":           "34",
		"DUNLIN_SFTP_PREVIEW_MAX_BYTES":          "1024",
		"DUNLIN_SFTP_MAX_CONCURRENT":             "3",
		"DUNLIN_SFTP_OP_TIMEOUT":                 "7s",
		"DUNLIN_SFTP_TRANSFER_TIMEOUT":           "9m",
	}
	cfg, err := LoadFrom(lookup(env))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"ListenAddr", cfg.ListenAddr, "0.0.0.0:9000"},
		{"DataDir", cfg.DataDir, "/var/lib/dunlin"},
		{"DBPath", cfg.DBPath, "/var/lib/dunlin/custom.db"},
		{"LogLevel", cfg.LogLevel, slog.LevelDebug},
		{"LogFile", cfg.LogFile, "/var/log/dunlin/dunlin.log"},
		{"LogMaxSize", cfg.LogMaxSize, int64(20_000_000)},
		{"LogMaxBackups", cfg.LogMaxBackups, 7},
		{"LogCompress", cfg.LogCompress, true},
		{"PublicURL", cfg.PublicURL, "https://dunlin.example.com"},
		{"CookieSecure", cfg.CookieSecure, "true"},
		{"SessionTTL", cfg.SessionTTL, 24 * time.Hour},
		{"SetupToken", cfg.SetupToken, "setup-token-1234567890"},
		{"UnlockOnStart", cfg.UnlockOnStart, true},
		{"ShutdownTimeout", cfg.ShutdownTimeout, 3 * time.Second},
		{"LoginMaxAttempts", cfg.LoginMaxAttempts, 7},
		{"LoginLockDuration", cfg.LoginLockDuration, 2 * time.Minute},
		{"LoginIPMaxFailures", cfg.LoginIPMaxFailures, 9},
		{"LoginIPWindow", cfg.LoginIPWindow, time.Minute},
		{"LoginIPBlockDuration", cfg.LoginIPBlockDuration, 4 * time.Minute},
		{"Argon2.MemoryKiB", cfg.Argon2.MemoryKiB, uint32(2048)},
		{"Argon2.Iterations", cfg.Argon2.Iterations, uint32(2)},
		{"Argon2.Parallelism", cfg.Argon2.Parallelism, uint8(1)},
		{"SSHConnectTimeout", cfg.SSHConnectTimeout, 4 * time.Second},
		{"HostKeyPendingTTL", cfg.HostKeyPendingTTL, 3 * time.Minute},
		{"TerminalHeartbeatInterval", cfg.TerminalHeartbeatInterval, 5 * time.Second},
		{"TerminalHeartbeatTimeout", cfg.TerminalHeartbeatTimeout, 20 * time.Second},
		{"TerminalSSHKeepaliveInterval", cfg.TerminalSSHKeepaliveInterval, 6 * time.Second},
		{"TerminalSSHKeepaliveTimeout", cfg.TerminalSSHKeepaliveTimeout, 22 * time.Second},
		{"TerminalReplayBytes", cfg.TerminalReplayBytes, 4096},
		{"TerminalOutputBufferBytes", cfg.TerminalOutputBufferBytes, 8192},
		{"TerminalScrollbackLines", cfg.TerminalScrollbackLines, 1234},
		{"TerminalMaxSessions", cfg.TerminalMaxSessions, 7},
		{"SFTPMaxUploadBytes", cfg.SFTPMaxUploadBytes, int64(2048)},
		{"SFTPMaxDownloadBytes", cfg.SFTPMaxDownloadBytes, int64(4096)},
		{"SFTPZipMaxBytes", cfg.SFTPZipMaxBytes, int64(8192)},
		{"SFTPZipMaxFiles", cfg.SFTPZipMaxFiles, 12},
		{"SFTPListMaxEntries", cfg.SFTPListMaxEntries, 34},
		{"SFTPPreviewMaxBytes", cfg.SFTPPreviewMaxBytes, int64(1024)},
		{"SFTPMaxConcurrent", cfg.SFTPMaxConcurrent, 3},
		{"SFTPOpTimeout", cfg.SFTPOpTimeout, 7 * time.Second},
		{"SFTPTransferTimeout", cfg.SFTPTransferTimeout, 9 * time.Minute},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if len(cfg.TrustedProxies) != 3 {
		t.Fatalf("TrustedProxies = %v", cfg.TrustedProxies)
	}
	if cfg.TrustedProxies[1].String() != "10.0.0.0/8" || cfg.TrustedProxies[2].String() != "::1/128" {
		t.Errorf("TrustedProxies = %v", cfg.TrustedProxies)
	}
}

func TestLoadDBPathDefaultsFromDataDir(t *testing.T) {
	cfg, err := LoadFrom(lookup(requireKeyEnv(map[string]string{"DUNLIN_DATA_DIR": "/srv/dunlin"})))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.DBPath != "/srv/dunlin/dunlin.db" {
		t.Errorf("DBPath = %q", cfg.DBPath)
	}
}

func TestLogDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookup(requireKeyEnv(nil)))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.LogFile != "" {
		t.Errorf("LogFile default = %q, want empty (stdout)", cfg.LogFile)
	}
	if cfg.LogMaxSize != 50<<20 {
		t.Errorf("LogMaxSize default = %d, want %d", cfg.LogMaxSize, 50<<20)
	}
	if cfg.LogMaxBackups != 5 {
		t.Errorf("LogMaxBackups default = %d, want 5", cfg.LogMaxBackups)
	}
	if cfg.LogCompress {
		t.Error("LogCompress default = true, want false")
	}
}

func TestLogFileValidation(t *testing.T) {
	// A file path alone is enough and uses the rotation defaults.
	cfg, err := LoadFrom(lookup(requireKeyEnv(map[string]string{
		"DUNLIN_LOG_FILE": "  /tmp/dunlin.log  ",
	})))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.LogFile != "/tmp/dunlin.log" {
		t.Errorf("LogFile = %q, want trimmed path", cfg.LogFile)
	}
	if cfg.LogMaxSize != 50<<20 || cfg.LogMaxBackups != 5 || cfg.LogCompress {
		t.Errorf("rotation defaults changed: %+v", cfg)
	}

	// Zero backups is allowed and means "do not keep old files".
	if _, err := LoadFrom(lookup(requireKeyEnv(map[string]string{
		"DUNLIN_LOG_FILE":        "/tmp/dunlin.log",
		"DUNLIN_LOG_MAX_BACKUPS": "0",
		"DUNLIN_LOG_MAX_SIZE":    "1MiB",
		"DUNLIN_LOG_COMPRESS":    "false",
	}))); err != nil {
		t.Errorf("valid log config rejected: %v", err)
	}

	bad := []struct{ key, value string }{
		{"DUNLIN_LOG_FILE", "   "},
		{"DUNLIN_LOG_MAX_SIZE", "0"},
		{"DUNLIN_LOG_MAX_SIZE", "-1MB"},
		{"DUNLIN_LOG_MAX_SIZE", "1KB"},
		{"DUNLIN_LOG_MAX_SIZE", "2GiB"},
		{"DUNLIN_LOG_MAX_SIZE", "lots"},
		{"DUNLIN_LOG_MAX_SIZE", "10XB"},
		{"DUNLIN_LOG_MAX_SIZE", "1.5MB"},
		{"DUNLIN_LOG_MAX_SIZE", "999999999999999999999999"},
		{"DUNLIN_LOG_MAX_BACKUPS", "-1"},
		{"DUNLIN_LOG_MAX_BACKUPS", "1001"},
		{"DUNLIN_LOG_MAX_BACKUPS", "five"},
		{"DUNLIN_LOG_COMPRESS", "sometimes"},
	}
	for _, c := range bad {
		t.Run(c.key+"="+c.value, func(t *testing.T) {
			env := requireKeyEnv(map[string]string{"DUNLIN_LOG_FILE": "/tmp/dunlin.log"})
			env[c.key] = c.value
			_, err := LoadFrom(lookup(env))
			if err == nil {
				t.Fatalf("%s=%q was accepted, want a validation error", c.key, c.value)
			}
			if !strings.Contains(err.Error(), c.key) {
				t.Errorf("error %q does not name %q", err, c.key)
			}
		})
	}
}

func TestParseByteSize(t *testing.T) {
	good := []struct {
		in   string
		want int64
	}{
		{"1024", 1024 << 20}, // bare number = MiB
		{"1", 1 << 20},
		{"50MB", 50_000_000},
		{"20MiB", 20 << 20},
		{"20mib", 20 << 20},
		{"2GB", 2_000_000_000},
		{"1GiB", 1 << 30},
		{"512KB", 512_000},
		{"64KiB", 64 << 10},
		{"2048B", 2048},
		{" 10 MB ", 10_000_000},
	}
	for _, c := range good {
		got, err := parseByteSize(c.in)
		if err != nil {
			t.Errorf("parseByteSize(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("parseByteSize(%q) = %d, want %d", c.in, got, c.want)
		}
	}
	for _, in := range []string{"", " ", "abc", "MB", "10XB", "1.5MB", "-5MB", "999999999999999999999999", "10 M B"} {
		if got, err := parseByteSize(in); err == nil {
			t.Errorf("parseByteSize(%q) = %d, want an error", in, got)
		}
	}
}

func TestLoadEncryptionKeyFormats(t *testing.T) {
	raw := bytes.Repeat([]byte{0xab}, 32)
	for name, value := range map[string]string{
		"std base64":     base64.StdEncoding.EncodeToString(raw),
		"raw std base64": base64.RawStdEncoding.EncodeToString(raw),
		"url base64":     base64.URLEncoding.EncodeToString(raw),
		"raw url base64": base64.RawURLEncoding.EncodeToString(raw),
		"hex":            hex.EncodeToString(raw),
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := LoadFrom(lookup(map[string]string{"DUNLIN_ENCRYPTION_KEY": value}))
			if err != nil {
				t.Fatalf("LoadFrom: %v", err)
			}
			if !bytes.Equal(cfg.EncryptionKey, raw) {
				t.Errorf("key mismatch")
			}
		})
	}
}

func TestLoadRequiresEncryptionKey(t *testing.T) {
	_, err := LoadFrom(lookup(map[string]string{}))
	if err == nil || !strings.Contains(err.Error(), "DUNLIN_ENCRYPTION_KEY") {
		t.Fatalf("err = %v, want DUNLIN_ENCRYPTION_KEY error", err)
	}
}

func TestEmptyValuesAreTreatedAsUnset(t *testing.T) {
	cfg, err := LoadFrom(lookup(map[string]string{
		"DUNLIN_ENCRYPTION_KEY": testKey(),
		"DUNLIN_LISTEN_ADDR":    "",
		"DUNLIN_SESSION_TTL":    "",
		"DUNLIN_SETUP_TOKEN":    "",
	}))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.ListenAddr != "127.0.0.1:8080" || cfg.SessionTTL != 168*time.Hour || cfg.SetupToken != "" {
		t.Errorf("empty env vars changed defaults: %+v", cfg)
	}
}

func TestLoadInvalidValues(t *testing.T) {
	cases := []struct {
		key   string
		value string
		want  string
	}{
		{"DUNLIN_LISTEN_ADDR", "   ", "DUNLIN_LISTEN_ADDR"},
		{"DUNLIN_LOG_LEVEL", "verbose", "DUNLIN_LOG_LEVEL"},
		{"DUNLIN_PUBLIC_URL", "ftp://example.com", "DUNLIN_PUBLIC_URL"},
		{"DUNLIN_PUBLIC_URL", "https://example.com/sub", "DUNLIN_PUBLIC_URL"},
		{"DUNLIN_PUBLIC_URL", "https://user:pass@example.com", "DUNLIN_PUBLIC_URL"},
		{"DUNLIN_TRUSTED_PROXIES", "not-an-ip", "DUNLIN_TRUSTED_PROXIES"},
		{"DUNLIN_TRUSTED_PROXIES", "10.0.0.0/33", "DUNLIN_TRUSTED_PROXIES"},
		{"DUNLIN_COOKIE_SECURE", "sometimes", "DUNLIN_COOKIE_SECURE"},
		{"DUNLIN_SESSION_TTL", "7d", "DUNLIN_SESSION_TTL"},
		{"DUNLIN_SESSION_TTL", "0s", "DUNLIN_SESSION_TTL"},
		{"DUNLIN_SHUTDOWN_TIMEOUT", "-1s", "DUNLIN_SHUTDOWN_TIMEOUT"},
		{"DUNLIN_LOGIN_LOCK_DURATION", "soon", "DUNLIN_LOGIN_LOCK_DURATION"},
		{"DUNLIN_LOGIN_IP_WINDOW", "0s", "DUNLIN_LOGIN_IP_WINDOW"},
		{"DUNLIN_LOGIN_IP_BLOCK_DURATION", "-5m", "DUNLIN_LOGIN_IP_BLOCK_DURATION"},
		{"DUNLIN_SETUP_TOKEN", "too-short", "DUNLIN_SETUP_TOKEN"},
		{"DUNLIN_ENCRYPTION_KEY", "not-a-key", "DUNLIN_ENCRYPTION_KEY"},
		{"DUNLIN_UNLOCK_ON_START", "maybe", "DUNLIN_UNLOCK_ON_START"},
		{"DUNLIN_LOGIN_MAX_ATTEMPTS", "0", "DUNLIN_LOGIN_MAX_ATTEMPTS"},
		{"DUNLIN_LOGIN_MAX_ATTEMPTS", "many", "DUNLIN_LOGIN_MAX_ATTEMPTS"},
		{"DUNLIN_LOGIN_IP_MAX_FAILURES", "0", "DUNLIN_LOGIN_IP_MAX_FAILURES"},
		{"DUNLIN_ARGON2_MEMORY_KIB", "512", "DUNLIN_ARGON2_MEMORY_KIB"},
		{"DUNLIN_ARGON2_MEMORY_KIB", "99999999", "DUNLIN_ARGON2_MEMORY_KIB"},
		{"DUNLIN_ARGON2_ITERATIONS", "0", "DUNLIN_ARGON2_ITERATIONS"},
		{"DUNLIN_ARGON2_PARALLELISM", "0", "DUNLIN_ARGON2_PARALLELISM"},
		{"DUNLIN_SSH_CONNECT_TIMEOUT", "0s", "DUNLIN_SSH_CONNECT_TIMEOUT"},
		{"DUNLIN_SSH_CONNECT_TIMEOUT", "soon", "DUNLIN_SSH_CONNECT_TIMEOUT"},
		{"DUNLIN_HOST_KEY_PENDING_TTL", "-1m", "DUNLIN_HOST_KEY_PENDING_TTL"},
		{"DUNLIN_TERMINAL_HEARTBEAT_INTERVAL", "0s", "DUNLIN_TERMINAL_HEARTBEAT_INTERVAL"},
		{"DUNLIN_TERMINAL_HEARTBEAT_TIMEOUT", "soon", "DUNLIN_TERMINAL_HEARTBEAT_TIMEOUT"},
		{"DUNLIN_TERMINAL_SSH_KEEPALIVE_INTERVAL", "0s", "DUNLIN_TERMINAL_SSH_KEEPALIVE_INTERVAL"},
		{"DUNLIN_TERMINAL_SSH_KEEPALIVE_TIMEOUT", "-1s", "DUNLIN_TERMINAL_SSH_KEEPALIVE_TIMEOUT"},
		{"DUNLIN_TERMINAL_REPLAY_BYTES", "100", "DUNLIN_TERMINAL_REPLAY_BYTES"},
		{"DUNLIN_TERMINAL_OUTPUT_BUFFER_BYTES", "0", "DUNLIN_TERMINAL_OUTPUT_BUFFER_BYTES"},
		{"DUNLIN_TERMINAL_SCROLLBACK_LINES", "0", "DUNLIN_TERMINAL_SCROLLBACK_LINES"},
		{"DUNLIN_TERMINAL_MAX_SESSIONS", "0", "DUNLIN_TERMINAL_MAX_SESSIONS"},
		{"DUNLIN_TERMINAL_MAX_SESSIONS", "1001", "DUNLIN_TERMINAL_MAX_SESSIONS"},
		{"DUNLIN_SFTP_MAX_UPLOAD_BYTES", "0", "DUNLIN_SFTP_MAX_UPLOAD_BYTES"},
		{"DUNLIN_SFTP_MAX_UPLOAD_BYTES", "abc", "DUNLIN_SFTP_MAX_UPLOAD_BYTES"},
		{"DUNLIN_SFTP_MAX_DOWNLOAD_BYTES", "100", "DUNLIN_SFTP_MAX_DOWNLOAD_BYTES"},
		{"DUNLIN_SFTP_ZIP_MAX_BYTES", "0", "DUNLIN_SFTP_ZIP_MAX_BYTES"},
		{"DUNLIN_SFTP_ZIP_MAX_FILES", "0", "DUNLIN_SFTP_ZIP_MAX_FILES"},
		{"DUNLIN_SFTP_LIST_MAX_ENTRIES", "0", "DUNLIN_SFTP_LIST_MAX_ENTRIES"},
		{"DUNLIN_SFTP_PREVIEW_MAX_BYTES", "9999999999", "DUNLIN_SFTP_PREVIEW_MAX_BYTES"},
		{"DUNLIN_SFTP_MAX_CONCURRENT", "0", "DUNLIN_SFTP_MAX_CONCURRENT"},
		{"DUNLIN_SFTP_MAX_CONCURRENT", "65", "DUNLIN_SFTP_MAX_CONCURRENT"},
		{"DUNLIN_SFTP_OP_TIMEOUT", "0s", "DUNLIN_SFTP_OP_TIMEOUT"},
		{"DUNLIN_SFTP_OP_TIMEOUT", "25h", "DUNLIN_SFTP_OP_TIMEOUT"},
		{"DUNLIN_SFTP_TRANSFER_TIMEOUT", "soon", "DUNLIN_SFTP_TRANSFER_TIMEOUT"},
	}
	for _, c := range cases {
		t.Run(c.key+"="+c.value, func(t *testing.T) {
			env := requireKeyEnv(nil)
			env[c.key] = c.value
			_, err := LoadFrom(lookup(env))
			if err == nil {
				t.Fatalf("expected error for %s=%q", c.key, c.value)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

func TestParseTrustedProxiesRejectsEmpty(t *testing.T) {
	if _, err := parseTrustedProxies(" , "); err == nil {
		t.Fatal("expected error for empty proxy list")
	}
}

func TestParseEncryptionKeyRejectsWrongLength(t *testing.T) {
	short := base64.StdEncoding.EncodeToString([]byte("too-short"))
	if _, err := parseEncryptionKey(short); err == nil {
		t.Fatal("expected error for a 9-byte key")
	}
}

func TestMonitoringDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookup(requireKeyEnv(nil)))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !cfg.MonitoringEnabled {
		t.Error("MonitoringEnabled default = false, want true")
	}
	if cfg.MonitoringInterval != 60*time.Second {
		t.Errorf("MonitoringInterval = %v, want 60s", cfg.MonitoringInterval)
	}
	if cfg.MonitoringRetention != 8760*time.Hour {
		t.Errorf("MonitoringRetention = %v, want 8760h", cfg.MonitoringRetention)
	}
	if cfg.MonitoringTopN != 5 || cfg.MonitoringConcurrency != 4 {
		t.Errorf("MonitoringTopN/Concurrency = %d/%d, want 5/4", cfg.MonitoringTopN, cfg.MonitoringConcurrency)
	}
	if cfg.MonitoringTimeout != 20*time.Second || cfg.MonitoringSampleWindow != time.Second {
		t.Errorf("MonitoringTimeout/SampleWindow = %v/%v, want 20s/1s", cfg.MonitoringTimeout, cfg.MonitoringSampleWindow)
	}
	if cfg.MonitoringMaxBackoff != 15*time.Minute || cfg.MonitoringCleanupInterval != 30*time.Minute {
		t.Errorf("MonitoringMaxBackoff/CleanupInterval = %v/%v, want 15m/30m", cfg.MonitoringMaxBackoff, cfg.MonitoringCleanupInterval)
	}
	if cfg.MonitoringPruneBatch != 500 {
		t.Errorf("MonitoringPruneBatch = %d, want 500", cfg.MonitoringPruneBatch)
	}
}

func TestMonitoringOverrides(t *testing.T) {
	cfg, err := LoadFrom(lookup(requireKeyEnv(map[string]string{
		"DUNLIN_MONITORING_ENABLED":          "false",
		"DUNLIN_MONITORING_INTERVAL":         "30s",
		"DUNLIN_MONITORING_RETENTION":        "720h",
		"DUNLIN_MONITORING_TOP_N":            "10",
		"DUNLIN_MONITORING_CONCURRENCY":      "2",
		"DUNLIN_MONITORING_TIMEOUT":          "45s",
		"DUNLIN_MONITORING_SAMPLE_WINDOW":    "2s",
		"DUNLIN_MONITORING_MAX_BACKOFF":      "1h",
		"DUNLIN_MONITORING_CLEANUP_INTERVAL": "10m",
		"DUNLIN_MONITORING_PRUNE_BATCH":      "200",
	})))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.MonitoringEnabled {
		t.Error("MonitoringEnabled = true, want false")
	}
	if cfg.MonitoringInterval != 30*time.Second || cfg.MonitoringRetention != 720*time.Hour {
		t.Errorf("interval/retention = %v/%v", cfg.MonitoringInterval, cfg.MonitoringRetention)
	}
	if cfg.MonitoringTopN != 10 || cfg.MonitoringConcurrency != 2 {
		t.Errorf("topN/concurrency = %d/%d", cfg.MonitoringTopN, cfg.MonitoringConcurrency)
	}
	if cfg.MonitoringPruneBatch != 200 {
		t.Errorf("MonitoringPruneBatch = %d, want 200", cfg.MonitoringPruneBatch)
	}
	if cfg.MonitoringTimeout != 45*time.Second || cfg.MonitoringSampleWindow != 2*time.Second ||
		cfg.MonitoringMaxBackoff != time.Hour || cfg.MonitoringCleanupInterval != 10*time.Minute {
		t.Errorf("monitoring durations = %v/%v/%v/%v",
			cfg.MonitoringTimeout, cfg.MonitoringSampleWindow, cfg.MonitoringMaxBackoff, cfg.MonitoringCleanupInterval)
	}
}

func TestMonitoringValidation(t *testing.T) {
	bad := []struct{ env, val string }{
		{"DUNLIN_MONITORING_ENABLED", "sometimes"},
		{"DUNLIN_MONITORING_INTERVAL", "0s"},
		{"DUNLIN_MONITORING_INTERVAL", "-1m"},
		{"DUNLIN_MONITORING_INTERVAL", "25h"},
		{"DUNLIN_MONITORING_INTERVAL", "7d"},
		{"DUNLIN_MONITORING_RETENTION", "30m"},
		{"DUNLIN_MONITORING_RETENTION", "not-a-duration"},
		{"DUNLIN_MONITORING_RETENTION", "100000h"},
		{"DUNLIN_MONITORING_TOP_N", "-1"},
		{"DUNLIN_MONITORING_TOP_N", "101"},
		{"DUNLIN_MONITORING_TOP_N", "five"},
		{"DUNLIN_MONITORING_CONCURRENCY", "0"},
		{"DUNLIN_MONITORING_CONCURRENCY", "65"},
		{"DUNLIN_MONITORING_TIMEOUT", "500ms"},
		{"DUNLIN_MONITORING_TIMEOUT", "11m"},
		{"DUNLIN_MONITORING_SAMPLE_WINDOW", "1500ms"},
		{"DUNLIN_MONITORING_SAMPLE_WINDOW", "2m"},
		{"DUNLIN_MONITORING_MAX_BACKOFF", "30s"}, // less than the default 60s interval
		{"DUNLIN_MONITORING_MAX_BACKOFF", "25h"},
		{"DUNLIN_MONITORING_CLEANUP_INTERVAL", "0s"},
		{"DUNLIN_MONITORING_CLEANUP_INTERVAL", "30h"},
		{"DUNLIN_MONITORING_PRUNE_BATCH", "0"},
		{"DUNLIN_MONITORING_PRUNE_BATCH", "10001"},
		{"DUNLIN_MONITORING_PRUNE_BATCH", "lots"},
	}
	for _, c := range bad {
		if _, err := LoadFrom(lookup(requireKeyEnv(map[string]string{c.env: c.val}))); err == nil {
			t.Errorf("%s=%q was accepted, want a validation error", c.env, c.val)
		} else if !strings.Contains(err.Error(), c.env) {
			t.Errorf("%s=%q error %q does not name the variable", c.env, c.val, err)
		}
	}

	// The sample window may equal but not exceed the interval, and the max
	// backoff must be at least the interval.
	if _, err := LoadFrom(lookup(requireKeyEnv(map[string]string{
		"DUNLIN_MONITORING_INTERVAL":      "30s",
		"DUNLIN_MONITORING_SAMPLE_WINDOW": "30s",
		"DUNLIN_MONITORING_MAX_BACKOFF":   "30s",
	}))); err != nil {
		t.Errorf("sample window equal to the interval should be accepted: %v", err)
	}
	if _, err := LoadFrom(lookup(requireKeyEnv(map[string]string{
		"DUNLIN_MONITORING_INTERVAL":      "30s",
		"DUNLIN_MONITORING_SAMPLE_WINDOW": "31s",
		"DUNLIN_MONITORING_MAX_BACKOFF":   "30s",
	}))); err == nil {
		t.Error("sample window greater than the interval was accepted, want an error")
	}
	if _, err := LoadFrom(lookup(requireKeyEnv(map[string]string{
		"DUNLIN_MONITORING_INTERVAL":      "30s",
		"DUNLIN_MONITORING_SAMPLE_WINDOW": "2s",
		"DUNLIN_MONITORING_MAX_BACKOFF":   "20s",
	}))); err == nil {
		v := "DUNLIN_MONITORING_MAX_BACKOFF"
		t.Errorf("%s below the interval was accepted, want an error", v)
	}
	// Valid edge values.
	if _, err := LoadFrom(lookup(requireKeyEnv(map[string]string{
		"DUNLIN_MONITORING_ENABLED":          "true",
		"DUNLIN_MONITORING_TOP_N":            "0",
		"DUNLIN_MONITORING_INTERVAL":         "1s",
		"DUNLIN_MONITORING_SAMPLE_WINDOW":    "1s",
		"DUNLIN_MONITORING_MAX_BACKOFF":      "1s",
		"DUNLIN_MONITORING_RETENTION":        "1h",
		"DUNLIN_MONITORING_TIMEOUT":          "1s",
		"DUNLIN_MONITORING_CONCURRENCY":      "1",
		"DUNLIN_MONITORING_CLEANUP_INTERVAL": "1s",
	}))); err != nil {
		t.Errorf("valid edge values rejected: %v", err)
	}
}
