package hosts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/hoststore"
	"github.com/teemosun/dunlin/backend/internal/secretbox"
	"github.com/teemosun/dunlin/backend/internal/sshconn"
)

// Options configures the host service.
type Options struct {
	Store  *hoststore.Store
	Audit  *audit.Service
	Box    *secretbox.Box
	Dialer *sshconn.Service
	Signer *hostkey.TokenSigner
	Logger *slog.Logger
	// Now is injectable for tests; time.Now when nil.
	Now func() time.Time
}

// Actor identifies the administrator performing an audited action.
type Actor struct {
	UserID    int64
	Username  string
	IP        string
	UserAgent string
	RequestID string
	// APIKeyID and APIKeyName identify an Agent API request. When APIKeyID is
	// non-zero the actor is an API key (not the administrator): the audit
	// actor_username becomes "api_key:<name>" and actor_user_id is null. The
	// plaintext key is never part of the actor.
	APIKeyID   int64
	APIKeyName string
}

// Service implements host configuration, credential storage, known-host trust
// and connection testing.
type Service struct {
	store  *hoststore.Store
	audit  *audit.Service
	box    *secretbox.Box
	dialer *sshconn.Service
	signer *hostkey.TokenSigner
	logger *slog.Logger
	now    func() time.Time
}

// New creates the host service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("hosts: store is required")
	}
	if opts.Audit == nil {
		return nil, errors.New("hosts: audit service is required")
	}
	if opts.Box == nil {
		return nil, errors.New("hosts: secret box is required")
	}
	if opts.Dialer == nil {
		return nil, errors.New("hosts: ssh dialer is required")
	}
	if opts.Signer == nil {
		return nil, errors.New("hosts: host key token signer is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		store:  opts.Store,
		audit:  opts.Audit,
		box:    opts.Box,
		dialer: opts.Dialer,
		signer: opts.Signer,
		logger: logger,
		now:    now,
	}, nil
}

func (s *Service) currentTime() time.Time {
	return s.now().UTC().Truncate(time.Second)
}

func (s *Service) recordAudit(
	ctx context.Context, actor Actor, action, targetType, targetID string, details map[string]any,
) {
	var actorIDPtr *int64
	if actor.APIKeyID == 0 {
		actorID := actor.UserID
		actorIDPtr = &actorID
	}
	actorUsername := actor.Username
	if actor.APIKeyID != 0 {
		actorUsername = "api_key:" + actor.APIKeyName
		if details == nil {
			details = map[string]any{}
		}
		details["api_key_id"] = actor.APIKeyID
	}
	ev := audit.Event{
		ActorUserID:   actorIDPtr,
		ActorUsername: actorUsername,
		Action:        action,
		Outcome:       audit.OutcomeSuccess,
		IP:            actor.IP,
		UserAgent:     actor.UserAgent,
		TargetType:    targetType,
		TargetID:      targetID,
		Details:       details,
		RequestID:     actor.RequestID,
	}
	if err := s.audit.Record(ctx, ev); err != nil {
		s.logger.Error("audit write failed", "error", err, "action", action)
	}
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }

func notFoundError(what string) *Error {
	return newError(CodeNotFound, fmt.Sprintf("The requested %s was not found.", what))
}

