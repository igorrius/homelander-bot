package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/igorrius/homelander-bot/internal/privacy"
)

// PrivacyTarget is the audit target of the privacy settings.
const PrivacyTarget = "privacy"

// Privacy audit actions.
const (
	ActPrivacyConsentGiven     = "privacy.consent.given"
	ActPrivacyConsentAttested  = "privacy.consent.attested"
	ActPrivacyConsentWithdrawn = "privacy.consent.withdrawn"
	// ActPrivacyDataHandled: the data of a withdrawn consent was deleted or kept, as the rules say.
	ActPrivacyDataHandled    = "privacy.data.handled"
	ActPrivacyExport         = "privacy.export"
	ActPrivacyDraftFilled    = "privacy.draft.filled"
	ActPrivacyDraftSaved     = "privacy.draft.saved"
	ActPrivacyDraftText      = "privacy.draft.text"
	ActPrivacyDraftDiscarded = "privacy.draft.discarded"
	ActPrivacyRulesPublished = "privacy.rules.published"
)

// consentAuditAction is the audit action of recording a consent event of action (given or attested).
func consentAuditAction(action string) string {
	if action == ConsentAttested {
		return ActPrivacyConsentAttested
	}
	return ActPrivacyConsentGiven
}

// PolicyPath is where the personal data policy is served.
const PolicyPath = "/p/privacy"

// ErrConsentRequired means the person has no valid consent for the purpose yet; ConsentRequiredError
// says which text to show them.
var ErrConsentRequired = errors.New("consent_required")

// ConsentRequiredError carries the text a person must agree to before the action can go on.
type ConsentRequiredError struct {
	Purpose  string
	Document PrivacyDocument
	Rule     privacy.Rule
	// Renewal: they agreed before, but the text changed (or the consent expired).
	Renewal bool
}

func (e *ConsentRequiredError) Error() string { return ErrConsentRequired.Error() + ": " + e.Purpose }

// Unwrap lets errors.Is match ErrConsentRequired.
func (e *ConsentRequiredError) Unwrap() error { return ErrConsentRequired }

// PrivacyService keeps the personal data rules, the consent texts and the consent log. It knows no
// law: the rules come from a pack the community filled them from (or from the admin), and modules
// say what they process through their purposes.
type PrivacyService struct {
	R       Repos
	Now     Clock
	Modules *ModuleService
	I18n    Translator
	// Packs are the shipped packs; DefaultPack fills the rules until an admin publishes their own.
	Packs       privacy.Packs
	DefaultPack string
	// Core are the purposes of the core (accounts, sign-in, backups, agents).
	Core          []Purpose
	Locales       []string
	PublicURL     string
	DefaultLocale func(ctx context.Context) string
	// Notifier sends consent requests in the bot; nil sends none.
	Notifier *Notifier
}

// PurposeAccount is being a member of the community: the account itself.
const PurposeAccount = "users.account"

// CorePurposes are the purposes of the core, outside any module.
func CorePurposes() []Purpose {
	return []Purpose{
		{Code: PurposeAccount, Category: privacy.CategoryAccount, TitleKey: "privacy.purpose.account.title",
			DescriptionKey: "privacy.purpose.account.about",
			DataKeys:       []string{"privacy.data.name", "privacy.data.phone", "privacy.data.premise", "privacy.data.residency", "privacy.data.messenger"}},
		{Code: "auth.security", Category: privacy.CategorySecurity, TitleKey: "privacy.purpose.security.title",
			DescriptionKey: "privacy.purpose.security.about",
			DataKeys:       []string{"privacy.data.ip", "privacy.data.browser", "privacy.data.actions"}},
		{Code: "backup.offsite", Category: privacy.CategoryTransfer, TitleKey: "privacy.purpose.backup.title",
			DescriptionKey: "privacy.purpose.backup.about", DataKeys: []string{"privacy.data.everything"}},
		{Code: "mcp.agents", Category: privacy.CategoryTransfer, TitleKey: "privacy.purpose.agents.title",
			DescriptionKey: "privacy.purpose.agents.about", DataKeys: []string{"privacy.data.adminVisible"}},
	}
}

