package hosts

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
)

const (
	defaultPort           = 22
	defaultTerm           = "xterm-256color"
	maxNameRunes          = 100
	maxNotesRunes         = 4096
	maxColorRunes         = 32
	maxIconRunes          = 64
	maxUsernameRunes      = 64
	maxTermRunes          = 64
	maxGroupNameRunes     = 64
	maxEnvEntries         = 64
	maxEnvValueRunes      = 1024
	maxEnvJSONBytes       = 16 * 1024
	maxSecretBytes        = 1024
	maxPrivateKeyBytes    = 32 * 1024
	maxProxyUsernameByte  = 255
	maxResultMessageRunes = 500
	maxJumpHops           = 5
)

var envKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

func normalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > maxNameRunes {
		return "", fmt.Errorf("name must be 1 to %d characters long", maxNameRunes)
	}
	if hasControl(name) {
		return "", errors.New("name must not contain control characters")
	}
	return name, nil
}

func normalizeGroupName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > maxGroupNameRunes {
		return "", fmt.Errorf("group name must be 1 to %d characters long", maxGroupNameRunes)
	}
	if hasControl(name) {
		return "", errors.New("group name must not contain control characters")
	}
	return name, nil
}

// normalizeAddress accepts a hostname or an IPv4/IPv6 address (brackets around
// IPv6 are stripped). Hostnames are lower-cased and a trailing dot is removed;
// IP addresses are stored in canonical form.
func normalizeAddress(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("address is required")
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr.String(), nil
	}
	host := strings.ToLower(strings.TrimSuffix(s, "."))
	if host == "" || len(host) > 253 {
		return "", errors.New("address must be a hostname or an IP address")
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if label == "" || len(label) > 63 {
			return "", errors.New("address must be a valid hostname or IP address")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", errors.New("address must be a valid hostname or IP address")
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '-' && r != '_' {
				return "", errors.New("address must be a hostname or an IP address (without port, path or spaces)")
			}
		}
	}
	return host, nil
}

func normalizePort(port int) (int, error) {
	if port == 0 {
		return defaultPort, nil
	}
	if port < 1 || port > 65535 {
		return 0, errors.New("port must be between 1 and 65535")
	}
	return port, nil
}

func normalizeUsername(raw string) (string, error) {
	username := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(username)
	if n < 1 || n > maxUsernameRunes {
		return "", fmt.Errorf("username must be 1 to %d characters long", maxUsernameRunes)
	}
	for _, r := range username {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", errors.New("username must not contain whitespace or control characters")
		}
	}
	return username, nil
}

func normalizeTerm(raw string) (string, error) {
	term := strings.TrimSpace(raw)
	if term == "" {
		return defaultTerm, nil
	}
	if utf8.RuneCountInString(term) > maxTermRunes {
		return "", fmt.Errorf("term must be at most %d characters long", maxTermRunes)
	}
	for _, r := range term {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", errors.New("term must not contain whitespace or control characters")
		}
	}
	return term, nil
}

// NormalizeTerm validates and normalizes a TERM value with the same rules as
// host input. Quick terminal sessions use it to accept an optional term while
// defaulting to xterm-256color.
func NormalizeTerm(raw string) (string, error) { return normalizeTerm(raw) }

func normalizeEnv(env map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(env))
	if len(env) > maxEnvEntries {
		return nil, fmt.Errorf("env must contain at most %d entries", maxEnvEntries)
	}
	for key, value := range env {
		if !envKeyPattern.MatchString(key) {
			return nil, fmt.Errorf("env key %q is invalid (use letters, digits and '_', not starting with a digit)", key)
		}
		if strings.ContainsRune(value, 0) {
			return nil, fmt.Errorf("env value for %q must not contain NUL", key)
		}
		if utf8.RuneCountInString(value) > maxEnvValueRunes {
			return nil, fmt.Errorf("env value for %q must be at most %d characters long", key, maxEnvValueRunes)
		}
		out[key] = value
	}
	if len(out) > 0 {
		encoded, err := json.Marshal(out)
		if err != nil {
			return nil, errors.New("env is not valid")
		}
		if len(encoded) > maxEnvJSONBytes {
			return nil, fmt.Errorf("env must be at most %d bytes when encoded", maxEnvJSONBytes)
		}
	}
	return out, nil
}

func normalizeColor(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if utf8.RuneCountInString(v) > maxColorRunes {
		return "", fmt.Errorf("color must be at most %d characters long", maxColorRunes)
	}
	if hasControl(v) {
		return "", errors.New("color must not contain control characters")
	}
	return v, nil
}

