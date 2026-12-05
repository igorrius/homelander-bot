package domain

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// RuleNumber is how a rule is named in a command and cited: an item number
// readers see, such as 3 or 3.1.
var RuleNumber = regexp.MustCompile(`^\d+(\.\d+)*$`)

// RuleNumbers is one or more rule numbers in a command: "2.2" or "2.2,4.1".
var RuleNumbers = regexp.MustCompile(`^\d+(\.\d+)*(,\d+(\.\d+)*)*$`)

// MaxCitedRules is how many items of the rules one penalty may cite.
const MaxCitedRules = 10

// SplitAnchors reads a stored or typed list of item numbers ("2.2,4.1",
// "2.2, 4.1"); empty parts are dropped.
func SplitAnchors(s string) []string {
	var out []string
	for _, a := range strings.Split(s, ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}

// RuleAnchors are the item numbers a penalty cites, in page order.
func (p Penalty) RuleAnchors() []string { return SplitAnchors(p.RulesAnchor) }

// RuleNumbers is how the cited numbers are shown: "2.2, 4.1".
func (p Penalty) RuleNumbers() string { return strings.Join(p.RuleAnchors(), ", ") }

// Citable reports whether an anchor of a rules page may be cited: a
// numbered item or a numbered heading, not a heading slug.
func Citable(a pagemd.Anchor) bool {
	return (a.Kind == "item" || a.Kind == "heading") && RuleNumber.MatchString(a.ID)
}

// RulePage is a rules page offered for citation in some of the asked chats.
type RulePage struct {
	PageID  int64
	Edition int
	Title   string
	ChatIDs []int64         // which of the asked chats it serves
	Items   []pagemd.Anchor // citable anchors only, in page order
}

// citableItems are the anchors a penalty may cite. A number readers see in
// more than one place (lists under unnumbered headings each start at 1) is
// left out: it could not say which item is meant.
func citableItems(r pagemd.Result) []pagemd.Anchor {
	twice := map[string]bool{}
	for _, w := range r.Warnings {
		if w.Code == "duplicate_anchor" {
			twice[w.Anchor] = true
		}
	}
	out := []pagemd.Anchor{}
	for _, a := range r.Outline {
		if Citable(a) && !twice[a.ID] {
			out = append(out, a)
		}
	}
	return out
}

// RuleIn finds rule numbers (one, or several comma-separated) in the live
// rules of a chat or forum topic. ErrNotFound when the chat has no rules page
// (or pages are off); a validation error on "rule" ("unknown") when a number
// is not there.
func (s *PenaltyService) RuleIn(ctx context.Context, chatID int64, topicID *int64, number string) (PageRef, error) {
	if s.Pages == nil {
		return PageRef{}, ErrNotFound
	}
	p, ok, err := s.Pages.RulesFor(ctx, chatID, topicID)
	if err != nil {
		return PageRef{}, err
	} else if !ok {
		return PageRef{}, ErrNotFound
	}
	ed, _, outline, err := s.Pages.LiveOutline(ctx, p.ID)
	if err != nil {
		return PageRef{}, err
	}
	norm, ok := normalizeAnchors(citableItems(outline), SplitAnchors(number))
	if !ok {
		return PageRef{}, &ValidationError{Fields: map[string]string{"rule": "unknown"}}
	}
	return PageRef{PageID: p.ID, Edition: ed, Anchor: norm}, nil
}

// normalizeAnchors checks that every wanted number is a citable item and
// returns them once each, in page order, comma-separated.
func normalizeAnchors(items []pagemd.Anchor, want []string) (string, bool) {
	if len(want) == 0 || len(want) > MaxCitedRules {
		return "", false
	}
	for _, w := range want {
		if !slices.ContainsFunc(items, func(a pagemd.Anchor) bool { return a.ID == w }) {
			return "", false
		}
	}
	var out []string
	for _, a := range items {
		if slices.Contains(want, a.ID) {
			out = append(out, a.ID)
		}
	}
	return strings.Join(out, ","), true
}

// RulePages returns the rules pages of the given chats with their citable
// items, in the order the chats first name them. With no chats it returns
// the community's default rules page (ChatIDs empty), so the panel can offer
// its items before any chat is chosen.
func (s *PenaltyService) RulePages(ctx context.Context, chatIDs []int64) ([]RulePage, error) {
	if s.Pages == nil {
		return nil, nil
	}
	var out []RulePage
	if len(chatIDs) == 0 {
		// No chat has id 0, so only the default page can answer.
		p, ok, err := s.Pages.RulesFor(ctx, 0, nil)
		if err != nil || !ok {
			return nil, err
		}
		ed, title, outline, err := s.Pages.LiveOutline(ctx, p.ID)
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		return []RulePage{{PageID: p.ID, Edition: ed, Title: title, ChatIDs: []int64{}, Items: citableItems(outline)}}, nil
	}
	for _, chatID := range chatIDs {
		pages, err := s.Pages.ChatRulePages(ctx, chatID)
		if err != nil {
			return nil, err
		}
		for _, p := range pages {
			if i := slices.IndexFunc(out, func(r RulePage) bool { return r.PageID == p.ID }); i >= 0 {
				if !slices.Contains(out[i].ChatIDs, chatID) {
					out[i].ChatIDs = append(out[i].ChatIDs, chatID)
				}
				continue
			}
			ed, title, outline, err := s.Pages.LiveOutline(ctx, p.ID)
			if errors.Is(err, ErrNotFound) {
				continue
			} else if err != nil {
				return nil, err
			}
			out = append(out, RulePage{PageID: p.ID, Edition: ed, Title: title, ChatIDs: []int64{chatID}, Items: citableItems(outline)})
		}
	}
	return out, nil
}

// checkRule tells whether a citation names only citable items of the live
// edition of a rules page of one of the chats; norm is its anchors once
// each, in page order.
func (s *PenaltyService) checkRule(ctx context.Context, ref PageRef, chatIDs []int64) (norm string, ok bool, err error) {
	pages, err := s.RulePages(ctx, chatIDs)
	if err != nil {
		return "", false, err
	}
	for _, p := range pages {
		if p.PageID == ref.PageID && p.Edition == ref.Edition {
			norm, ok = normalizeAnchors(p.Items, SplitAnchors(ref.Anchor))
			return norm, ok, nil
		}
	}
	return "", false, nil
}

// CitedItem is one cited item of the rules as it reads in the cited edition.
type CitedItem struct {
	Anchor, Text, URL string
}

// Citation is a penalty's resolved citation: the page and edition (the
// ResolvedRef of its first item) and every cited item.
type Citation struct {
	ResolvedRef
	Items []CitedItem
}

// Cite resolves a penalty's citation for showing; nil when it has none or
// the page no longer exists at all.
func (s *PenaltyService) Cite(ctx context.Context, p Penalty) (*Citation, error) {
	return cite(ctx, s.Pages, p)
}

func cite(ctx context.Context, pages *SimplePageService, p Penalty) (*Citation, error) {
	if p.RulesPageID == nil || p.RulesEdition == nil || pages == nil {
		return nil, nil
	}
	anchors := p.RuleAnchors()
	if len(anchors) == 0 {
		anchors = []string{""} // the whole page
	}
	var out *Citation
	for _, a := range anchors {
		r, err := pages.Resolve(ctx, PageRef{PageID: *p.RulesPageID, Edition: *p.RulesEdition, Anchor: a})
		var ve *ValidationError
		if errors.As(err, &ve) {
			continue // an item the edition does not have
		}
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = &Citation{ResolvedRef: r}
		}
		if a != "" {
			out.Items = append(out.Items, CitedItem{Anchor: a, Text: r.AnchorText, URL: r.URL})
		}
	}
	return out, nil
}