// Purposes returns every declared purpose: the core's, then each module's in registry order.
func (s *PrivacyService) Purposes() []Purpose {
	out := slices.Clone(s.Core)
	if s.Modules != nil {
		for _, d := range s.Modules.Defs {
			out = append(out, d.Purposes...)
		}
	}
	return out
}

// Purpose returns a declared purpose.
func (s *PrivacyService) Purpose(code string) (Purpose, bool) {
	for _, p := range s.Purposes() {
		if p.Code == code {
			return p, true
		}
	}
	return Purpose{}, false
}

func (s *PrivacyService) defaultPack() *privacy.Pack {
	if p, ok := s.Packs.Get(s.DefaultPack); ok {
		return p
	}
	p, _ := s.Packs.Get(privacy.EmptyPack)
	return p
}

// sourcePack is the pack a ruleset's missing texts are filled from.
func (s *PrivacyService) sourcePack(r Ruleset) *privacy.Pack {
	if p, ok := s.Packs.Get(r.SourcePack); ok {
		return p
	}
	p, _ := s.Packs.Get(privacy.EmptyPack)
	return p
}

// Ruleset returns the rules in force; the built-in default before Ensure stored one.
func (s *PrivacyService) Ruleset(ctx context.Context) (Ruleset, error) {
	r, err := s.R.Privacy.PublishedRuleset(ctx)
	if errors.Is(err, ErrNotFound) {
		p := s.defaultPack()
		return Ruleset{SourcePack: p.Code, PackVersion: p.Version, Rules: p.Rules, State: PrivacyPublished}, nil
	}
	return r, err
}

// Rule returns the rule of a purpose under the rules in force.
func (s *PrivacyService) Rule(ctx context.Context, code string) (privacy.Rule, Ruleset, error) {
	p, ok := s.Purpose(code)
	if !ok {
		return privacy.Rule{}, Ruleset{}, fmt.Errorf("privacy purpose %q: %w", code, ErrNotFound)
	}
	r, err := s.Ruleset(ctx)
	if err != nil {
		return privacy.Rule{}, Ruleset{}, err
	}
	return r.Rules.For(p.Code, p.Category), r, nil
}

func (s *PrivacyService) locales(p *privacy.Pack) []string {
	var out []string
	for _, l := range s.Locales {
		if slices.Contains(p.Locales, l) {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		out = []string{p.Locales[0]}
	}
	return out
}

func (s *PrivacyService) t(locale, key string) string {
	if s.I18n == nil {
		return key
	}
	return s.I18n.T(locale, key, nil, nil)
}

// purposeText is a purpose as texts show it in locale.
func (s *PrivacyService) purposeText(p Purpose, rules privacy.Rules, locale string) privacy.PurposeText {
	pt := privacy.PurposeText{Code: p.Code, Category: p.Category, Title: s.t(locale, p.TitleKey), Optional: p.Optional,
		Rule: rules.For(p.Code, p.Category)}
	if p.DescriptionKey != "" {
		pt.Description = s.t(locale, p.DescriptionKey)
	}
	for _, k := range p.DataKeys {
		pt.Data = append(pt.Data, s.t(locale, k))
	}
	return pt
}

// templateData fills a pack's templates for locale. A controller not named yet shows as the site's
// admins, never as the community: a community is not a legal person and cannot be a controller.
func (s *PrivacyService) templateData(ctx context.Context, r Ruleset, locale string) (privacy.TemplateData, error) {
	c := r.Controller
	site, err := s.R.Site.Get(ctx)
	if err != nil {
		return privacy.TemplateData{}, err
	}
	community := site.CommunityName[locale]
	if community == "" {
		for _, v := range site.CommunityName {
			if v != "" {
				community = v
				break
			}
		}
	}
	if c.Name == "" {
		c.Name = s.t(locale, "privacy.controller.fallback")
	}
	if c.Contact == "" {
		c.Contact = s.t(locale, "privacy.controller.contactFallback")
	}
	d := privacy.TemplateData{Controller: c, Community: community, PolicyURL: strings.TrimRight(s.PublicURL, "/") + PolicyPath, Rules: r.Rules}
	for _, p := range s.Purposes() {
		d.Purposes = append(d.Purposes, s.purposeText(p, r.Rules, locale))
	}
	return d, nil
}

func digest(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// Ensure makes sure rules are in force and every text the rules need exists. Before an admin
// published their own rules, the default pack's rules are published by the system, and its texts
// follow the code: a text that renders differently (a new purpose, a new pack version) gets a new,
// non-material version. Under an admin's rules only missing texts are added.
func (s *PrivacyService) Ensure(ctx context.Context) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		r, err := s.R.Privacy.PublishedRuleset(ctx)
		now := s.Now()
		switch {
		case errors.Is(err, ErrNotFound):
			p := s.defaultPack()
			r = Ruleset{SourcePack: p.Code, PackVersion: p.Version, Rules: p.Rules, State: PrivacyPublished,
				CreatedAt: now, PublishedAt: &now}
			if err := s.R.Privacy.CreateRuleset(ctx, &r); err != nil {
				return err
			}
		case err != nil:
			return err
		case r.PublishedBy == nil:
			// The system's default: follow the default pack when it changed.
			if p := s.defaultPack(); p.Code != r.SourcePack || p.Version != r.PackVersion {
				r = Ruleset{SourcePack: p.Code, PackVersion: p.Version, Rules: p.Rules, State: PrivacyPublished,
					CreatedAt: now, PublishedAt: &now}
				if err := s.R.Privacy.CreateRuleset(ctx, &r); err != nil {
					return err
				}
			}
		}
		return s.ensureTexts(ctx, r)
	})
}