func normalizeIcon(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if utf8.RuneCountInString(v) > maxIconRunes {
		return "", fmt.Errorf("icon must be at most %d characters long", maxIconRunes)
	}
	if hasControl(v) {
		return "", errors.New("icon must not contain control characters")
	}
	return v, nil
}

func normalizeNotes(raw string) (string, error) {
	if utf8.RuneCountInString(raw) > maxNotesRunes {
		return "", fmt.Errorf("notes must be at most %d characters long", maxNotesRunes)
	}
	if strings.ContainsRune(raw, 0) {
		return "", errors.New("notes must not contain NUL")
	}
	return raw, nil
}

func normalizeAuthType(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "password", nil
	}
	switch v {
	case "password", "private_key":
		return v, nil
	default:
		return "", errors.New("auth_type must be password or private_key")
	}
}

func normalizeProxyType(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "none", nil
	}
	switch v {
	case "none", "socks5", "http":
		return v, nil
	default:
		return "", errors.New("proxy_type must be none, socks5 or http")
	}
}

func normalizeProxyUsername(raw string) (string, error) {
	if len(raw) > maxProxyUsernameByte {
		return "", fmt.Errorf("proxy_username must be at most %d bytes long", maxProxyUsernameByte)
	}
	for _, r := range raw {
		if unicode.IsControl(r) {
			return "", errors.New("proxy_username must not contain control characters")
		}
	}
	return raw, nil
}

// normalizeProxy validates and normalizes a proxy configuration. When the type
// is none, all proxy fields must be empty/zero.
func normalizeProxy(proxyType, proxyHost string, proxyPort int, proxyUsername string) (string, string, int, string, error) {
	pt, err := normalizeProxyType(proxyType)
	if err != nil {
		return "", "", 0, "", err
	}
	if pt == "none" {
		if strings.TrimSpace(proxyHost) != "" || proxyPort != 0 || proxyUsername != "" {
			return "", "", 0, "", errors.New("proxy_host, proxy_port and proxy_username must be empty when proxy_type is none")
		}
		return "none", "", 0, "", nil
	}
	host, err := normalizeAddress(proxyHost)
	if err != nil {
		return "", "", 0, "", errors.New("proxy_host must be a hostname or IP address")
	}
	if proxyPort < 1 || proxyPort > 65535 {
		return "", "", 0, "", errors.New("proxy_port must be between 1 and 65535 when a proxy is configured")
	}
	user, err := normalizeProxyUsername(proxyUsername)
	if err != nil {
		return "", "", 0, "", err
	}
	return pt, host, proxyPort, user, nil
}

// validateSecret validates a write-only secret value (SSH password, passphrase
// or proxy password).
func validateSecret(value, label string, required bool) error {
	if value == "" {
		if required {
			return fmt.Errorf("%s is required", label)
		}
		return nil
	}
	if len(value) > maxSecretBytes {
		return fmt.Errorf("%s must be at most %d bytes long", label, maxSecretBytes)
	}
	if strings.ContainsRune(value, 0) {
		return fmt.Errorf("%s must not contain NUL", label)
	}
	return nil
}

func normalizePrivateKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", errors.New("private_key is required")
	}
	if len(key) > maxPrivateKeyBytes {
		return "", fmt.Errorf("private_key must be at most %d bytes long", maxPrivateKeyBytes)
	}
	if strings.ContainsRune(key, 0) {
		return "", errors.New("private_key must not contain NUL")
	}
	return key, nil
}

// validatePrivateKey checks that key parses with the given passphrase, matching
// the logic used at connect time.
func validatePrivateKey(key, passphrase string) error {
	if passphrase != "" {
		if _, err := ssh.ParsePrivateKeyWithPassphrase([]byte(key), []byte(passphrase)); err != nil {
			if _, plainErr := ssh.ParsePrivateKey([]byte(key)); plainErr == nil {
				return errors.New("passphrase was provided but the private key is not encrypted")
			}
			return errors.New("private key is invalid or the passphrase is incorrect")
		}
		return nil
	}
	if _, err := ssh.ParsePrivateKey([]byte(key)); err != nil {
		var missing *ssh.PassphraseMissingError
		if errors.As(err, &missing) {
			return errors.New("private key is encrypted; provide its passphrase")
		}
		return errors.New("private key is not a supported private key")
	}
	return nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func sanitizeMessage(s string) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > maxResultMessageRunes {
		return string(runes[:maxResultMessageRunes]) + "…"
	}
	return s
}
