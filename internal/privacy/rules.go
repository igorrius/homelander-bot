// Package privacy holds the country-agnostic parts of personal data consent: the rules a community
// follows for each category of processing purpose, the packs that pre-fill those rules and the
// consent texts for a country, and the rendering of those texts. It knows nothing about laws: a
// pack is data, and the domain decides what to do with a rule.
package privacy

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"
)

// Categories of processing purposes. Rules are written per category, so a purpose a new module
// declares has a rule as soon as it names its category.
const (
	CategoryAccount      = "account"      // being a member: name, phone, premise
	CategoryVerification = "verification" // proving a right: ownership and power-of-attorney papers
	CategoryFinance      = "finance"      // money records tied to a person
	CategoryVisibility   = "visibility"   // showing a person's data to other residents
	CategoryModeration   = "moderation"   // keeping order in chats
	CategorySecurity     = "security"     // sessions, sign-in codes, the audit log
	CategoryTransfer     = "transfer"     // copies kept or read elsewhere: backups, AI agents
)

// Categories lists every category in a stable order.
var Categories = []string{CategoryAccount, CategoryVerification, CategoryFinance, CategoryVisibility,
	CategoryModeration, CategorySecurity, CategoryTransfer}

// Legal bases. The mechanism only tells consent from the rest: consent is asked, any other basis
// is only stated in the policy.
const (
	BasisConsent            = "consent"
	BasisContract           = "contract"
	BasisLegalObligation    = "legal_obligation"
	BasisLegitimateInterest = "legitimate_interest"
	BasisNone               = "none"
)

// When consent is asked.
const (
	AskRegistration = "registration" // in the registration form
	AskFirstUse     = "first_use"    // the first time the purpose needs the data
	AskNoticeOnly   = "notice_only"  // never asked, only stated
)

// Ways consent can be given.
const (
	FormCheckbox  = "checkbox"
	FormBotButton = "bot_button"
	FormPaper     = "paper"
)

// When a new version of a consent text needs consent again.
const (
	ReconsentMaterial = "material" // only a version the admin marked material
	ReconsentAny      = "any"      // every new version
)

// What happens to a purpose's data after consent is withdrawn.
const (
	WithdrawDelete    = "delete"              // delete after the retention period
	WithdrawAnonymize = "anonymize"           // keep the records without the person
	WithdrawKeep      = "keep_for_obligation" // keep: another basis applies
)

var (
	bases     = []string{BasisConsent, BasisContract, BasisLegalObligation, BasisLegitimateInterest, BasisNone}
	asks      = []string{AskRegistration, AskFirstUse, AskNoticeOnly}
	forms     = []string{FormCheckbox, FormBotButton, FormPaper}
	reconsent = []string{ReconsentMaterial, ReconsentAny}
	withdraws = []string{WithdrawDelete, WithdrawAnonymize, WithdrawKeep}
)

// Rule is what a community decided for one category or one purpose.
type Rule struct {
	Basis      string   `json:"basis"`
	Ask        string   `json:"ask,omitempty"`
	Form       []string `json:"form,omitempty"`
	MinAge     int      `json:"minAge,omitempty"`
	Reconsent  string   `json:"reconsent,omitempty"`
	Expires    string   `json:"expires,omitempty"` // ISO 8601 period, "" = never
	OnWithdraw string   `json:"onWithdraw,omitempty"`
	Retention  string   `json:"retention,omitempty"` // ISO 8601 period after withdrawal or the end
	Adequate   []string `json:"adequate,omitempty"`  // transfer: where data may go without consent
}

// NeedsConsent reports whether the rule asks people for consent.
func (r Rule) NeedsConsent() bool { return r.Basis == BasisConsent && r.Ask != AskNoticeOnly }

// merge returns r with every set field of o put over it.
func (r Rule) merge(o Rule) Rule {
	if o.Basis != "" {
		r.Basis = o.Basis
	}
	if o.Ask != "" {
		r.Ask = o.Ask
	}
	if o.Form != nil {
		r.Form = o.Form
	}
	if o.MinAge != 0 {
		r.MinAge = o.MinAge
	}
	if o.Reconsent != "" {
		r.Reconsent = o.Reconsent
	}
	if o.Expires != "" {
		r.Expires = o.Expires
	}
	if o.OnWithdraw != "" {
		r.OnWithdraw = o.OnWithdraw
	}
	if o.Retention != "" {
		r.Retention = o.Retention
	}
	if o.Adequate != nil {
		r.Adequate = o.Adequate
	}
	return r
}