// renderedText is a text the rules need, rendered from the ruleset's pack. Missing: the pack has no
// template for it, so an admin writes it.
type renderedText struct {
	Kind, Purpose, Locale string
	Body                  string
	Missing               bool
}

func (t renderedText) key() string { return t.Kind + "|" + t.Purpose + "|" + t.Locale }

func docKey(d PrivacyDocument) string { return d.Kind + "|" + d.Purpose + "|" + d.Locale }

// renderTexts renders every text a ruleset needs, in every locale its pack and the site share:
// the policy, the bot's notice, a consent for each purpose the rules ask consent for and an
// attestation for each purpose where people enter others' data.
func (s *PrivacyService) renderTexts(ctx context.Context, r Ruleset) ([]renderedText, error) {
	pack := s.sourcePack(r)
	var out []renderedText
	for _, loc := range s.locales(pack) {
		d, err := s.templateData(ctx, r, loc)
		if err != nil {
			return nil, err
		}
		type want struct {
			kind, purpose, template string
			pt                      *privacy.PurposeText
		}
		wanted := []want{{kind: DocPolicy, template: privacy.TemplatePolicy},
			{kind: DocNotice, purpose: NoticeBotStart, template: privacy.TemplateBotStart}}
		for i, p := range s.Purposes() {
			if r.Rules.For(p.Code, p.Category).NeedsConsent() {
				wanted = append(wanted, want{DocConsent, p.Code, privacy.ConsentTemplate(p.Category), &d.Purposes[i]})
			}
			if p.ThirdParty {
				wanted = append(wanted, want{DocAttestation, p.Code, privacy.TemplateAttestation, &d.Purposes[i]})
			}
		}
		for _, w := range wanted {
			t := renderedText{Kind: w.kind, Purpose: w.purpose, Locale: loc}
			if !pack.HasTemplate(loc, w.template) {
				t.Missing = true
				out = append(out, t)
				continue
			}
			td := d
			if w.pt != nil {
				td.Purpose = *w.pt
			}
			if t.Body, err = pack.Render(loc, w.template, td); err != nil {
				return nil, err
			}
			out = append(out, t)
		}
	}
	return out, nil
}

func (s *PrivacyService) ensureTexts(ctx context.Context, r Ruleset) error {
	follow := r.PublishedBy == nil
	texts, err := s.renderTexts(ctx, r)
	if err != nil {
		return err
	}
	for _, t := range texts {
		cur, err := s.R.Privacy.CurrentDocument(ctx, t.Kind, t.Purpose, t.Locale)
		missing := errors.Is(err, ErrNotFound)
		if err != nil && !missing {
			return err
		}
		if t.Missing || (!missing && !follow) || (!missing && cur.SHA256 == digest(t.Body)) {
			continue
		}
		now := s.Now()
		doc := PrivacyDocument{RulesetID: r.ID, Kind: t.Kind, Purpose: t.Purpose, Locale: t.Locale, Body: t.Body,
			SHA256: digest(t.Body), State: PrivacyPublished, CreatedAt: now, PublishedAt: &now}
		if err := s.R.Privacy.CreateDocument(ctx, &doc); err != nil {
			return err
		}
	}
	return nil
}