// RuleLine is the citation as the bot writes it: each item number with its
// text, one per line (withText), or the numbers alone, then the link, which
// is left out for a page only admins may read. "" when the penalty cites
// nothing.
func (s *PenaltyService) RuleLine(ctx context.Context, loc string, p Penalty, withText bool) (string, error) {
	return ruleLine(ctx, s.Pages, s.I18n, loc, p, withText)
}

func ruleLine(ctx context.Context, pages *SimplePageService, tr Translator, loc string, p Penalty, withText bool) (string, error) {
	r, err := cite(ctx, pages, p)
	if err != nil || r == nil {
		return "", err
	}
	var line string
	if withText && len(r.Items) > 0 {
		lines := make([]string, 0, len(r.Items))
		for _, it := range r.Items {
			// A numbered heading's text starts with its own number.
			text := strings.TrimSpace(strings.TrimPrefix(it.Text, it.Anchor+"."))
			lines = append(lines, tr.T(loc, "bot.penalty.rule.full", map[string]any{"Number": it.Anchor, "Text": text}, nil))
		}
		line = strings.Join(lines, "\n")
	} else {
		line = tr.T(loc, "bot.penalty.rule.short", map[string]any{"Number": p.RuleNumbers()}, nil)
	}
	if r.Visibility != VisAdmins && r.URL != "" {
		line += "\n" + r.URL
	}
	return line, nil
}
