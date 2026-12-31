package hosts

import "time"

// Input is the full host configuration accepted by POST /hosts and
// PUT /hosts/{id}. Credentials and the proxy password are set separately via
// the write-only credential endpoints.
type Input struct {
	Name          string            `json:"name"`
	Address       string            `json:"address"`
	Port          int               `json:"port"`
	Username      string            `json:"username"`
	Term          string            `json:"term"`
	Env           map[string]string `json:"env"`
	GroupID       *int64            `json:"group_id"`
	SortOrder     int               `json:"sort_order"`
	Color         string            `json:"color"`
	Icon          string            `json:"icon"`
	Notes         string            `json:"notes"`
	AuthType      string            `json:"auth_type"`
	JumpHostID    *int64            `json:"jump_host_id"`
	ProxyType     string            `json:"proxy_type"`
	ProxyHost     string            `json:"proxy_host"`
	ProxyPort     int               `json:"proxy_port"`
	ProxyUsername string            `json:"proxy_username"`
}

// CredentialInput replaces a host's SSH credential. auth_type is optional; when
// empty the host's current auth_type is kept.
type CredentialInput struct {
	AuthType   string `json:"auth_type"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key"`
	Passphrase string `json:"passphrase"`
}

// ProxyCredentialInput sets the (write-only) proxy password.
type ProxyCredentialInput struct {
	Password string `json:"password"`
}

// QuickInput is an unsaved connection target for POST /ssh/test. Credentials
// are supplied in the request and never stored. A jump host must reference a
// saved host (jump_host_id).
type QuickInput struct {
	Address       string `json:"address"`
	Port          int    `json:"port"`
	Username      string `json:"username"`
	AuthType      string `json:"auth_type"`
	Password      string `json:"password"`
	PrivateKey    string `json:"private_key"`
	Passphrase    string `json:"passphrase"`
	JumpHostID    *int64 `json:"jump_host_id"`
	ProxyType     string `json:"proxy_type"`
	ProxyHost     string `json:"proxy_host"`
	ProxyPort     int    `json:"proxy_port"`
	ProxyUsername string `json:"proxy_username"`
	ProxyPassword string `json:"proxy_password"`
}

// GroupInput is the payload for creating or renaming/reordering a host group.
type GroupInput struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

// TrustInput carries a pending-host-key token.
type TrustInput struct {
	Token string `json:"token"`
}

// CredentialFlags reports which write-only credentials are stored for a host.
type CredentialFlags struct {
	Password   bool `json:"password"`
	PrivateKey bool `json:"private_key"`
	Passphrase bool `json:"passphrase"`
}

// ProxyView is the non-secret proxy configuration of a host.
type ProxyView struct {
	Type        string `json:"type"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	HasPassword bool   `json:"has_password"`
}

// LastProbeView is the stored result of the latest connection test.
type LastProbeView struct {
	OK        bool      `json:"ok"`
	LatencyMS *int64    `json:"latency_ms"`
	ErrorCode string    `json:"error_code,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
}

// KnownHostView is a pinned SSH host key.
type KnownHostView struct {
	ID                int64     `json:"id"`
	HostKey           string    `json:"host_key"`
	Algorithm         string    `json:"algorithm"`
	FingerprintSHA256 string    `json:"fingerprint_sha256"`
	PublicKey         string    `json:"public_key"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// HostView is the API representation of a host. It never contains secrets.
type HostView struct {
	ID         int64             `json:"id"`
	Name       string            `json:"name"`
	GroupID    *int64            `json:"group_id"`
	SortOrder  int               `json:"sort_order"`
	Color      string            `json:"color"`
	Icon       string            `json:"icon"`
	Notes      string            `json:"notes"`
	Address    string            `json:"address"`
	Port       int               `json:"port"`
	Username   string            `json:"username"`
	Term       string            `json:"term"`
	Env        map[string]string `json:"env"`
	AuthType   string            `json:"auth_type"`
	Credential CredentialFlags   `json:"credential"`
	JumpHostID *int64            `json:"jump_host_id"`
	Proxy      ProxyView         `json:"proxy"`
	LastProbe  *LastProbeView    `json:"last_probe"`
	HostKey    *KnownHostView    `json:"host_key"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

// HostList is the GET /hosts response.
type HostList struct {
	Hosts []HostView `json:"hosts"`
}

// GroupView is the API representation of a host group.
type GroupView struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	SortOrder int       `json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// GroupList is the GET /host-groups response.
type GroupList struct {
	Groups []GroupView `json:"groups"`
}

// KnownHostList is the GET /known-hosts response.
type KnownHostList struct {
	KnownHosts []KnownHostView `json:"known_hosts"`
}

// TrustResult is the POST /known-hosts/trust response.
type TrustResult struct {
	KnownHost KnownHostView `json:"known_host"`
}

// HostKeyView is the host key information included in connection test
// results. Trusted is false for the key a server presented when it is not
// pinned (or does not match the pinned key).
type HostKeyView struct {
	HostKey           string `json:"host_key"`
	Algorithm         string `json:"algorithm"`
	FingerprintSHA256 string `json:"fingerprint_sha256"`
	PublicKey         string `json:"public_key"`
	Trusted           bool   `json:"trusted"`
}

// TestResult is the outcome of POST /hosts/{id}/test and POST /ssh/test.
// Dial outcomes are reported with HTTP 200 and ok=false plus a result code.
type TestResult struct {
	OK            bool         `json:"ok"`
	Code          string       `json:"code,omitempty"`
	Message       string       `json:"message,omitempty"`
	LatencyMS     *int64       `json:"latency_ms,omitempty"`
	ServerVersion string       `json:"server_version,omitempty"`
	HostKey       *HostKeyView `json:"host_key,omitempty"`
	Expected      *HostKeyView `json:"expected,omitempty"`
	PendingToken  string       `json:"pending_token,omitempty"`
}