// pickLocale returns the locale a text is shown in: the wanted one when the texts exist in it.
func (s *PrivacyService) pickLocale(ctx context.Context, kind, purpose, locale string) (PrivacyDocument, error) {
	tries := []string{locale}
	if s.DefaultLocale != nil {
		tries = append(tries, s.DefaultLocale(ctx))
	}
	tries = append(tries, s.Locales...)
	for _, l := range tries {
		if l == "" {
			continue
		}
		d, err := s.R.Privacy.CurrentDocument(ctx, kind, purpose, l)
		if err == nil || !errors.Is(err, ErrNotFound) {
			return d, err
		}
	}
	return PrivacyDocument{}, fmt.Errorf("privacy %s %q: %w", kind, purpose, ErrNotFound)
}

// Text returns the current text of a kind and purpose in locale (or the nearest locale there is).
func (s *PrivacyService) Text(ctx context.Context, kind, purpose, locale string) (PrivacyDocument, error) {
	return s.pickLocale(ctx, kind, purpose, locale)
}

// valid reports whether a given consent still holds: not expired and not overtaken by a text that
// needs consent again. The rule is the one in force now, so a stricter rule applies to old consents.
func (s *PrivacyService) valid(ctx context.Context, e ConsentEvent, rule privacy.Rule) (bool, error) {
	if e.Action != ConsentGiven {
		return false, nil
	}
	if rule.Expires != "" {
		p, err := privacy.ParsePeriod(rule.Expires)
		if err != nil {
			return false, err
		}
		if !s.Now().Before(p.AddTo(e.At)) {
			return false, nil
		}
	}
	newer, err := s.R.Privacy.NewerVersion(ctx, DocConsent, e.Purpose, e.At, rule.Reconsent != privacy.ReconsentAny)
	return !newer, err
}

// Require returns nil when the user may go on with the purpose: the rules ask no consent for it, or
// the user has a valid one. Otherwise it returns a *ConsentRequiredError with the text to show in
// locale.
func (s *PrivacyService) Require(ctx context.Context, userID int64, purpose, locale string) error {
	rule, _, err := s.Rule(ctx, purpose)
	if err != nil {
		return err
	}
	if !rule.NeedsConsent() {
		return nil
	}
	last, err := s.R.Privacy.LastEvent(ctx, userID, purpose)
	renewal := false
	switch {
	case errors.Is(err, ErrNotFound):
	case err != nil:
		return err
	default:
		ok, err := s.valid(ctx, last, rule)
		if err != nil || ok {
			return err
		}
		renewal = last.Action == ConsentGiven
	}
	doc, err := s.pickLocale(ctx, DocConsent, purpose, locale)
	if err != nil {
		return err
	}
	return &ConsentRequiredError{Purpose: purpose, Document: doc, Rule: rule, Renewal: renewal}
}

// Consented returns the users the purpose's data may be processed for: everyone (all=true) when the
// rules ask no consent for it, else those with a valid consent.
func (s *PrivacyService) Consented(ctx context.Context, purpose string) (users map[int64]bool, all bool, err error) {
	rule, _, err := s.Rule(ctx, purpose)
	if err != nil || !rule.NeedsConsent() {
		return nil, err == nil, err
	}
	events, err := s.R.Privacy.LastEvents(ctx, purpose)
	if err != nil {
		return nil, false, err
	}
	users = map[int64]bool{}
	for _, e := range events {
		ok, err := s.valid(ctx, e, rule)
		if err != nil {
			return nil, false, err
		}
		if ok {
			users[*e.UserID] = true
		}
	}
	return users, false, nil
}

