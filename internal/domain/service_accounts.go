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
	// UserID makes it a resident's personal token: it reads what the
	// resident sees and works while they may (CanReadResidents).
	UserID *int64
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
	// SetToken replaces the token of an account not revoked.
	SetToken(ctx context.Context, id int64, prefix, hash string) error
	Touch(ctx context.Context, id int64, at time.Time) error
}

// Service account tokens and scopes.
const (
	ServiceTokenPrefix  = "hl_svc_"
	PersonalTokenPrefix = "hl_usr_"
	ScopeHookPrefix     = "hook:"
	// ScopeReadPrefix lets a service account read one data item at /api/v1/ext/data.
	ScopeReadPrefix = "read:"
	// ScopeTopicPrefix lets a service account follow one residents topic at /api/v1/ext/events.
	ScopeTopicPrefix  = "topic:"
	personalMax       = 5
	serviceNameMax    = 80
	serviceNoteMax    = 500
	serviceScopesMax  = 50
	serviceTouchEvery = time.Minute
)

// Audit actions of service accounts; the target is "service:<id>".
const (
	ActServiceCreated = "service.created"
	ActServiceUpdated = "service.updated"
	ActServiceRevoked = "service.revoked"
	ActServiceRotated = "service.rotated"
	// A resident's personal token; the target is "user:<id>".
	ActUserTokenCreated = "user.token_created" //nolint:gosec // an audit action name, not a credential
	ActUserTokenRevoked = "user.token_revoked" //nolint:gosec // an audit action name, not a credential
)

// HookScope is the scope that lets a service account call a module's webhook.
func HookScope(module, hook string) string { return ScopeHookPrefix + module + "." + hook }

// ReadScope lets a service account read a data item.
func ReadScope(key string) string { return ScopeReadPrefix + key }

// TopicScope lets a service account follow a residents topic.
func TopicScope(topic string) string { return ScopeTopicPrefix + topic }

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
	// Description and Example come from the module's manifest.
	Description map[string]string
	Example     json.RawMessage
}

// ServiceAccountService manages service accounts and checks their tokens.
type ServiceAccountService struct {
	R   Repos
	Now func() time.Time
	// Data serves the external read API; nil serves none.
	Data *DataService
	// Alerts tells admins about new service accounts and tokens.
	Alerts *AccessAlerts
}

// ServiceKey is a data item a service account may be allowed to read.
type ServiceKey struct {
	Key        string
	Visibility Visibility
	Scope      string
}

// ServiceTopic is a residents topic of an installed module.
type ServiceTopic struct {
	Topic      string
	Module     string
	ModuleName map[string]string
	Scope      string
}

// ServiceOptions are the scopes an admin can give a service account.
type ServiceOptions struct {
	Hooks  []ServiceHook
	Keys   []ServiceKey
	Topics []ServiceTopic
}

// Topics lists the topics installed modules let residents follow.
func (s *ServiceAccountService) Topics(ctx context.Context) ([]ServiceTopic, error) {
	mods, err := s.R.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	out := []ServiceTopic{}
	for _, m := range mods {
		for _, t := range m.Manifest.Publishes {
			if t.Visibility == TopicResidents {
				out = append(out, ServiceTopic{Topic: t.Topic, Module: m.Code, ModuleName: m.Manifest.Name, Scope: TopicScope(t.Topic)})
			}
		}
	}
	return out, nil
}

// Options lists what can be granted: webhooks, data items and residents topics.
func (s *ServiceAccountService) Options(ctx context.Context) (ServiceOptions, error) {
	var o ServiceOptions
	var err error
	if o.Hooks, err = s.Hooks(ctx); err != nil {
		return o, err
	}
	if o.Topics, err = s.Topics(ctx); err != nil {
		return o, err
	}
	items, err := s.R.Data.List(ctx)
	if err != nil {
		return o, err
	}
	o.Keys = make([]ServiceKey, 0, len(items))
	for _, it := range items {
		o.Keys = append(o.Keys, ServiceKey{Key: it.Key, Visibility: it.Visibility, Scope: ReadScope(it.Key)})
	}
	return o, nil
}

