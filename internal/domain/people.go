package domain

import (
	"context"
	"strings"
)

// people names persons and their premises in messages and lists, for the modules that connect two people (cars, pets).
type people struct {
	R             Repos
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
}

func (s people) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

// userLoc is the language a person reads the bot in.
func (s people) userLoc(ctx context.Context, userID int64) string {
	if s.I18n == nil {
		return "uk"
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return s.I18n.Pick(s.locale(ctx))
	}
	return s.I18n.Pick(u.Locale, s.locale(ctx))
}

// personName is a user's full name ("" when unknown).
func (s people) personName(ctx context.Context, id int64) string {
	u, err := s.R.Users.Get(ctx, id)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(u.FirstName + " " + u.LastName)
}

// premisesText names a person's premises: "House 1, apt 17; House 2, apt 3".
func (s people) premisesText(ctx context.Context, loc string, userID int64) (string, error) {
	rs, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return "", err
	}
	var parts []string
	for _, r := range rs {
		house, err := houseName(ctx, s.R, s.I18n, loc, r.HouseID)
		if err != nil {
			return "", err
		}
		label := PremiseLabel(s.I18n, loc, r.PremiseType, r.Number)
		if house != "" {
			label = house + ", " + label
		}
		parts = append(parts, label)
	}
	return strings.Join(parts, "; "), nil
}

// showPhone is how a message shows a person's phone to its reader; nil leaves the phone out.
type showPhone func(phone string) string

// sharedPhone shows the phone as it is: to a caller the owner chose to send it to.
func sharedPhone(p string) string { return p }

// phoneFor shows phones as reader may see them (ContactsFor): whole with people.contacts, else masked.
func phoneFor(reader User) showPhone {
	return func(p string) string {
		p, _ = ContactsFor(reader, p, "")
		return p
	}
}

// whoText is a person as a call shows them: "Name, House 1, apt 17", and their phone through phone (nil: none).
func (s people) whoText(ctx context.Context, loc string, userID int64, phone showPhone) (string, error) {
	name := s.personName(ctx, userID)
	prem, err := s.premisesText(ctx, loc, userID)
	if err != nil {
		return "", err
	}
	parts := []string{name}
	if prem != "" {
		parts = append(parts, prem)
	}
	if phone != nil {
		if u, err := s.R.Users.Get(ctx, userID); err == nil && u.Phone != "" {
			parts = append(parts, phone(u.Phone))
		}
	}
	return strings.Join(parts, ", "), nil
}

// callPerson builds how viewer sees a person; phone adds their phone.
func (s people) callPerson(ctx context.Context, loc string, id int64, phone bool) (*CallPerson, error) {
	p := &CallPerson{ID: id, Name: s.personName(ctx, id)}
	if s.I18n != nil {
		prem, err := s.premisesText(ctx, loc, id)
		if err != nil {
			return nil, err
		}
		p.Premises = prem
	}
	if phone {
		if u, err := s.R.Users.Get(ctx, id); err == nil {
			p.Phone = u.Phone
		}
	}
	return p, nil
}