// formOf is the form of consent a channel gives.
func formOf(via string) string {
	switch via {
	case ViaBot:
		return privacy.FormBotButton
	case ViaPaper:
		return privacy.FormPaper
	}
	return privacy.FormCheckbox
}

// GiveInput is one consent being given.
type GiveInput struct {
	// Purpose, when set, is the purpose the caller asks consent for; a text of another is refused.
	Purpose    string
	UserID     *int64
	SubjectRef string // an application not yet a user
	DocumentID int64  // the text the person saw
	Via        string // ViaWeb, ViaBot, ViaPaper
	Evidence   map[string]any
}

// Give records consent to the text in.DocumentID. The text must be the current version of a
// consent for a purpose the rules ask consent for, and the channel a form the rule accepts.
func (s *PrivacyService) Give(ctx context.Context, in GiveInput, a Actor) (ConsentEvent, error) {
	return s.record(ctx, in, DocConsent, ConsentGiven, "", a)
}

// AttestInput is a person confirming they may enter someone else's data.
type AttestInput struct {
	// Purpose, when set, is the purpose the caller asks the attestation for; a text of another is refused.
	Purpose    string
	UserID     int64
	DocumentID int64
	Target     string // what it is about, e.g. "poa:12"
	Via        string
	Evidence   map[string]any
}

// Attest records an attestation to the text in.DocumentID about in.Target.
func (s *PrivacyService) Attest(ctx context.Context, in AttestInput, a Actor) (ConsentEvent, error) {
	return s.record(ctx, GiveInput{Purpose: in.Purpose, UserID: &in.UserID, DocumentID: in.DocumentID, Via: in.Via, Evidence: in.Evidence},
		DocAttestation, ConsentAttested, in.Target, a)
}

func (s *PrivacyService) record(ctx context.Context, in GiveInput, kind, action, target string, a Actor) (ConsentEvent, error) {
	v := validation{}
	if (in.UserID == nil) == (in.SubjectRef == "") {
		v.add("subject", "required")
	}
	if !slices.Contains([]string{ViaWeb, ViaBot, ViaPaper}, in.Via) {
		v.add("via", "invalid")
	}
	if kind == DocAttestation && strings.TrimSpace(target) == "" {
		v.add("target", "required")
	}
	if err := v.err(); err != nil {
		return ConsentEvent{}, err
	}
	var e ConsentEvent
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		doc, err := s.R.Privacy.Document(ctx, in.DocumentID)
		if errors.Is(err, ErrNotFound) || (err == nil && doc.Kind != kind) {
			return &ValidationError{Fields: map[string]string{"document": "invalid"}}
		}
		if err != nil {
			return err
		}
		if in.Purpose != "" && doc.Purpose != in.Purpose {
			return &ValidationError{Fields: map[string]string{"document": "invalid"}}
		}
		if doc.State != PrivacyPublished {
			return &ValidationError{Fields: map[string]string{"document": "outdated"}}
		}
		rule, rs, err := s.Rule(ctx, doc.Purpose)
		if err != nil {
			return err
		}
		if kind == DocConsent {
			if !rule.NeedsConsent() {
				return &ValidationError{Fields: map[string]string{"purpose": "no_consent_needed"}}
			}
			if len(rule.Form) > 0 && !slices.Contains(rule.Form, formOf(in.Via)) {
				return &ValidationError{Fields: map[string]string{"via": "not_allowed"}}
			}
		}
		e = ConsentEvent{UserID: in.UserID, SubjectRef: in.SubjectRef, Purpose: doc.Purpose, Action: action,
			DocumentID: &doc.ID, Rule: rule, RulesetID: rs.ID, Target: target, Via: in.Via, Evidence: in.Evidence, At: s.Now()}
		// A paper consent was recorded by an admin; an attestation in someone's log may be an admin's
		// (uploading papers for them).
		if in.Via == ViaPaper || (kind == DocAttestation && a.UserID != nil && in.UserID != nil && *a.UserID != *in.UserID) {
			e.ByUser = a.UserID
		}
		if err := s.R.Privacy.AddEvent(ctx, &e); err != nil {
			return err
		}
		return s.audit(ctx, a, consentAuditAction(action), e)
	})
	return e, err
}

