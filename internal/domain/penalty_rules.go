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

// RuleIn finds a rule number in the live rules of a chat or forum topic.
// ErrNotFound when the chat has no rules page (or pages are off); a
// validation error on "rule" ("unknown") when the number is not there.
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
	if !slices.ContainsFunc(citableItems(outline), func(a pagemd.Anchor) bool { return a.ID == number }) {
		return PageRef{}, &ValidationError{Fields: map[string]string{"rule": "unknown"}}
	}
	return PageRef{PageID: p.ID, Edition: ed, Anchor: number}, nil
}

// RulePages returns the rules pages of the given chats with their citable
// items, in the order the chats first name them.
func (s *PenaltyService) RulePages(ctx context.Context, chatIDs []int64) ([]RulePage, error) {
	if s.Pages == nil {
		return nil, nil
	}
	var out []RulePage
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

// checkRule tells whether a citation names a citable item of the live
// edition of a rules page of one of the chats.
func (s *PenaltyService) checkRule(ctx context.Context, ref PageRef, chatIDs []int64) (bool, error) {
	pages, err := s.RulePages(ctx, chatIDs)
	if err != nil {
		return false, err
	}
	for _, p := range pages {
		if p.PageID == ref.PageID && p.Edition == ref.Edition {
			return slices.ContainsFunc(p.Items, func(a pagemd.Anchor) bool { return a.ID == ref.Anchor }), nil
		}
	}
	return false, nil
}

// Cite resolves a penalty's citation for showing; nil when it has none or
// the page no longer exists at all.
func (s *PenaltyService) Cite(ctx context.Context, p Penalty) (*ResolvedRef, error) {
	return cite(ctx, s.Pages, p)
}

func cite(ctx context.Context, pages *SimplePageService, p Penalty) (*ResolvedRef, error) {
	if p.RulesPageID == nil || p.RulesEdition == nil || pages == nil {
		return nil, nil
	}
	r, err := pages.Resolve(ctx, PageRef{PageID: *p.RulesPageID, Edition: *p.RulesEdition, Anchor: p.RulesAnchor})
	var ve *ValidationError
	if errors.Is(err, ErrNotFound) || errors.As(err, &ve) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// RuleLine is the citation as the bot writes it: the item number with its
// text (withText) or alone, then the link, which is left out for a page only
// admins may read. "" when the penalty cites nothing.
func (s *PenaltyService) RuleLine(ctx context.Context, loc string, p Penalty, withText bool) (string, error) {
	return ruleLine(ctx, s.Pages, s.I18n, loc, p, withText)
}

func ruleLine(ctx context.Context, pages *SimplePageService, tr Translator, loc string, p Penalty, withText bool) (string, error) {
	r, err := cite(ctx, pages, p)
	if err != nil || r == nil {
		return "", err
	}
	data := map[string]any{"Number": p.RulesAnchor}
	key := "bot.penalty.rule.short"
	if withText {
		// A numbered heading's text starts with its own number.
		data["Text"], key = strings.TrimSpace(strings.TrimPrefix(r.AnchorText, p.RulesAnchor+".")), "bot.penalty.rule.full"
	}
	line := tr.T(loc, key, data, nil)
	if r.Visibility != VisAdmins && r.URL != "" {
		line += "\n" + r.URL
	}
	return line, nil
}
