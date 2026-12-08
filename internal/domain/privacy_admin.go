package domain

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/igorrius/homelander-bot/internal/privacy"
)

// PrivacyPurposeView is a purpose as the admin sees it: its rule in force and in the draft.
type PrivacyPurposeView struct {
	Purpose   Purpose
	Title     string
	Rule      privacy.Rule
	DraftRule *privacy.Rule
}

// PrivacyText is one text the rules need in one locale: the version in force and the draft's.
type PrivacyText struct {
	Kind, Purpose, Locale string
	Current               *PrivacyDocument
	Draft                 *PrivacyDocument
}

// PrivacyAdminView is everything the admin's personal data section shows.
type PrivacyAdminView struct {
	Ruleset Ruleset
	// Configured: an admin published the rules; until then the default pack applies.
	Configured bool
	Draft      *Ruleset
	Purposes   []PrivacyPurposeView
	// Texts are the texts the draft needs (the rules in force when there is no draft).
	Texts []PrivacyText
}

// Admin returns the admin's view of the rules, the draft and the texts, titles in locale.
func (s *PrivacyService) Admin(ctx context.Context, locale string) (PrivacyAdminView, error) {
	var v PrivacyAdminView
	r, err := s.Ruleset(ctx)
	if err != nil {
		return v, err
	}
	v.Ruleset, v.Configured = r, r.PublishedBy != nil
	need := r
	draft, err := s.R.Privacy.DraftRuleset(ctx)
	switch {
	case errors.Is(err, ErrNotFound):
	case err != nil:
		return v, err
	default:
		v.Draft, need = &draft, draft
	}
	for _, p := range s.Purposes() {
		pv := PrivacyPurposeView{Purpose: p, Title: s.t(locale, p.TitleKey), Rule: r.Rules.For(p.Code, p.Category)}
		if v.Draft != nil {
			dr := draft.Rules.For(p.Code, p.Category)
			pv.DraftRule = &dr
		}
		v.Purposes = append(v.Purposes, pv)
	}
	current, err := s.R.Privacy.Documents(ctx, PrivacyPublished)
	if err != nil {
		return v, err
	}
	drafts, err := s.R.Privacy.Documents(ctx, PrivacyDraft)
	if err != nil {
		return v, err
	}
	byKey := func(ds []PrivacyDocument) map[string]*PrivacyDocument {
		m := map[string]*PrivacyDocument{}
		for i := range ds {
			m[docKey(ds[i])] = &ds[i]
		}
		return m
	}
	cur, dr := byKey(current), byKey(drafts)
	texts, err := s.renderTexts(ctx, need)
	if err != nil {
		return v, err
	}
	for _, t := range texts {
		if !s.inUse(t.Locale) {
			continue
		}
		v.Texts = append(v.Texts, PrivacyText{Kind: t.Kind, Purpose: t.Purpose, Locale: t.Locale, Current: cur[t.key()],
			Draft: dr[t.key()]})
	}
	return v, nil
}

func (s *PrivacyService) auditPrivacy(ctx context.Context, a Actor, action string, d map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: action, Target: PrivacyTarget,
		Details: a.AuditDetails(d), IP: a.IP})
}

// newDraft replaces any draft with one of r's pack, controller and rules, and fills its texts.
// reset renders every text from the pack; otherwise texts written by hand are kept.
func (s *PrivacyService) newDraft(ctx context.Context, r Ruleset, a Actor, reset bool) (Ruleset, error) {
	if err := s.R.Privacy.DeleteDraft(ctx); err != nil {
		return Ruleset{}, err
	}
	d := Ruleset{SourcePack: r.SourcePack, PackVersion: r.PackVersion, Controller: r.Controller, Rules: r.Rules,
		State: PrivacyDraft, CreatedBy: a.UserID, CreatedAt: s.Now()}
	if err := s.R.Privacy.CreateRuleset(ctx, &d); err != nil {
		return Ruleset{}, err
	}
	return d, s.syncDraftTexts(ctx, d, reset)
}

// draft returns the draft, starting one from the rules in force when there is none.
func (s *PrivacyService) draft(ctx context.Context, a Actor) (Ruleset, error) {
	d, err := s.R.Privacy.DraftRuleset(ctx)
	if !errors.Is(err, ErrNotFound) {
		return d, err
	}
	r, err := s.Ruleset(ctx)
	if err != nil {
		return Ruleset{}, err
	}
	return s.newDraft(ctx, r, a, false)
}