func (s *PrivacyService) audit(ctx context.Context, a Actor, action string, e ConsentEvent) error {
	target := PrivacyTarget
	if e.UserID != nil {
		target = UserTarget(*e.UserID)
	}
	d := map[string]any{"purpose": e.Purpose, "via": e.Via}
	if e.DocumentID != nil {
		d["document"] = *e.DocumentID
	}
	if e.Target != "" {
		d["target"] = e.Target
	}
	if e.SubjectRef != "" {
		d["subject"] = e.SubjectRef
	}
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: action, Target: target,
		Details: a.AuditDetails(d), IP: a.IP})
}

// Withdraw records that a user withdrew consent for a purpose. The purpose's data is handled once the
// rule's retention passes: at once when there is none (see Sweep). ErrNotFound when there is no
// consent to withdraw.
func (s *PrivacyService) Withdraw(ctx context.Context, userID int64, purpose, via string, a Actor) (ConsentEvent, error) {
	if _, ok := s.Purpose(purpose); !ok {
		return ConsentEvent{}, ErrNotFound
	}
	if !slices.Contains([]string{ViaWeb, ViaBot, ViaPaper}, via) {
		return ConsentEvent{}, &ValidationError{Fields: map[string]string{"via": "invalid"}}
	}
	var e ConsentEvent
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		last, err := s.R.Privacy.LastEvent(ctx, userID, purpose)
		if err != nil {
			return err
		}
		if last.Action != ConsentGiven {
			return ErrNotFound
		}
		rule, rs, err := s.Rule(ctx, purpose)
		if err != nil {
			return err
		}
		e = ConsentEvent{UserID: &userID, Purpose: purpose, Action: ConsentWithdrawn, Rule: rule, RulesetID: rs.ID,
			Via: via, At: s.Now()}
		if via == ViaPaper {
			e.ByUser = a.UserID
		}
		if err := s.R.Privacy.AddEvent(ctx, &e); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActPrivacyConsentWithdrawn, e); err != nil {
			return err
		}
		return s.noticeConsentEnded(ctx, e)
	})
	if err != nil {
		return e, err
	}
	_, err = s.Sweep(ctx)
	return e, err
}

// ConsentState is where a user stands with one purpose that asks for consent.
type ConsentState struct {
	Purpose Purpose
	Rule    privacy.Rule
	// Given: a valid consent holds now. Last is the latest event, nil when there was none.
	Given bool
	Last  *ConsentEvent
	// Renewal: they agreed, but the text changed or the consent expired.
	Renewal bool
}

// State returns where a user stands with every purpose the rules ask consent for.
func (s *PrivacyService) State(ctx context.Context, userID int64) ([]ConsentState, error) {
	r, err := s.Ruleset(ctx)
	if err != nil {
		return nil, err
	}
	var out []ConsentState
	for _, p := range s.Purposes() {
		rule := r.Rules.For(p.Code, p.Category)
		if !rule.NeedsConsent() {
			continue
		}
		st := ConsentState{Purpose: p, Rule: rule}
		last, err := s.R.Privacy.LastEvent(ctx, userID, p.Code)
		switch {
		case errors.Is(err, ErrNotFound):
		case err != nil:
			return nil, err
		default:
			st.Last = &last
			if st.Given, err = s.valid(ctx, last, rule); err != nil {
				return nil, err
			}
			st.Renewal = !st.Given && last.Action == ConsentGiven
		}
		out = append(out, st)
	}
	return out, nil
}

// History returns a user's consent log, oldest first.
func (s *PrivacyService) History(ctx context.Context, userID int64) ([]ConsentEvent, error) {
	return s.R.Privacy.Events(ctx, userID)
}

// PolicyURL is the public address of the personal data policy.
func (s *PrivacyService) PolicyURL() string { return strings.TrimRight(s.PublicURL, "/") + PolicyPath }

var (
	mdLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	mdStrong = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdHead   = regexp.MustCompile(`(?m)^#{1,6}\s+`)
)