func (o ServiceOptions) has(scope string) bool {
	return slices.ContainsFunc(o.Hooks, func(h ServiceHook) bool { return h.Scope == scope }) ||
		slices.ContainsFunc(o.Keys, func(k ServiceKey) bool { return k.Scope == scope }) ||
		slices.ContainsFunc(o.Topics, func(t ServiceTopic) bool { return t.Scope == scope })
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
					Scope: HookScope(m.Code, h.Name), Schema: h.Schema, Description: h.Description, Example: h.Example})
			}
		}
	}
	return out, nil
}

// HooksOf lists the webhooks the service account may call now: those of its
// hook scopes whose module is installed and listens to them.
func (s *ServiceAccountService) HooksOf(ctx context.Context, acc ServiceAccount) ([]ServiceHook, error) {
	all, err := s.Hooks(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(h ServiceHook) bool { return !slices.Contains(acc.Scopes, h.Scope) }), nil
}

// List returns every service account, revoked ones too; not residents' personal tokens.
func (s *ServiceAccountService) List(ctx context.Context) ([]ServiceAccount, error) {
	all, err := s.R.ServiceAccounts.List(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(a ServiceAccount) bool { return a.UserID != nil }), nil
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
	opts, err := s.Options(ctx)
	if err != nil {
		return err
	}
	scopes := []string{}
	for _, sc := range in.Scopes {
		if !opts.has(sc) {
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
		all, err := s.List(ctx)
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
		if err := s.audit(ctx, a, ActServiceCreated, acc, map[string]any{"scopes": ScopeString(acc.Scopes), "expiresAt": acc.ExpiresAt}); err != nil {
			return err
		}
		return s.Alerts.Tell(ctx, AlertServiceCreated, acc.Name, a)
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
		if acc.RevokedAt != nil || acc.UserID != nil {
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
		if acc.UserID != nil {
			return ErrNotFound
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

// Rotate gives a service account a new token, returned once; the old one
// stops working at once. Name, scopes and expiry stay. A revoked account is
// ErrNotFound.
func (s *ServiceAccountService) Rotate(ctx context.Context, id int64, a Actor) (ServiceAccount, string, error) {
	var acc ServiceAccount
	token := ServiceTokenPrefix + randomToken()
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if acc, err = s.R.ServiceAccounts.Get(ctx, id); err != nil {
			return err
		}
		if acc.RevokedAt != nil || acc.UserID != nil {
			return ErrNotFound
		}
		acc.TokenPrefix, acc.TokenHash = token[:len(ServiceTokenPrefix)+5], hashToken(token)
		if err := s.R.ServiceAccounts.SetToken(ctx, id, acc.TokenPrefix, acc.TokenHash); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActServiceRotated, acc, nil); err != nil {
			return err
		}
		return s.Alerts.Tell(ctx, AlertServiceToken, acc.Name, a)
	})
	if err != nil {
		return ServiceAccount{}, "", err
	}
	return acc, token, nil
}

// Authenticate returns the active service account of a token, or
// ErrUnauthorized, and notes when it was last used.
func (s *ServiceAccountService) Authenticate(ctx context.Context, token string) (ServiceAccount, error) {
	if !strings.HasPrefix(token, ServiceTokenPrefix) && !strings.HasPrefix(token, PersonalTokenPrefix) {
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
	if acc.UserID != nil {
		// A personal token works only while its resident may read residents data.
		u, err := s.R.Users.Get(ctx, *acc.UserID)
		if errors.Is(err, ErrNotFound) || (err == nil && !CanReadResidents(u)) {
			return ServiceAccount{}, ErrUnauthorized
		}
		if err != nil {
			return ServiceAccount{}, err
		}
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
