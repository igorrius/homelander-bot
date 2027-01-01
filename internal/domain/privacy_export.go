package domain

import (
	"context"
	"time"
)

// ExportedConsent is one consent log entry in a person's export.
type ExportedConsent struct {
	Purpose  string    `json:"purpose"`
	Action   string    `json:"action"`
	Document *int64    `json:"documentId,omitempty"`
	Target   string    `json:"target,omitempty"`
	Via      string    `json:"via"`
	At       time.Time `json:"at"`
}

// ExportedResidency is one entry of a personal export.
type ExportedResidency struct {
	PremiseID int64     `json:"premiseId"`
	Number    string    `json:"number"`
	Type      string    `json:"type"`
	Since     time.Time `json:"since"`
}

// ExportedMessenger is one entry of a personal export.
type ExportedMessenger struct {
	Type     string    `json:"type"`
	Username string    `json:"username,omitempty"`
	LinkedAt time.Time `json:"linkedAt"`
}

// ExportedContribution is one entry of a personal export.
type ExportedContribution struct {
	ProjectID int64  `json:"projectId"`
	PremiseID *int64 `json:"premiseId,omitempty"`
	Amount    int64  `json:"amountMinor"`
	Day       string `json:"day"`
	Way       string `json:"way"`
	Note      string `json:"note,omitempty"`
	State     string `json:"state"`
}

// ExportedOwnership is one entry of a personal export.
type ExportedOwnership struct {
	PremiseID int64   `json:"premiseId"`
	Share     string  `json:"share"`
	ValidFrom string  `json:"validFrom"`
	ValidTo   *string `json:"validTo,omitempty"`
	State     string  `json:"state"`
	// Fields are the record's custom field values by field code (#382).
	Fields RecordValues `json:"fields,omitempty"`
}

// ExportedPOA is one entry of a personal export.
type ExportedPOA struct {
	PremiseID int64   `json:"premiseId"`
	Scope     string  `json:"scope"`
	ValidFrom string  `json:"validFrom"`
	ValidTo   *string `json:"validTo,omitempty"`
	State     string  `json:"state"`
}

// ExportedPet is one entry of a personal export.
type ExportedPet struct {
	Kind    string    `json:"kind"`
	About   string    `json:"about"`
	Tag     string    `json:"tag"`
	AddedAt time.Time `json:"addedAt"`
}

// ExportedVehicle is one entry of a personal export.
type ExportedVehicle struct {
	Name    string    `json:"name,omitempty"`
	Plate   string    `json:"plate"`
	AddedAt time.Time `json:"addedAt"`
}

// PersonalExport is what the community keeps about a person, for their right of access: who they
// are, where they live, their messengers, consents, money and property records.
type PersonalExport struct {
	ExportedAt time.Time `json:"exportedAt"`
	Profile    struct {
		FirstName   string     `json:"firstName"`
		LastName    string     `json:"lastName"`
		Phone       string     `json:"phone"`
		Locale      string     `json:"locale"`
		Status      string     `json:"status"`
		Resident    bool       `json:"resident"`
		Roles       []string   `json:"roles"`
		CreatedAt   time.Time  `json:"createdAt"`
		ActivatedAt *time.Time `json:"activatedAt,omitempty"`
	} `json:"profile"`
	Residencies      []ExportedResidency    `json:"residencies"`
	Messengers       []ExportedMessenger    `json:"messengers"`
	Consents         []ExportedConsent      `json:"consents"`
	Contributions    []ExportedContribution `json:"contributions"`
	Ownerships       []ExportedOwnership    `json:"ownerships"`
	PowersOfAttorney []ExportedPOA          `json:"powersOfAttorney"`
	Vehicles         []ExportedVehicle      `json:"vehicles"`
	Pets             []ExportedPet          `json:"pets"`
}

// Export gathers what the community keeps about a user, and audits that they took it.
func (s *PrivacyService) Export(ctx context.Context, userID int64, a Actor) (PersonalExport, error) {
	var out PersonalExport
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return out, err
	}
	out.ExportedAt = s.Now()
	p := &out.Profile
	p.FirstName, p.LastName, p.Phone, p.Locale, p.Status = u.FirstName, u.LastName, u.Phone, u.Locale, string(u.Status)
	p.Resident, p.CreatedAt, p.ActivatedAt = u.Resident(), u.CreatedAt, u.ActivatedAt
	p.Roles = []string{}
	for _, r := range u.Roles {
		p.Roles = append(p.Roles, r.Name)
	}
	rs, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return out, err
	}
	for _, r := range rs {
		out.Residencies = append(out.Residencies, ExportedResidency{r.PremiseID, r.Number, string(r.PremiseType), r.CreatedAt})
	}
	chs, err := s.R.Channels.ListByUser(ctx, userID)
	if err != nil {
		return out, err
	}
	for _, c := range chs {
		out.Messengers = append(out.Messengers, ExportedMessenger{c.Type, c.Username, c.LinkedAt})
	}
	events, err := s.R.Privacy.Events(ctx, userID)
	if err != nil {
		return out, err
	}
	for _, e := range events {
		out.Consents = append(out.Consents, ExportedConsent{Purpose: e.Purpose, Action: e.Action, Document: e.DocumentID,
			Target: e.Target, Via: e.Via, At: e.At})
	}
	if s.R.Contributions != nil {
		cs, _, err := s.R.Contributions.List(ctx, ContributionFilter{CreatedBy: userID, Origin: OriginResident, Limit: 10000})
		if err != nil {
			return out, err
		}
		for _, c := range cs {
			out.Contributions = append(out.Contributions, ExportedContribution{c.ProjectID, c.PremiseID, c.Amount, c.Day, string(c.Way), c.Note, string(c.State)})
		}
	}
	if s.R.Property != nil {
		own, err := s.R.Property.OwnershipsByUser(ctx, userID)
		if err != nil {
			return out, err
		}
		ids := make([]int64, 0, len(own))
		for _, o := range own {
			ids = append(ids, o.ID)
		}
		vals := map[int64]RecordValues{}
		if s.R.Fields != nil {
			if vals, err = (&FieldService{R: s.R}).Values(ctx, FieldOnOwnership, ids); err != nil {
				return out, err
			}
		}
		for _, o := range own {
			out.Ownerships = append(out.Ownerships, ExportedOwnership{o.PremiseID, o.Share.String(), o.ValidFrom, o.ValidTo, string(o.State),
				vals[o.ID]})
		}
		poas, err := s.R.Property.POAsByRep(ctx, userID)
		if err != nil {
			return out, err
		}
		for _, x := range poas {
			out.PowersOfAttorney = append(out.PowersOfAttorney, ExportedPOA{x.PremiseID, x.Scope, x.ValidFrom, x.ValidTo, string(x.State)})
		}
	}
	if s.R.Vehicles != nil {
		vs, err := s.R.Vehicles.ByUser(ctx, userID)
		if err != nil {
			return out, err
		}
		for _, v := range vs {
			out.Vehicles = append(out.Vehicles, ExportedVehicle{v.Name, v.Plate, v.CreatedAt})
		}
	}
	if s.R.Pets != nil {
		ps, err := s.R.Pets.ByUser(ctx, userID)
		if err != nil {
			return out, err
		}
		for _, p := range ps {
			out.Pets = append(out.Pets, ExportedPet{p.Kind, p.About, p.Tag, p.CreatedAt})
		}
	}
	err = s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: ActPrivacyExport, Target: UserTarget(userID),
		Details: a.AuditDetails(nil), IP: a.IP})
	return out, err
}