// PlainText turns a consent text's Markdown into plain text for a messenger: links become
// "text: url", emphasis and heading marks go.
func PlainText(md string) string {
	s := mdLink.ReplaceAllStringFunc(md, func(m string) string {
		p := mdLink.FindStringSubmatch(m)
		if p[1] == p[2] {
			return p[2]
		}
		return p[1] + " (" + p[2] + ")"
	})
	s = mdStrong.ReplaceAllString(s, "$1")
	s = mdHead.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

// BotNotice is what the bot says before it asks for a phone number: the notice text, plain.
func (s *PrivacyService) BotNotice(ctx context.Context, locale string) string {
	d, err := s.pickLocale(ctx, DocNotice, NoticeBotStart, locale)
	if err != nil {
		return ""
	}
	return PlainText(d.Body)
}

// privacyButtonPrefix starts the data of the bot's consent buttons: "prv:g:<document id>".
const privacyButtonPrefix = "prv:"

func (s *PrivacyService) userLocale(ctx context.Context, u User) string {
	if u.Locale != "" {
		return u.Locale
	}
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return ""
}

// consentMessage is the bot message asking for consent to doc.
func (s *PrivacyService) consentMessage(doc PrivacyDocument, locale string) OutMessage {
	return OutMessage{Text: PlainText(doc.Body), Keyboard: [][]LinkButton{
		{{Text: s.t(locale, "privacy.bot.agree"), Data: privacyButtonPrefix + "g:" + strconv.FormatInt(doc.ID, 10)}},
		{{Text: s.t(locale, "privacy.bot.policy"), URL: s.PolicyURL()}},
	}}
}

// AskInBot sends a user the consent text of a purpose with an "I agree" button, when the rules ask
// for consent and the user has no valid one. It reports whether a message was queued.
func (s *PrivacyService) AskInBot(ctx context.Context, userID int64, purpose string) (bool, error) {
	if s.Notifier == nil {
		return false, nil
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return false, err
	}
	loc := s.userLocale(ctx, u)
	err = s.Require(ctx, userID, purpose, loc)
	var cr *ConsentRequiredError
	if !errors.As(err, &cr) {
		return false, err
	}
	m := s.consentMessage(cr.Document, loc)
	if cr.Renewal {
		m.Text = s.t(loc, "privacy.bot.renewal") + "\n\n" + m.Text
	}
	return s.Notifier.SendToUser(ctx, userID, m, "privacy:"+purpose)
}

// OnButton records consent given with the bot's "I agree" button. The message then shows the text
// with a note that consent is saved.
func (s *PrivacyService) OnButton(ctx context.Context, messenger, fromExternalID, _ string, data string) (ButtonReply, error) {
	if purpose, ok := strings.CutPrefix(data, privacyButtonPrefix+"a:"); ok {
		return s.askButton(ctx, messenger, fromExternalID, purpose)
	}
	rest, ok := strings.CutPrefix(data, privacyButtonPrefix+"g:")
	docID, err := strconv.ParseInt(rest, 10, 64)
	if !ok || err != nil {
		return ButtonReply{}, ErrNotFound
	}
	loc := ""
	if s.DefaultLocale != nil {
		loc = s.DefaultLocale(ctx)
	}
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return ButtonReply{Keep: true, Toast: s.t(loc, "privacy.bot.noAccount")}, nil
	} else if err != nil {
		return ButtonReply{}, err
	}
	u, err := s.R.Users.Get(ctx, ch.UserID)
	if err != nil {
		return ButtonReply{}, err
	}
	loc = s.userLocale(ctx, u)
	doc, err := s.R.Privacy.Document(ctx, docID)
	if err != nil {
		return ButtonReply{}, err
	}
	actor := Actor{UserID: &u.ID}
	_, err = s.Give(ctx, GiveInput{UserID: &u.ID, DocumentID: docID, Via: ViaBot,
		Evidence: map[string]any{"messenger": messenger, "account": fromExternalID}}, actor)
	var ve *ValidationError
	switch {
	case errors.As(err, &ve) && ve.Fields["document"] == "outdated":
		// The text changed after it was sent: show the current one under the same message.
		cur, err := s.pickLocale(ctx, DocConsent, doc.Purpose, loc)
		if err != nil {
			return ButtonReply{}, err
		}
		m := s.consentMessage(cur, loc)
		return ButtonReply{Toast: s.t(loc, "privacy.bot.outdated"), Text: m.Text, Keyboard: m.Keyboard}, nil
	case errors.As(err, &ve):
		return ButtonReply{Keep: true, Toast: s.t(loc, "privacy.bot.notNeeded")}, nil
	case err != nil:
		return ButtonReply{}, err
	}
	return ButtonReply{Toast: s.t(loc, "privacy.bot.given"),
		Text: PlainText(doc.Body) + "\n\n" + s.t(loc, "privacy.bot.givenNote"), Keyboard: [][]LinkButton{}}, nil
}