// validateHostInput validates a complete host configuration and returns a
// hoststore.Host populated with normalized configuration fields. selfID is 0
// for creates and the host id for updates (used for jump-cycle detection).
func (s *Service) validateHostInput(ctx context.Context, in Input, selfID int64) (*hoststore.Host, error) {
	name, err := normalizeName(in.Name)
	if err != nil {
		return nil, validationError(err.Error())
	}
	address, err := normalizeAddress(in.Address)
	if err != nil {
		return nil, validationError(err.Error())
	}
	port, err := normalizePort(in.Port)
	if err != nil {
		return nil, validationError(err.Error())
	}
	username, err := normalizeUsername(in.Username)
	if err != nil {
		return nil, validationError(err.Error())
	}
	term, err := normalizeTerm(in.Term)
	if err != nil {
		return nil, validationError(err.Error())
	}
	env, err := normalizeEnv(in.Env)
	if err != nil {
		return nil, validationError(err.Error())
	}
	color, err := normalizeColor(in.Color)
	if err != nil {
		return nil, validationError(err.Error())
	}
	icon, err := normalizeIcon(in.Icon)
	if err != nil {
		return nil, validationError(err.Error())
	}
	notes, err := normalizeNotes(in.Notes)
	if err != nil {
		return nil, validationError(err.Error())
	}
	authType, err := normalizeAuthType(in.AuthType)
	if err != nil {
		return nil, validationError(err.Error())
	}
	proxyType, proxyHost, proxyPort, proxyUsername, err := normalizeProxy(in.ProxyType, in.ProxyHost, in.ProxyPort, in.ProxyUsername)
	if err != nil {
		return nil, validationError(err.Error())
	}
	if in.JumpHostID != nil && proxyType != "none" {
		return nil, validationError("jump_host_id and an outbound proxy cannot both be configured on the same host")
	}
	if in.JumpHostID != nil {
		if *in.JumpHostID <= 0 {
			return nil, validationError("jump_host_id must be a positive host id or null")
		}
		if err := s.validateJumpChain(ctx, in.JumpHostID, selfID); err != nil {
			return nil, err
		}
	}
	if in.GroupID != nil {
		if *in.GroupID <= 0 {
			return nil, validationError("group_id must be a positive group id or null")
		}
		if _, err := s.store.GetGroup(ctx, *in.GroupID); err != nil {
			if errors.Is(err, hoststore.ErrNotFound) {
				return nil, validationError("group_id does not reference an existing group")
			}
			return nil, err
		}
	}
	return &hoststore.Host{
		Name:          name,
		GroupID:       in.GroupID,
		SortOrder:     in.SortOrder,
		Color:         color,
		Icon:          icon,
		Notes:         notes,
		Address:       address,
		Port:          port,
		Username:      username,
		Term:          term,
		Env:           env,
		AuthType:      authType,
		JumpHostID:    in.JumpHostID,
		ProxyType:     proxyType,
		ProxyHost:     proxyHost,
		ProxyPort:     proxyPort,
		ProxyUsername: proxyUsername,
	}, nil
}

// validateJumpChain walks the jump-host chain starting at jumpID and rejects
// cycles, missing hosts and chains longer than maxJumpHops. selfID is treated
// as already visited so a host cannot become its own ancestor.
func (s *Service) validateJumpChain(ctx context.Context, jumpID *int64, selfID int64) error {
	seen := make(map[int64]bool)
	if selfID != 0 {
		seen[selfID] = true
	}
	cur := jumpID
	hops := 0
	for cur != nil {
		if *cur <= 0 {
			return validationError("jump_host_id must be a positive host id or null")
		}
		if seen[*cur] {
			return validationError("jump host chain would contain a cycle")
		}
		seen[*cur] = true
		hops++
		if hops > maxJumpHops {
			return validationError(fmt.Sprintf("jump host chain is too deep (maximum %d hops)", maxJumpHops))
		}
		h, err := s.store.GetHost(ctx, *cur)
		if errors.Is(err, hoststore.ErrNotFound) {
			return &JumpHostMissing{Validation: validationError("jump host does not exist")}
		}
		if err != nil {
			return err
		}
		cur = h.JumpHostID
	}
	return nil
}

func buildHostView(h *hoststore.Host, kh *hoststore.KnownHost) HostView {
	env := make(map[string]string, len(h.Env))
	for k, v := range h.Env {
		env[k] = v
	}
	v := HostView{
		ID:        h.ID,
		Name:      h.Name,
		GroupID:   h.GroupID,
		SortOrder: h.SortOrder,
		Color:     h.Color,
		Icon:      h.Icon,
		Notes:     h.Notes,
		Address:   h.Address,
		Port:      h.Port,
		Username:  h.Username,
		Term:      h.Term,
		Env:       env,
		AuthType:  h.AuthType,
		Credential: CredentialFlags{
			Password:   h.PasswordEnc != "",
			PrivateKey: h.PrivateKeyEnc != "",
			Passphrase: h.PassphraseEnc != "",
		},
		JumpHostID: h.JumpHostID,
		Proxy: ProxyView{
			Type:        h.ProxyType,
			Host:        h.ProxyHost,
			Port:        h.ProxyPort,
			Username:    h.ProxyUsername,
			HasPassword: h.ProxyPasswordEnc != "",
		},
		CreatedAt: h.CreatedAt,
		UpdatedAt: h.UpdatedAt,
	}
	if h.LastProbeAt != nil {
		lp := &LastProbeView{
			LatencyMS: h.LastProbeLatencyMS,
			ErrorCode: h.LastProbeError,
			CheckedAt: *h.LastProbeAt,
		}
		if h.LastProbeOK != nil {
			lp.OK = *h.LastProbeOK
		}
		v.LastProbe = lp
	}
	if kh != nil {
		view := knownHostView(kh)
		v.HostKey = &view
	}
	return v
}

