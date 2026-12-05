package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The external read API (#190): a resident's personal token or a service
// account reads data items at /api/v1/ext/data and follows module topics at
// /api/v1/ext/events. A personal token reads what its resident sees anyway
// (public and residents items, residents topics); a service account reads
// only the items and topics an admin gave it.

// PersonalTokens returns a resident's personal tokens, revoked ones too.
func (s *ServiceAccountService) PersonalTokens(ctx context.Context, userID int64) ([]ServiceAccount, error) {
	all, err := s.R.ServiceAccounts.List(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(a ServiceAccount) bool { return a.UserID == nil || *a.UserID != userID }), nil
}

// CreatePersonal makes a personal token for u, who must read residents data
// (ErrResidentsOnly otherwise); the token is returned this once.
func (s *ServiceAccountService) CreatePersonal(ctx context.Context, u User, name string, expires *time.Time, a Actor) (ServiceAccount, string, error) {
	if !CanReadResidents(u) {
		return ServiceAccount{}, "", ErrResidentsOnly
	}
	v := validation{}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > serviceNameMax {
		v.add("name", "invalid")
	}
	if expires != nil && !expires.After(s.Now()) {
		v.add("expiresAt", "past")
	}
	mine, err := s.PersonalTokens(ctx, u.ID)
	if err != nil {
		return ServiceAccount{}, "", err
	}
	active := 0
	for _, t := range mine {
		if t.Active(s.Now()) {
			active++
		}
	}
	if active >= personalMax {
		v.add("name", "too_many")
	}
	if err := v.err(); err != nil {
		return ServiceAccount{}, "", err
	}
	token := PersonalTokenPrefix + randomToken()
	uid := u.ID
	acc := ServiceAccount{Name: name, Scopes: []string{}, TokenPrefix: token[:len(PersonalTokenPrefix)+5], TokenHash: hashToken(token),
		CreatedBy: a.UserID, CreatedAt: s.Now(), ExpiresAt: expires, UserID: &uid}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.ServiceAccounts.Create(ctx, &acc); err != nil {
			return err
		}
		return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: ActUserTokenCreated, Target: UserTarget(u.ID),
			Details: map[string]any{"name": name, "token": acc.ID, "expiresAt": expires}, IP: a.IP})
	})
	if err != nil {
		return ServiceAccount{}, "", err
	}
	return acc, token, nil
}

// RevokePersonal stops one of the user's personal tokens.
func (s *ServiceAccountService) RevokePersonal(ctx context.Context, userID, id int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		acc, err := s.R.ServiceAccounts.Get(ctx, id)
		if err != nil {
			return err
		}
		if acc.UserID == nil || *acc.UserID != userID {
			return ErrNotFound
		}
		if acc.RevokedAt != nil {
			return nil
		}
		if err := s.R.ServiceAccounts.Revoke(ctx, id, s.Now()); err != nil {
			return err
		}
		return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: ActUserTokenRevoked, Target: UserTarget(userID),
			Details: map[string]any{"name": acc.Name, "token": acc.ID}, IP: a.IP})
	})
}

// canReadItem says whether the token reads the item.
func (acc ServiceAccount) canReadItem(it DataItem) bool {
	if acc.UserID != nil {
		return it.Visibility == VisPublic || it.Visibility == VisResidents
	}
	return slices.Contains(acc.Scopes, ReadScope(it.Key))
}

// ExtData returns the items the token reads, of modules that are on.
func (s *ServiceAccountService) ExtData(ctx context.Context, acc ServiceAccount) ([]DataView, error) {
	if acc.UserID != nil {
		return s.Data.views(ctx, VisPublic, VisResidents)
	}
	out := []DataView{}
	for _, sc := range acc.Scopes {
		key, ok := strings.CutPrefix(sc, ScopeReadPrefix)
		if !ok {
			continue
		}
		v, err := s.ExtDataOne(ctx, acc, key)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// ExtDataOne returns one item the token reads; any other is ErrNotFound.
func (s *ServiceAccountService) ExtDataOne(ctx context.Context, acc ServiceAccount, key string) (DataView, error) {
	it, err := s.R.Data.GetByKey(ctx, key)
	if err != nil {
		return DataView{}, err
	}
	if !acc.canReadItem(it) {
		return DataView{}, ErrNotFound
	}
	if it.Owner != "" {
		off, err := s.Data.Modules.DisabledOwners(ctx)
		if err != nil {
			return DataView{}, err
		}
		if off[it.Owner] {
			return DataView{}, ErrNotFound
		}
	}
	return s.Data.view(ctx, it)
}

// ExtTopics returns the residents topics the token may follow: asked ones
// (all it may, when none is asked). A topic it may not follow, or that no
// installed module lets residents follow, is ErrNotFound.
func (s *ServiceAccountService) ExtTopics(ctx context.Context, acc ServiceAccount, asked []string) ([]string, error) {
	all, err := s.Topics(ctx)
	if err != nil {
		return nil, err
	}
	may := []string{}
	for _, t := range all {
		if acc.UserID != nil || slices.Contains(acc.Scopes, t.Scope) {
			may = append(may, t.Topic)
		}
	}
	if len(asked) == 0 {
		return may, nil
	}
	for _, t := range asked {
		if !slices.Contains(may, t) {
			return nil, ErrNotFound
		}
	}
	return asked, nil
}

// ModuleTopicEvent is a module's event on a topic residents may follow,
// published on the core's bus once the module's run is saved.
type ModuleTopicEvent struct {
	Topic   string          `json:"topic"`
	Module  string          `json:"module"`
	Payload json.RawMessage `json:"payload"`
	At      time.Time       `json:"at"`
}

// Subject names the event on the bus.
func (e ModuleTopicEvent) Subject() string { return "module.topic." + e.Topic }

// ExtEventsBuffer is how many events wait for one slow listener before new
// ones are dropped for it.
const ExtEventsBuffer = 32

// EventHub fans residents topics out to the listeners of /api/v1/ext/events.
// It drops events for a listener whose buffer is full: it never blocks.
type EventHub struct {
	mu   sync.Mutex
	subs map[*hubSub]struct{}
}

type hubSub struct {
	owner  int64
	topics map[string]bool
	ch     chan ModuleTopicEvent
}

// Subscribe returns the events of the topics for a listener of owner (a
// token) and a function that stops them; false when owner has max open.
func (h *EventHub) Subscribe(owner int64, topics []string, max int) (<-chan ModuleTopicEvent, func(), bool) {
	sub := &hubSub{owner: owner, topics: map[string]bool{}, ch: make(chan ModuleTopicEvent, ExtEventsBuffer)}
	for _, t := range topics {
		sub.topics[t] = true
	}
	h.mu.Lock()
	open := 0
	for s := range h.subs {
		if s.owner == owner {
			open++
		}
	}
	if open >= max {
		h.mu.Unlock()
		return nil, nil, false
	}
	if h.subs == nil {
		h.subs = map[*hubSub]struct{}{}
	}
	h.subs[sub] = struct{}{}
	h.mu.Unlock()
	return sub.ch, func() {
		h.mu.Lock()
		delete(h.subs, sub)
		h.mu.Unlock()
	}, true
}

// Publish hands e to every listener of its topic that has room.
func (h *EventHub) Publish(_ context.Context, e ModuleTopicEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if !s.topics[e.Topic] {
			continue
		}
		select {
		case s.ch <- e:
		default:
		}
	}
}

// Listeners counts the open listeners.
func (h *EventHub) Listeners() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}