// MyPrivacyPath is the cabinet page of a person's data and consents.
const MyPrivacyPath = "/my/privacy"

// botUser maps a messenger account to its user; ErrNotFound for a stranger.
func (s *PrivacyService) botUser(ctx context.Context, messenger, externalID string) (User, error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalID)
	if err != nil {
		return User{}, err
	}
	return s.R.Users.Get(ctx, ch.UserID)
}

// OnCommand answers /privacy: where the person stands with each purpose that asks consent, a button
// to agree to each missing one, and links to the cabinet page and the policy.
func (s *PrivacyService) OnCommand(ctx context.Context, messenger, fromExternalID, _ string) (bool, error) {
	if s.Notifier == nil {
		return false, nil
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	loc := s.userLocale(ctx, u)
	st, err := s.State(ctx, u.ID)
	if err != nil {
		return false, err
	}
	lines := []string{s.t(loc, "privacy.bot.listTitle")}
	m := OutMessage{}
	for _, c := range st {
		mark, key := "✅", "privacy.bot.stateGiven"
		switch {
		case c.Given:
		case c.Renewal:
			mark, key = "🔄", "privacy.bot.stateRenewal"
		case c.Last != nil && c.Last.Action == ConsentWithdrawn:
			mark, key = "⛔", "privacy.bot.stateWithdrawn"
		default:
			mark, key = "▫️", "privacy.bot.stateNone"
		}
		title := s.t(loc, c.Purpose.TitleKey)
		lines = append(lines, mark+" "+title+" — "+s.t(loc, key))
		if !c.Given {
			m.Keyboard = append(m.Keyboard, []LinkButton{{Text: s.t(loc, "privacy.bot.agreeTo") + " " + title,
				Data: privacyButtonPrefix + "a:" + c.Purpose.Code}})
		}
	}
	if len(st) == 0 {
		lines = append(lines, s.t(loc, "privacy.bot.noneAsked"))
	}
	m.Text = strings.Join(lines, "\n")
	m.Keyboard = append(m.Keyboard,
		[]LinkButton{{Text: s.t(loc, "privacy.bot.manage"), URL: strings.TrimRight(s.PublicURL, "/") + MyPrivacyPath}},
		[]LinkButton{{Text: s.t(loc, "privacy.bot.policy"), URL: s.PolicyURL()}})
	_, err = s.Notifier.SendToUser(ctx, u.ID, m, "privacy-list")
	return err == nil, err
}

// InMenuFor reports that /privacy is in everyone's menu while the bot can answer it.
func (s *PrivacyService) InMenuFor(context.Context, User) bool { return s.Notifier != nil }

// askButton shows the consent text of a purpose with "I agree" under the /privacy list.
func (s *PrivacyService) askButton(ctx context.Context, messenger, fromExternalID, purpose string) (ButtonReply, error) {
	loc := ""
	if s.DefaultLocale != nil {
		loc = s.DefaultLocale(ctx)
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return ButtonReply{Keep: true, Toast: s.t(loc, "privacy.bot.noAccount")}, nil
	} else if err != nil {
		return ButtonReply{}, err
	}
	loc = s.userLocale(ctx, u)
	err = s.Require(ctx, u.ID, purpose, loc)
	var cr *ConsentRequiredError
	switch {
	case errors.As(err, &cr):
		m := s.consentMessage(cr.Document, loc)
		return ButtonReply{Text: m.Text, Keyboard: m.Keyboard}, nil
	case err == nil, errors.Is(err, ErrNotFound):
		return ButtonReply{Keep: true, Toast: s.t(loc, "privacy.bot.notNeeded")}, nil
	}
	return ButtonReply{}, err
}