// syncDraftTexts makes the draft's texts the ones its rules need: texts rendered from the pack follow
// the draft's controller and rules, texts written by hand stay (unless reset), and texts no longer
// needed go.
func (s *PrivacyService) syncDraftTexts(ctx context.Context, d Ruleset, reset bool) error {
	texts, err := s.renderTexts(ctx, d)
	if err != nil {
		return err
	}
	current, err := s.R.Privacy.Documents(ctx, PrivacyPublished)
	if err != nil {
		return err
	}
	drafts, err := s.R.Privacy.Documents(ctx, PrivacyDraft)
	if err != nil {
		return err
	}
	cur, dr := map[string]PrivacyDocument{}, map[string]PrivacyDocument{}
	for _, c := range current {
		cur[docKey(c)] = c
	}
	for _, c := range drafts {
		dr[docKey(c)] = c
	}
	for _, t := range texts {
		body, by := t.Body, (*int64)(nil)
		c, hasCur := cur[t.key()]
		if hasCur && (t.Missing || (!reset && c.CreatedBy != nil)) {
			body, by = c.Body, c.CreatedBy
		}
		old, ok := dr[t.key()]
		delete(dr, t.key())
		if ok {
			if old.CreatedBy != nil && !reset {
				continue
			}
			old.Body, old.SHA256, old.CreatedBy = body, digest(body), by
			if err := s.R.Privacy.UpdateDraftDocument(ctx, old); err != nil {
				return err
			}
			continue
		}
		doc := PrivacyDocument{RulesetID: d.ID, Kind: t.Kind, Purpose: t.Purpose, Locale: t.Locale, Body: body,
			SHA256: digest(body), State: PrivacyDraft, CreatedBy: by, CreatedAt: s.Now()}
		if err := s.R.Privacy.CreateDocument(ctx, &doc); err != nil {
			return err
		}
	}
	for _, gone := range dr {
		if err := s.R.Privacy.DeleteDraftDocument(ctx, gone.ID); err != nil {
			return err
		}
	}
	return nil
}

// Fill starts a draft from a pack: its rules and texts, the controller details kept. Nothing
// applies until the draft is published.
func (s *PrivacyService) Fill(ctx context.Context, pack string, a Actor) error {
	p, ok := s.Packs.Get(pack)
	if !ok {
		return &ValidationError{Fields: map[string]string{"pack": "invalid"}}
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		base, err := s.R.Privacy.DraftRuleset(ctx)
		if errors.Is(err, ErrNotFound) {
			base, err = s.Ruleset(ctx)
		}
		if err != nil {
			return err
		}
		r := Ruleset{SourcePack: p.Code, PackVersion: p.Version, Controller: base.Controller, Rules: p.Rules}
		if _, err := s.newDraft(ctx, r, a, true); err != nil {
			return err
		}
		return s.auditPrivacy(ctx, a, ActPrivacyDraftFilled, map[string]any{"pack": p.Code, "packVersion": p.Version})
	})
}

// PrivacyDraftInput is the controller details and rules an admin saves to the draft.
type PrivacyDraftInput struct {
	Controller privacy.Controller
	Rules      privacy.Rules
}

// SaveDraft saves the controller details and rules to the draft (starting one when there is none)
// and brings its texts in line.
func (s *PrivacyService) SaveDraft(ctx context.Context, in PrivacyDraftInput, a Actor) error {
	c := &in.Controller
	for _, f := range []*string{&c.Kind, &c.Name, &c.Code, &c.Address, &c.Contact, &c.Responsible} {
		*f = strings.TrimSpace(*f)
	}
	if !privacy.ValidControllerKind(c.Kind) {
		return &ValidationError{Fields: map[string]string{"kind": "invalid"}}
	}
	if c.Kind == privacy.ControllerPerson {
		c.Code = "" // a registration number belongs to a legal person
	}
	var ps []privacy.Processor
	for _, p := range c.Processors {
		p.Name, p.Purpose, p.Country = strings.TrimSpace(p.Name), strings.TrimSpace(p.Purpose), strings.TrimSpace(p.Country)
		if p.Name != "" {
			ps = append(ps, p)
		}
	}
	c.Processors = ps
	if err := in.Rules.Validate(); err != nil {
		return &ValidationError{Fields: map[string]string{"rules": "invalid"}}
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		d, err := s.draft(ctx, a)
		if err != nil {
			return err
		}
		d.Controller, d.Rules = in.Controller, in.Rules
		if err := s.R.Privacy.UpdateDraftRuleset(ctx, d); err != nil {
			return err
		}
		if err := s.syncDraftTexts(ctx, d, false); err != nil {
			return err
		}
		return s.auditPrivacy(ctx, a, ActPrivacyDraftSaved, nil)
	})
}

