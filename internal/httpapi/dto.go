package httpapi

import (
	"context"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// residencyDTO is a residency with the names the web shows. HouseID is null
// (and HouseName "") for a community premise.
type residencyDTO struct {
	ID        int64              `json:"id"`
	PremiseID int64              `json:"premiseId"`
	Number    string             `json:"number"`
	Type      domain.PremiseType `json:"type"`
	Floor     *int               `json:"floor"`
	HouseID   *int64             `json:"houseId"`
	HouseName string             `json:"houseName"`
	// EntranceNumber is the premise's entrance (null: none); EntranceName "" shows "entrance N".
	EntranceNumber *int                 `json:"entranceNumber"`
	EntranceName   string               `json:"entranceName"`
	StatusID       int64                `json:"statusId"`
	StatusNames    domain.LocalizedText `json:"statusNames"`
	// ProxyStatusNames is the owner status a checked power of attorney adds (null: none).
	ProxyStatusNames domain.LocalizedText `json:"proxyStatusNames"`
}

// houseRef is a house id for JSON: null for 0 (community premises).
func houseRef(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

type userDTO struct {
	ID        int64  `json:"id"`
	Phone     string `json:"phone"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Locale    string `json:"locale"`
	// Resident: active, with at least one residency (computed, never stored).
	Resident bool `json:"resident"`
	// Roles are the roles the person holds.
	Roles       []roleRefDTO `json:"roles"`
	IsMCP       *bool        `json:"isMcp,omitempty"`
	Status      string       `json:"status,omitempty"`
	Source      string       `json:"source,omitempty"`
	HasTelegram *bool        `json:"hasTelegram,omitempty"`
	CreatedAt   *time.Time   `json:"createdAt,omitempty"`
	ApprovedAt  *time.Time   `json:"approvedAt,omitempty"`
	ActivatedAt *time.Time   `json:"activatedAt,omitempty"`
	// EraseRequestedAt: the person asked to have their data erased (#394); ErasedAt: it was (admin cards only).
	EraseRequestedAt *time.Time `json:"eraseRequestedAt,omitempty"`
	ErasedAt         *time.Time `json:"erasedAt,omitempty"`
	// MovedOutAt: marked as moved out (#396); set on a pending application, the person is coming back.
	MovedOutAt *time.Time `json:"movedOutAt,omitempty"`
	// RejectedAt: the person's last application was rejected (#407); on a pending one, they were turned down before.
	RejectedAt *time.Time `json:"rejectedAt,omitempty"`
	// ApplicationNote: what the person wrote in the form's "additional information" (admin cards only, #407).
	ApplicationNote string         `json:"applicationNote,omitempty"`
	Residencies     []residencyDTO `json:"residencies"`
	// ListHint is what the resident list says of a pending application: "auto" or "differs" (lists only).
	ListHint string `json:"listHint,omitempty"`
}

type houseDTO struct {
	ID        int64            `json:"id"`
	Name      string           `json:"name"`
	Address   string           `json:"address"`
	Latitude  *float64         `json:"latitude"`
	Longitude *float64         `json:"longitude"`
	Kind      domain.HouseKind `json:"kind"`
	SortOrder int              `json:"sortOrder"`
	Archived  bool             `json:"archived"`
	// Premises is how many premises the house has (lists only).
	Premises *int `json:"premises,omitempty"`
}

func toHouse(h domain.House) houseDTO {
	return houseDTO{ID: h.ID, Name: h.Name, Address: h.Address, Latitude: h.Latitude, Longitude: h.Longitude,
		Kind: h.Kind, SortOrder: h.SortOrder, Archived: h.Archived}
}

func (h houseDTO) domain() domain.House {
	return domain.House{ID: h.ID, Name: h.Name, Address: h.Address, Latitude: h.Latitude, Longitude: h.Longitude,
		Kind: h.Kind, SortOrder: h.SortOrder, Archived: h.Archived}
}

type statusDTO struct {
	ID        int64                `json:"id"`
	Code      string               `json:"code"`
	Names     domain.LocalizedText `json:"names"`
	SortOrder int                  `json:"sortOrder"`
	Archived  bool                 `json:"archived"`
	// AutoLabel: the system keeps a label for the status on its people. In a
	// request, absent means on for a new status and unchanged for an edit.
	AutoLabel *bool `json:"autoLabel"`
}

func toStatus(s domain.ResidencyStatus) statusDTO {
	auto := s.AutoLabel
	return statusDTO{s.ID, s.Code, s.Names, s.SortOrder, s.Archived, &auto}
}

// namer resolves house and status names for residencies, loading each list once.
type namer struct {
	api      API
	houses   map[int64]domain.House
	statuses map[int64]domain.ResidencyStatus
	users    map[int64]string // display names looked up so far
	// Chat, topic and label names, loaded on first use (nil until then).
	chats, topics, labels map[int64]string
	premises              map[int64]domain.Premise // loaded by loadPremises
}

// loadPremises reads the premises with these ids into n.premises.
func (n *namer) loadPremises(ctx context.Context, ids []int64) error {
	if n.premises == nil {
		n.premises = map[int64]domain.Premise{}
	}
	var missing []int64
	for _, id := range ids {
		if _, ok := n.premises[id]; !ok && id != 0 {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	got, err := n.api.Stock.PremisesByID(ctx, missing)
	for id, p := range got {
		n.premises[id] = p
	}
	return err
}

func newNamer(ctx context.Context, api API) (*namer, error) {
	n := &namer{api: api, houses: map[int64]domain.House{}, statuses: map[int64]domain.ResidencyStatus{}, users: map[int64]string{}}
	hs, err := api.Catalog.Houses(ctx, true)
	if err != nil {
		return nil, err
	}
	for _, h := range hs {
		n.houses[h.ID] = h
	}
	ss, err := api.Catalog.Statuses(ctx, true)
	if err != nil {
		return nil, err
	}
	for _, s := range ss {
		n.statuses[s.ID] = s
	}
	return n, nil
}

// userName returns a user's full name, their phone when nameless, or "" when the user cannot be read.
func (n *namer) userName(ctx context.Context, id int64) string {
	if name, ok := n.users[id]; ok {
		return name
	}
	name := ""
	if u, err := n.api.Users.Get(ctx, id); err == nil {
		name = strings.TrimSpace(u.FirstName + " " + u.LastName)
		if name == "" {
			name = u.Phone
		}
	}
	n.users[id] = name
	return name
}

// chatNames fills the chat, topic ("Chat › Topic") and label name maps once per request.
// A list that cannot be read leaves its names empty; the client then shows the raw target.
func (n *namer) chatNames(ctx context.Context) {
	if n.chats != nil {
		return
	}
	n.chats, n.topics, n.labels = map[int64]string{}, map[int64]string{}, map[int64]string{}
	if cs, err := n.api.Chats.List(ctx); err == nil {
		for _, c := range cs {
			n.chats[c.ID] = c.Title
			for _, t := range c.Topics {
				n.topics[t.ID] = c.Title + " › " + t.Title
			}
		}
	}
	if ls, err := n.api.Labels.List(ctx); err == nil {
		for _, l := range ls {
			n.labels[l.ID] = l.Name
		}
	}
}

// proxyStatusNames names the status a power of attorney adds to a residency; nil when none.
func (n *namer) proxyStatusNames(r domain.Residency) domain.LocalizedText {
	if r.ProxyStatusID == 0 {
		return nil
	}
	names := n.statuses[r.ProxyStatusID].Names
	if names == nil {
		names = domain.LocalizedText{}
	}
	return names
}

func (n *namer) residencies(rs []domain.Residency) []residencyDTO {
	out := make([]residencyDTO, 0, len(rs))
	for _, r := range rs {
		out = append(out, residencyDTO{ID: r.ID, PremiseID: r.PremiseID, Number: r.Number, Type: r.PremiseType, Floor: r.Floor,
			HouseID: houseRef(r.HouseID), HouseName: n.houses[r.HouseID].Name, EntranceNumber: entranceRef(r.EntranceNumber),
			EntranceName: r.EntranceName, StatusID: r.StatusID, StatusNames: n.statuses[r.StatusID].Names,
			ProxyStatusNames: n.proxyStatusNames(r)})
	}
	return out
}

// toUser builds the public view of a user (no status details).
func (n *namer) toUser(u domain.User, rs []domain.Residency) userDTO {
	return userDTO{ID: u.ID, Phone: u.Phone, FirstName: u.FirstName, LastName: u.LastName, Locale: u.Locale,
		Resident: u.Resident(), Roles: toRoleRefs(u.Roles), Residencies: n.residencies(rs)}
}

// toAdminUser adds what only admins see.
func (n *namer) toAdminUser(u domain.User, rs []domain.Residency, hasTelegram bool) userDTO {
	d := n.toUser(u, rs)
	d.Status, d.Source, d.HasTelegram = string(u.Status), string(u.Source), &hasTelegram
	d.IsMCP = &u.IsMCP
	d.CreatedAt, d.ApprovedAt, d.ActivatedAt = &u.CreatedAt, u.ApprovedAt, u.ActivatedAt
	d.EraseRequestedAt, d.ErasedAt, d.MovedOutAt = u.EraseRequestedAt, u.ErasedAt, u.MovedOutAt
	d.RejectedAt, d.ApplicationNote = u.RejectedAt, u.ApplicationNote
	return d
}