func knownHostView(kh *hoststore.KnownHost) KnownHostView {
	return KnownHostView{
		ID:                kh.ID,
		HostKey:           kh.HostKey,
		Algorithm:         kh.Algorithm,
		FingerprintSHA256: kh.FingerprintSHA256,
		PublicKey:         kh.PublicKey,
		CreatedAt:         kh.CreatedAt,
		UpdatedAt:         kh.UpdatedAt,
	}
}

func (s *Service) viewForHost(ctx context.Context, h *hoststore.Host) (HostView, error) {
	var known *hoststore.KnownHost
	kh, err := s.store.GetKnownHostByHostKey(ctx, hostkey.HostKey(h.Address, h.Port))
	switch {
	case err == nil:
		known = kh
	case errors.Is(err, hoststore.ErrNotFound):
	default:
		return HostView{}, err
	}
	return buildHostView(h, known), nil
}

func (s *Service) getHost(ctx context.Context, id int64) (*hoststore.Host, error) {
	if id <= 0 {
		return nil, notFoundError("host")
	}
	h, err := s.store.GetHost(ctx, id)
	if errors.Is(err, hoststore.ErrNotFound) {
		return nil, notFoundError("host")
	}
	if err != nil {
		return nil, err
	}
	return h, nil
}

// ListHosts returns hosts ordered by sort_order then id, each with its pinned
// host key and last probe result.
func (s *Service) ListHosts(ctx context.Context) (HostList, error) {
	hosts, err := s.store.ListHosts(ctx)
	if err != nil {
		return HostList{}, err
	}
	knownHosts, err := s.store.ListKnownHosts(ctx)
	if err != nil {
		return HostList{}, err
	}
	byKey := make(map[string]*hoststore.KnownHost, len(knownHosts))
	for i := range knownHosts {
		byKey[knownHosts[i].HostKey] = &knownHosts[i]
	}
	views := make([]HostView, 0, len(hosts))
	for i := range hosts {
		views = append(views, buildHostView(&hosts[i], byKey[hostkey.HostKey(hosts[i].Address, hosts[i].Port)]))
	}
	return HostList{Hosts: views}, nil
}

// GetHost returns one host.
func (s *Service) GetHost(ctx context.Context, id int64) (HostView, error) {
	h, err := s.getHost(ctx, id)
	if err != nil {
		return HostView{}, err
	}
	return s.viewForHost(ctx, h)
}

// CreateHost creates a host. Credentials are not part of the payload and must
// be set separately.
func (s *Service) CreateHost(ctx context.Context, in Input, actor Actor) (HostView, error) {
	h, err := s.validateHostInput(ctx, in, 0)
	if err != nil {
		return HostView{}, err
	}
	now := s.currentTime()
	if err := s.store.CreateHost(ctx, h, now); err != nil {
		return HostView{}, err
	}
	s.recordAudit(ctx, actor, audit.ActionHostCreated, "host", idString(h.ID), map[string]any{"name": h.Name})
	return s.viewForHost(ctx, h)
}

// UpdateHost replaces a host's configuration. It resets the last probe result
// and clears the proxy password when the proxy is disabled. Stored SSH
// credentials are left untouched (use the credential endpoints to change them).
func (s *Service) UpdateHost(ctx context.Context, id int64, in Input, actor Actor) (HostView, error) {
	existing, err := s.getHost(ctx, id)
	if err != nil {
		return HostView{}, err
	}
	h, err := s.validateHostInput(ctx, in, id)
	if err != nil {
		return HostView{}, err
	}
	h.ID = id
	h.CreatedAt = existing.CreatedAt
	now := s.currentTime()
	if err := s.store.UpdateHost(ctx, h, now); err != nil {
		if errors.Is(err, hoststore.ErrNotFound) {
			return HostView{}, notFoundError("host")
		}
		return HostView{}, err
	}
	reloaded, err := s.getHost(ctx, id)
	if err != nil {
		return HostView{}, err
	}
	s.recordAudit(ctx, actor, audit.ActionHostUpdated, "host", idString(id), map[string]any{"name": reloaded.Name})
	return s.viewForHost(ctx, reloaded)
}