// SaveDraftText writes one of the draft's texts by hand. An empty body puts back the text rendered
// from the pack.
func (s *PrivacyService) SaveDraftText(ctx context.Context, kind, purpose, locale, body string, a Actor) error {
	body = strings.TrimSpace(body)
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		d, err := s.draft(ctx, a)
		if err != nil {
			return err
		}
		drafts, err := s.R.Privacy.Documents(ctx, PrivacyDraft)
		if err != nil {
			return err
		}
		key := kind + "|" + purpose + "|" + locale
		for _, doc := range drafts {
			if docKey(doc) != key {
				continue
			}
			if body == "" {
				doc.Body, doc.CreatedBy = "", nil
				texts, err := s.renderTexts(ctx, d)
				if err != nil {
					return err
				}
				for _, t := range texts {
					if t.key() == key {
						doc.Body = t.Body
					}
				}
			} else {
				doc.Body, doc.CreatedBy = body+"\n", a.UserID
			}
			doc.SHA256 = digest(doc.Body)
			if err := s.R.Privacy.UpdateDraftDocument(ctx, doc); err != nil {
				return err
			}
			return s.auditPrivacy(ctx, a, ActPrivacyDraftText, map[string]any{"kind": kind, "purpose": purpose, "locale": locale})
		}
		return ErrNotFound
	})
}

// PublishDraft puts the draft in force. Texts that changed get new versions; material makes people
// who agreed to an earlier consent text agree again (when the rule asks only on material changes); the bot
// then sends each of them the new text with an "I agree" button.
func (s *PrivacyService) PublishDraft(ctx context.Context, material bool, a Actor) (Ruleset, error) {
	var out Ruleset
	consentChanged := false
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		d, err := s.R.Privacy.DraftRuleset(ctx)
		if err != nil {
			return err
		}
		v := validation{}
		if d.Controller.Kind == "" {
			v.add("kind", "required")
		}
		if d.Controller.Name == "" {
			v.add("name", "required")
		}
		if d.Controller.Contact == "" {
			v.add("contact", "required")
		}
		drafts, err := s.R.Privacy.Documents(ctx, PrivacyDraft)
		if err != nil {
			return err
		}
		for _, doc := range drafts {
			if strings.TrimSpace(doc.Body) == "" && s.inUse(doc.Locale) {
				v.add("texts", "missing")
			}
		}
		if err := v.err(); err != nil {
			return err
		}
		now := s.Now()
		changed := 0
		for _, doc := range drafts {
			cur, err := s.R.Privacy.CurrentDocument(ctx, doc.Kind, doc.Purpose, doc.Locale)
			if err == nil && cur.SHA256 == doc.SHA256 {
				if err := s.R.Privacy.DeleteDraftDocument(ctx, doc.ID); err != nil {
					return err
				}
				continue
			}
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			changed++
			consentChanged = consentChanged || doc.Kind == DocConsent
			if err := s.R.Privacy.PublishDocument(ctx, doc.ID, material && doc.Kind == DocConsent, now); err != nil {
				return err
			}
		}
		if err := s.R.Privacy.PublishRuleset(ctx, d.ID, a.UserID, now); err != nil {
			return err
		}
		if out, err = s.R.Privacy.PublishedRuleset(ctx); err != nil {
			return err
		}
		return s.auditPrivacy(ctx, a, ActPrivacyRulesPublished, map[string]any{"version": out.Version,
			"pack": out.SourcePack, "texts": changed, "material": material})
	})
	if err != nil || !consentChanged {
		return out, err
	}
	// The edition is in force whatever the bot manages: a failed send only leaves the Overview's button to retry.
	_, _ = s.remindRenewals(ctx, a, true)
	return out, nil
}

// DiscardDraft deletes the draft and its texts.
func (s *PrivacyService) DiscardDraft(ctx context.Context, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.R.Privacy.DraftRuleset(ctx); err != nil {
			return err
		}
		if err := s.R.Privacy.DeleteDraft(ctx); err != nil {
			return err
		}
		return s.auditPrivacy(ctx, a, ActPrivacyDraftDiscarded, nil)
	})
}

// inUse says whether the community uses a language. Texts in a language
// turned off are kept up to date but not shown to admins, and an empty one
// does not hold back publishing.
func (s *PrivacyService) inUse(locale string) bool {
	e, ok := s.I18n.(interface{ Enabled() []string })
	return !ok || slices.Contains(e.Enabled(), locale)
}
