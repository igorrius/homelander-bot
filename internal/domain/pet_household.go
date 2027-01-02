package domain

import (
	"context"
	"slices"
)

// A pet is one record, added by one person. Its owner may share it with the people they live with, so that nobody at
// home adds the same animal again.

// Housemates are the residents a person shares a flat with. An owner and a tenant of a flat don't live together, and
// neither do people with a parking space or a storeroom in common.
func (s *PetService) Housemates(ctx context.Context, userID int64) ([]User, error) {
	homes, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	homes = slices.DeleteFunc(homes, func(r Residency) bool { return r.PremiseType != PremiseApartment })
	out := []User{}
	if len(homes) == 0 {
		return out, nil
	}
	statuses, err := s.R.Statuses.List(ctx, true)
	if err != nil {
		return nil, err
	}
	codes := map[int64]string{}
	for _, st := range statuses {
		codes[st.ID] = st.Code
	}
	for _, home := range homes {
		res, err := s.R.Premises.Residents(ctx, home.PremiseID)
		if err != nil {
			return nil, err
		}
		for _, x := range res {
			mine, theirs := codes[home.StatusID], codes[x.Residency.StatusID]
			apart := mine == "owner" && theirs == "tenant" || mine == "tenant" && theirs == "owner"
			if apart || x.User.ID == userID || !x.User.Resident() || slices.ContainsFunc(out, func(u User) bool { return u.ID == x.User.ID }) {
				continue
			}
			out = append(out, x.User)
		}
	}
	return out, nil
}

// ours returns a person's pets, then those the people they live with share.
func (s *PetService) ours(ctx context.Context, userID int64) ([]Pet, error) {
	out, err := s.R.Pets.ByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	mates, err := s.Housemates(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, u := range mates {
		ps, err := s.R.Pets.ByUser(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, slices.DeleteFunc(ps, func(p Pet) bool { return !p.Household })...)
	}
	return out, nil
}

// shared returns a pet of the person's own or one shared with them; ErrNotFound for any other.
func (s *PetService) shared(ctx context.Context, userID, id int64) (Pet, error) {
	ps, err := s.ours(ctx, userID)
	if err != nil {
		return Pet{}, err
	}
	i := slices.IndexFunc(ps, func(p Pet) bool { return p.ID == id })
	if i < 0 {
		return Pet{}, ErrNotFound
	}
	return ps[i], nil
}

// targets are the people a call about pets goes to, each once: the owners, and whoever they share a pet with.
func (s *PetService) targets(ctx context.Context, pets []Pet, via string) ([]PetCallTarget, error) {
	out := petTargets(pets)
	for _, p := range pets {
		if !p.Household {
			continue
		}
		mates, err := s.Housemates(ctx, p.UserID)
		if err != nil {
			return nil, err
		}
		for _, u := range mates {
			if i := slices.IndexFunc(out, func(t PetCallTarget) bool { return t.UserID == u.ID }); i >= 0 {
				if via == PetViaPhoto { // it may be any of theirs
					out[i].PetID, out[i].About = nil, ""
				}
				continue
			}
			id := p.ID
			out = append(out, PetCallTarget{UserID: u.ID, PetID: &id, About: p.About})
		}
	}
	return out, nil
}

// HouseholdNames are the first names of the people a pet would be shared with.
func (s *PetService) HouseholdNames(ctx context.Context, userID int64) ([]string, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return nil, err
	}
	mates, err := s.Housemates(ctx, userID)
	out := make([]string, 0, len(mates))
	for _, u := range mates {
		out = append(out, u.FirstName)
	}
	return out, err
}

// OwnerName is the first name of who added a pet, for those it is shared with.
func (s *PetService) OwnerName(ctx context.Context, p Pet) string {
	u, err := s.R.Users.Get(ctx, p.UserID)
	if err != nil {
		return ""
	}
	return u.FirstName
}