// Rules are all of a community's rules: one per category, optional per-purpose overrides, and the
// facts the policy must state.
type Rules struct {
	NoticeFields []string        `json:"noticeFields"`
	Categories   map[string]Rule `json:"categories"`
	Overrides    map[string]Rule `json:"overrides,omitempty"`
}

// For returns the rule of a purpose: its category's rule with the purpose's override over it.
// A category without a rule asks for consent on first use.
func (rs Rules) For(purpose, category string) Rule {
	r, ok := rs.Categories[category]
	if !ok {
		r = Rule{Basis: BasisConsent, Ask: AskFirstUse}
	}
	if o, ok := rs.Overrides[purpose]; ok {
		r = r.merge(o)
	}
	if r.Basis == BasisConsent && r.Ask == "" {
		r.Ask = AskFirstUse
	}
	if r.Reconsent == "" {
		r.Reconsent = ReconsentMaterial
	}
	if r.OnWithdraw == "" {
		r.OnWithdraw = WithdrawDelete
	}
	return r
}

// Validate checks every category has a rule and every value is known.
func (rs Rules) Validate() error {
	for _, c := range Categories {
		if _, ok := rs.Categories[c]; !ok {
			return fmt.Errorf("category %q has no rule", c)
		}
	}
	for c, r := range rs.Categories {
		if !slices.Contains(Categories, c) {
			return fmt.Errorf("unknown category %q", c)
		}
		if err := r.validate(true); err != nil {
			return fmt.Errorf("category %q: %w", c, err)
		}
	}
	for p, r := range rs.Overrides {
		if err := r.validate(false); err != nil {
			return fmt.Errorf("override %q: %w", p, err)
		}
	}
	return nil
}

func (r Rule) validate(full bool) error {
	check := func(name, v string, allowed []string) error {
		if v == "" && !full {
			return nil
		}
		if !slices.Contains(allowed, v) {
			return fmt.Errorf("%s %q is not one of %v", name, v, allowed)
		}
		return nil
	}
	if err := check("basis", r.Basis, bases); err != nil {
		return err
	}
	for _, f := range []struct {
		name, v string
		allowed []string
	}{{"ask", r.Ask, asks}, {"reconsent", r.Reconsent, reconsent}, {"onWithdraw", r.OnWithdraw, withdraws}} {
		if f.v != "" {
			if err := check(f.name, f.v, f.allowed); err != nil {
				return err
			}
		}
	}
	for _, f := range r.Form {
		if !slices.Contains(forms, f) {
			return fmt.Errorf("form %q is not one of %v", f, forms)
		}
	}
	if r.MinAge < 0 || r.MinAge > 21 {
		return fmt.Errorf("minAge %d out of range", r.MinAge)
	}
	for _, p := range []string{r.Expires, r.Retention} {
		if p == "" {
			continue
		}
		if _, err := ParsePeriod(p); err != nil {
			return err
		}
	}
	return nil
}

// Period is a calendar period: years, months and days.
type Period struct{ Years, Months, Days int }

// AddTo returns t moved forward by the period.
func (p Period) AddTo(t time.Time) time.Time { return t.AddDate(p.Years, p.Months, p.Days) }

var periodRe = regexp.MustCompile(`^P(?:(\d+)Y)?(?:(\d+)M)?(?:(\d+)W)?(?:(\d+)D)?$`)

// ParsePeriod reads an ISO 8601 period of years, months, weeks and days ("P1Y", "P30D", "P0D").
func ParsePeriod(s string) (Period, error) {
	m := periodRe.FindStringSubmatch(s)
	if m == nil || s == "P" {
		return Period{}, fmt.Errorf("period %q is not like P1Y2M3D", s)
	}
	n := func(i int) int {
		v, _ := strconv.Atoi(m[i])
		return v
	}
	return Period{Years: n(1), Months: n(2), Days: n(3)*7 + n(4)}, nil
}
