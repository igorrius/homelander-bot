package httpapi

import (
	"context"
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
	// AccessEndedAt: the person's last temporary role ended and left them with nothing (#412); EraseDueAt: when their
	// data is erased because of it.
	AccessEndedAt *time.Time `json:"accessEndedAt,omitempty"`
	EraseDueAt    *time.Time `json:"eraseDueAt,omitempty"`
	// MergedInto: this duplicate account was merged into that one at MergedAt (#497, admin cards only).
	MergedInto *int64     `json:"mergedInto,omitempty"`
	MergedAt   *time.Time `json:"mergedAt,omitempty"`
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

// namer resolves house and status names for residencies, loading each list once. It also shows people as the
// signed-in viewer may see them: their personal contacts (phone, messenger account) masked without people.contacts.
type namer struct {
	api API
	// viewer is the signed-in person of the request (zero when nobody is: everything is masked).
	viewer   domain.User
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
	viewer, _ := ctx.Value(userKey{}).(domain.User)
	n := &namer{api: api, viewer: viewer, houses: map[int64]domain.House{}, statuses: map[int64]domain.ResidencyStatus{}, users: map[int64]string{}}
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

// userName returns a user's full name; when nameless, their phone to a viewer with people.contacts, else "#<id>"
// (domain.DisplayName); "" when the user cannot be read.
func (n *namer) userName(ctx context.Context, id int64) string {
	if name, ok := n.users[id]; ok {
		return name
	}
	name := ""
	if u, err := n.api.Users.Get(ctx, id); err == nil {
		name = domain.DisplayName(n.viewer, u)
	}
	n.users[id] = name
	return name
}

// contacts returns a person's phone and messenger username as the viewer may see them (domain.ContactsFor).
func (n *namer) contacts(phone, username string) (string, string) {
	return domain.ContactsFor(n.viewer, phone, username)
}

// externalID returns a person's messenger account id as the viewer may see it: "" without people.contacts.
func (n *namer) externalID(id string) string { return domain.ExternalIDFor(n.viewer, id) }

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

// toUser builds the public view of a user (no status details), the phone whole: the person's own view (/me).
func (n *namer) toUser(u domain.User, rs []domain.Residency) userDTO {
	return userDTO{ID: u.ID, Phone: u.Phone, FirstName: u.FirstName, LastName: u.LastName, Locale: u.Locale,
		Resident: u.Resident(), Roles: toRoleRefs(u.Roles), Residencies: n.residencies(rs)}
}

// toAdminUser adds what only staff see; the phone as the viewer may see it.
func (n *namer) toAdminUser(u domain.User, rs []domain.Residency, hasTelegram bool) userDTO {
	d := n.toUser(u, rs)
	d.Phone, _ = n.contacts(u.Phone, "")
	d.Status, d.Source, d.HasTelegram = string(u.Status), string(u.Source), &hasTelegram
	d.IsMCP = &u.IsMCP
	d.CreatedAt, d.ApprovedAt, d.ActivatedAt = &u.CreatedAt, u.ApprovedAt, u.ActivatedAt
	d.EraseRequestedAt, d.ErasedAt, d.MovedOutAt = u.EraseRequestedAt, u.ErasedAt, u.MovedOutAt
	d.RejectedAt, d.ApplicationNote = u.RejectedAt, u.ApplicationNote
	d.MergedInto, d.MergedAt = u.MergedInto, u.MergedAt
	if u.AccessEndedAt != nil && !u.HasRole() && !u.HasResidency {
		due := u.AccessEndedAt.Add(domain.AccessEndedKeep)
		d.AccessEndedAt, d.EraseDueAt = u.AccessEndedAt, &due
	}
	return d
}

// contactKeys are the audit detail keys the system writes with a person's messenger account in them, emptied for a
// viewer without people.contacts whatever the value's type (an id may be stored as a number):
//   - addedBy: who added the bot to a chat (chat.added, chat.auto_left), their messenger id;
//   - by_external_id: the chat admin who lifted a penalty by hand in the messenger (penalty.lifted_in_telegram).
//
// No audit entry stores a username. Phones are found by their form, whatever the key (owner and representative
// names, custom field values).
var contactKeys = map[string]bool{"addedBy": true, "by_external_id": true}

// details returns audit details as the viewer may see them: without people.contacts, every phone in them (at any
// depth) masked and every messenger account emptied. The entry itself is not changed.
func (n *namer) details(d map[string]any) map[string]any {
	if d == nil || n.viewer.Can(domain.PermPeopleContacts) {
		return d
	}
	out := make(map[string]any, len(d))
	for k, v := range d {
		switch {
		case contactKeys[k] && v != nil && v != "":
			v = ""
		case !contactKeys[k]:
			v = n.detail(v)
		}
		out[k] = v
	}
	return out
}

func (n *namer) detail(v any) any {
	switch x := v.(type) {
	case string:
		return domain.MaskIfPhone(n.viewer, x)
	case map[string]any:
		return n.details(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = n.detail(e)
		}
		return out
	}
	return v
}
