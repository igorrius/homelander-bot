package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ServiceAccount is an outside system (a meter, an inverter) with its own
// token and named permissions: the module webhooks it may call. Any admin
// creates one; the token is shown once and stored hashed.
type ServiceAccount struct {
	ID   int64
	Name string
	Note string
	// Scopes are what it may do: "hook:<module>.<webhook>".
	Scopes      []string
	TokenPrefix string
	TokenHash   string
	CreatedBy   *int64
	CreatedAt   time.Time
	ExpiresAt   *time.Time
	LastUsedAt  *time.Time
	RevokedAt   *time.Time
}

// Active reports whether the token still works at now.
func (a ServiceAccount) Active(now time.Time) bool {
	return a.RevokedAt == nil && (a.ExpiresAt == nil || now.Before(*a.ExpiresAt))
}

// ServiceAccountRepo stores service accounts; a revoked one is kept for the record.
type ServiceAccountRepo interface {
	Create(ctx context.Context, a *ServiceAccount) error
	Get(ctx context.Context, id int64) (ServiceAccount, error)
	GetByHash(ctx context.Context, hash string) (ServiceAccount, error)
	List(ctx context.Context) ([]ServiceAccount, error)
	// Update saves the name, note, scopes and expiry.
	Update(ctx context.Context, a ServiceAccount) error
	Revoke(ctx context.Context, id int64, at time.Time) error
	Touch(ctx context.Context, id int64, at time.Time) error
}

// Service account tokens and scopes.
const (
	ServiceTokenPrefix = "hl_svc_"
	ScopeHookPrefix    = "hook:"
	serviceNameMax     = 80
	serviceNoteMax     = 500
	serviceScopesMax   = 50
	serviceTouchEvery  = time.Minute
)

// Audit actions of service accounts; the target is "service:<id>".
const (
	ActServiceCreated = "service.created"
	ActServiceUpdated = "service.updated"
	ActServiceRevoked = "service.revoked"
)

// HookScope is the scope that lets a service account call a module's webhook.
func HookScope(module, hook string) string { return ScopeHookPrefix + module + "." + hook }

// ServiceTarget is the audit target of a service account.
func ServiceTarget(id int64) string { return "service:" + strconv.FormatInt(id, 10) }

// ServiceAccountInput is what an admin sets on a service account.
type ServiceAccountInput struct {
	Name      string
	Note      string
	Scopes    []string
	ExpiresAt *time.Time
}

// ServiceHook is a webhook of an installed module a service account may be
// allowed to call.
type ServiceHook struct {
	Module     string
	ModuleName map[string]string
	Hook       string
	Scope      string
	Schema     ModuleSchema
}

// ServiceAccountService manages service accounts and checks their tokens.
type ServiceAccountService struct {
	R   Repos
	Now func() time.Time
}

// Hooks lists the webhooks of the installed modules that listen to them.
func (s *ServiceAccountService) Hooks(ctx context.Context) ([]ServiceHook, error) {
	mods, err := s.R.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	out := []ServiceHook{}
	for _, m := range mods {
		for _, h := range m.Manifest.Webhooks {
			if m.Manifest.Listens(ModuleEventWebhook + h.Name) {
				out = append(out, ServiceHook{Module: m.Code, ModuleName: m.Manifest.Name, Hook: h.Name,
					Scope: HookScope(m.Code, h.Name), Schema: h.Schema})
			}
		}
	}
	return out, nil
}

// List returns every service account, revoked ones too.
func (s *ServiceAccountService) List(ctx context.Context) ([]ServiceAccount, error) {
	return s.R.ServiceAccounts.List(ctx)
}

func (s *ServiceAccountService) check(ctx context.Context, in *ServiceAccountInput, self int64) error {
	v := validation{}
	in.Name = strings.TrimSpace(in.Name)
	in.Note = strings.TrimSpace(in.Note)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > serviceNameMax {
		v.add("name", "invalid")
	}
	if utf8.RuneCountInString(in.Note) > serviceNoteMax {
		v.add("note", "too_long")
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(s.Now()) {
		v.add("expiresAt", "past")
	}
	hooks, err := s.Hooks(ctx)
	if err != nil {
		return err
	}
	scopes := []string{}
	for _, sc := range in.Scopes {
		if !slices.ContainsFunc(hooks, func(h ServiceHook) bool { return h.Scope == sc }) {
			v.add("scopes", "invalid")
			continue
		}
		if !slices.Contains(scopes, sc) {
			scopes = append(scopes, sc)
		}
	}
	slices.Sort(scopes)
	switch {
	case len(scopes) == 0:
		v.add("scopes", "required")
	case len(scopes) > serviceScopesMax:
		v.add("scopes", "too_many")
	}
	in.Scopes = scopes
	if in.Name != "" {
		all, err := s.R.ServiceAccounts.List(ctx)
		if err != nil {
			return err
		}
		for _, a := range all {
			if a.ID != self && a.RevokedAt == nil && strings.EqualFold(a.Name, in.Name) {
				v.add("name", "taken")
			}
		}
	}
	return v.err()
}

func (s *ServiceAccountService) audit(ctx context.Context, a Actor, action string, acc ServiceAccount, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	details["name"] = acc.Name
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: ServiceTarget(acc.ID), Details: details, IP: a.IP})
}