// DeleteHost deletes a host. Hosts referenced as a jump host by other hosts
// cannot be deleted (409 host_in_use).
func (s *Service) DeleteHost(ctx context.Context, id int64, actor Actor) error {
	h, err := s.getHost(ctx, id)
	if err != nil {
		return err
	}
	refs, err := s.store.HostsUsingJump(ctx, id)
	if err != nil {
		return err
	}
	if len(refs) > 0 {
		names := make([]string, 0, len(refs))
		for _, ref := range refs {
			names = append(names, fmt.Sprintf("%q", ref.Name))
		}
		return newError(CodeHostInUse, fmt.Sprintf("This host is used as a jump host by %s; remove those references before deleting it.", strings.Join(names, ", ")))
	}
	if err := s.store.DeleteHost(ctx, id); err != nil {
		if errors.Is(err, hoststore.ErrNotFound) {
			return notFoundError("host")
		}
		return err
	}
	s.recordAudit(ctx, actor, audit.ActionHostDeleted, "host", idString(id), map[string]any{"name": h.Name})
	return nil
}

// ListGroups returns host groups ordered by sort_order then id.
func (s *Service) ListGroups(ctx context.Context) (GroupList, error) {
	groups, err := s.store.ListGroups(ctx)
	if err != nil {
		return GroupList{}, err
	}
	views := make([]GroupView, 0, len(groups))
	for i := range groups {
		views = append(views, groupView(&groups[i]))
	}
	return GroupList{Groups: views}, nil
}

func groupView(g *hoststore.Group) GroupView {
	return GroupView{ID: g.ID, Name: g.Name, SortOrder: g.SortOrder, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt}
}

func normalizeGroupInput(in GroupInput) (string, error) {
	name, err := normalizeGroupName(in.Name)
	if err != nil {
		return "", validationError(err.Error())
	}
	return name, nil
}

// CreateGroup creates a host group. Duplicate names are rejected (409
// group_name_taken).
func (s *Service) CreateGroup(ctx context.Context, in GroupInput, actor Actor) (GroupView, error) {
	name, err := normalizeGroupInput(in)
	if err != nil {
		return GroupView{}, err
	}
	g, err := s.store.CreateGroup(ctx, name, in.SortOrder, s.currentTime())
	if errors.Is(err, hoststore.ErrConflict) {
		return GroupView{}, newError(CodeGroupNameTaken, "A group with that name already exists.")
	}
	if err != nil {
		return GroupView{}, err
	}
	s.recordAudit(ctx, actor, audit.ActionHostGroupCreated, "host_group", idString(g.ID), map[string]any{"name": g.Name})
	return groupView(g), nil
}

// UpdateGroup renames and/or reorders a host group.
func (s *Service) UpdateGroup(ctx context.Context, id int64, in GroupInput, actor Actor) (GroupView, error) {
	if id <= 0 {
		return GroupView{}, notFoundError("group")
	}
	name, err := normalizeGroupInput(in)
	if err != nil {
		return GroupView{}, err
	}
	g, err := s.store.UpdateGroup(ctx, id, name, in.SortOrder, s.currentTime())
	if errors.Is(err, hoststore.ErrNotFound) {
		return GroupView{}, notFoundError("group")
	}
	if errors.Is(err, hoststore.ErrConflict) {
		return GroupView{}, newError(CodeGroupNameTaken, "A group with that name already exists.")
	}
	if err != nil {
		return GroupView{}, err
	}
	s.recordAudit(ctx, actor, audit.ActionHostGroupUpdated, "host_group", idString(id), map[string]any{"name": g.Name})
	return groupView(g), nil
}

// DeleteGroup deletes a host group and ungroups its hosts.
func (s *Service) DeleteGroup(ctx context.Context, id int64, actor Actor) error {
	if id <= 0 {
		return notFoundError("group")
	}
	group, err := s.store.GetGroup(ctx, id)
	if errors.Is(err, hoststore.ErrNotFound) {
		return notFoundError("group")
	}
	if err != nil {
		return err
	}
	if err := s.store.DeleteGroup(ctx, id); err != nil {
		if errors.Is(err, hoststore.ErrNotFound) {
			return notFoundError("group")
		}
		return err
	}
	s.recordAudit(ctx, actor, audit.ActionHostGroupDeleted, "host_group", idString(id), map[string]any{"name": group.Name})
	return nil
}