// Create makes a service account and returns it with its token, which is
// never shown again.
func (s *ServiceAccountService) Create(ctx context.Context, in ServiceAccountInput, a Actor) (ServiceAccount, string, error) {
	if err := s.check(ctx, &in, 0); err != nil {
		return ServiceAccount{}, "", err
	}
	token := ServiceTokenPrefix + randomToken()
	acc := ServiceAccount{Name: in.Name, Note: in.Note, Scopes: in.Scopes, TokenPrefix: token[:len(ServiceTokenPrefix)+5],
		TokenHash: hashToken(token), CreatedBy: a.UserID, CreatedAt: s.Now(), ExpiresAt: in.ExpiresAt}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.ServiceAccounts.Create(ctx, &acc); err != nil {
			return err
		}
		return s.audit(ctx, a, ActServiceCreated, acc, map[string]any{"scopes": ScopeString(acc.Scopes), "expiresAt": acc.ExpiresAt})
	})
	if err != nil {
		return ServiceAccount{}, "", err
	}
	return acc, token, nil
}

// Update changes a service account's name, note, scopes and expiry. A
// revoked one is ErrNotFound.
func (s *ServiceAccountService) Update(ctx context.Context, id int64, in ServiceAccountInput, a Actor) (ServiceAccount, error) {
	var acc ServiceAccount
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if acc, err = s.R.ServiceAccounts.Get(ctx, id); err != nil {
			return err
		}
		if acc.RevokedAt != nil {
			return ErrNotFound
		}
		if err := s.check(ctx, &in, id); err != nil {
			return err
		}
		from := ScopeString(acc.Scopes)
		acc.Name, acc.Note, acc.Scopes, acc.ExpiresAt = in.Name, in.Note, in.Scopes, in.ExpiresAt
		if err := s.R.ServiceAccounts.Update(ctx, acc); err != nil {
			return err
		}
		return s.audit(ctx, a, ActServiceUpdated, acc, map[string]any{"from": from, "to": ScopeString(acc.Scopes),
			"expiresAt": acc.ExpiresAt})
	})
	return acc, err
}

// Revoke stops a service account's token for good.
func (s *ServiceAccountService) Revoke(ctx context.Context, id int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		acc, err := s.R.ServiceAccounts.Get(ctx, id)
		if err != nil {
			return err
		}
		if acc.RevokedAt != nil {
			return nil
		}
		if err := s.R.ServiceAccounts.Revoke(ctx, id, s.Now()); err != nil {
			return err
		}
		return s.audit(ctx, a, ActServiceRevoked, acc, nil)
	})
}

// Authenticate returns the active service account of a token, or
// ErrUnauthorized, and notes when it was last used.
func (s *ServiceAccountService) Authenticate(ctx context.Context, token string) (ServiceAccount, error) {
	if !strings.HasPrefix(token, ServiceTokenPrefix) {
		return ServiceAccount{}, ErrUnauthorized
	}
	acc, err := s.R.ServiceAccounts.GetByHash(ctx, hashToken(token))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ServiceAccount{}, ErrUnauthorized
		}
		return ServiceAccount{}, err
	}
	now := s.Now()
	if !acc.Active(now) {
		return ServiceAccount{}, ErrUnauthorized
	}
	if acc.LastUsedAt == nil || now.Sub(*acc.LastUsedAt) >= serviceTouchEvery {
		if err := s.R.ServiceAccounts.Touch(ctx, acc.ID, now); err != nil {
			return ServiceAccount{}, err
		}
		acc.LastUsedAt = &now
	}
	return acc, nil
}

// Webhook gives a module the body an outside system sent to one of its
// webhooks, as the event webhook:<hook>. The service account needs the
// hook's scope; the module must be running and listen to it; the body must
// match the webhook's schema.
func (r *ModuleRuntime) Webhook(ctx context.Context, acc ServiceAccount, code, hook string, body json.RawMessage) error {
	if !slices.Contains(acc.Scopes, HookScope(code, hook)) {
		return ErrForbidden
	}
	m, err := r.R.InstalledModules.Get(ctx, code)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(m.Manifest.Webhooks, func(h ModuleWebhook) bool { return h.Name == hook })
	if i < 0 || !m.Manifest.Listens(ModuleEventWebhook+hook) {
		return ErrNotFound
	}
	if !m.Running() {
		return ErrModuleOff
	}
	if msg := m.Manifest.Webhooks[i].Schema.CheckPayload(body); msg != "" {
		return &ValidationError{Fields: map[string]string{"body": "invalid"}, Details: map[string]string{"body": msg}}
	}
	return r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		return r.enqueue(ctx, code, ModuleEventWebhook+hook, map[string]any{"body": body,
			"service": map[string]any{"id": acc.ID, "name": acc.Name}}, 0)
	})
}
