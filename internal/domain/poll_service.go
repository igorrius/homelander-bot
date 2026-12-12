package domain

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/privacy"
)

// The polls module.
const (
	PollsCode          = "polls"
	PollsListKey       = "polls.list" // the module's data item: the latest polls for the site
	PollsListRows      = 20
	maxPollQuestion    = 300
	maxPollDescription = 2000
	maxPollOption      = 100
	maxPollOptions     = 10
	maxPollReason      = 500
	maxPollDuration    = 90 * 24 * time.Hour
)

// PollsOwner is the data owner of the polls module's items.
var PollsOwner = ModuleOwner(PollsCode)

// The keys of the standard options, translated as polls.option.<key>.
var standardOptions = []string{"for", "against"}

var pollsColumns = []DataColumn{
	{Name: "id", Label: "ID", Type: DataNumber},
	{Name: "question", Label: "Question", Type: DataText},
	{Name: "state", Label: "State", Type: DataText},
	{Name: "ends_at", Label: "Ends at", Type: DataText},
	{Name: "closed_at", Label: "Closed at", Type: DataText},
	{Name: "count_mode", Label: "One vote is", Type: DataText},
	{Name: "voted", Label: "Voted", Type: DataNumber},
	{Name: "eligible", Label: "May vote", Type: DataNumber},
	{Name: "results", Label: "Results", Type: DataText},
}

const pollsListDescription = "The latest polls with their turnout and, once allowed, results. Kept by the polls module."

// PollInput is a poll's settings; nil fields stay as they are.
type PollInput struct {
	Question, Description *string
	Standard              *bool
	Options               *[]string
	Multiple              *bool
	MaxChoices            *int
	HouseIDs, StatusIDs   *[]int64
	EntranceIDs           *[]int64
	LabelIDs              *[]int64
	PremiseTypes          *[]PremiseType
	Count                 *CountMode
	EndsAt                *time.Time
	LiveResults, OpenVote *bool
	ShowOnSite            *bool
	RuleOption            *int // -1 clears the rule
	RulePercent           *int
	RuleBase              *RuleBase
}

// PollService runs polls: admins set them up, eligible residents vote in the
// bot or the cabinet, the chats see turnout and results.
type PollService struct {
	R             Repos
	Now           Clock
	Modules       *ModuleService
	Data          *DataService
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	PublicURL     string
	// BotURL is the bot's t.me address, for the Vote button of an announcement.
	BotURL func() string
	// Location is the time zone dates are shown in Telegram; nil = the
	// process's (TZ).
	Location *time.Location
	// Privacy asks a voter for consent before an open vote shows their flat's answer, where the
	// rules want it; nil asks nothing.
	Privacy *PrivacyService
	// ReportButtons puts the report row (📊 Report, 📣 Post report to chats) on the bot's ballots and poll cards;
	// ReportCards answers its presses.
	ReportButtons bool
}

// Def is the polls module's registry entry.
func (s *PollService) Def() ModuleDef {
	return ModuleDef{Code: PollsCode, NameKey: "modules.polls.name", DescriptionKey: "modules.polls.description",
		Nav:    []ModuleNav{{Key: "polls", Path: "/my/polls", LabelKey: "cabinet.nav.polls", Icon: "poll"}},
		Ensure: s.ensure,
		Purposes: []Purpose{{Code: PurposeOpenVote, Category: privacy.CategoryVisibility, TitleKey: "privacy.purpose.openVote.title",
			DescriptionKey: "privacy.purpose.openVote.about", DataKeys: []string{"privacy.data.name", "privacy.data.choice"}}}}
}

// PurposeOpenVote is showing who voted how in an open poll.
const PurposeOpenVote = "polls.open_vote"

func (s *PollService) ensure(ctx context.Context) error {
	if _, err := s.Data.EnsureOwnedTable(ctx, PollsOwner, PollsListKey, pollsListDescription, slices.Clone(pollsColumns), VisResidents); err != nil {
		return err
	}
	return s.Refresh(ctx)
}

func (s *PollService) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

func (s *PollService) audit(ctx context.Context, a Actor, action string, id int64, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: PollTarget(id), Details: a.AuditDetails(details), IP: a.IP})
}

// apply copies the set fields of in into p and returns their names (the
// input's JSON names) when they differ from what p had.
func (in PollInput) apply(p *Poll) []string {
	var changed []string
	set := func(name string, differs bool, do func()) {
		if differs {
			do()
			changed = append(changed, name)
		}
	}
	if in.Question != nil {
		q := strings.TrimSpace(*in.Question)
		set("question", q != p.Question, func() { p.Question = q })
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		set("description", d != p.Description, func() { p.Description = d })
	}
	if in.Standard != nil {
		set("standard", *in.Standard != p.Standard, func() { p.Standard = *in.Standard })
	}
	if in.Options != nil && !p.Standard {
		opts := make([]PollOption, 0, len(*in.Options))
		for i, t := range *in.Options {
			opts = append(opts, PollOption{Index: i, Text: strings.TrimSpace(t)})
		}
		set("options", !slices.Equal(opts, p.Options), func() { p.Options = opts })
	}
	if p.Standard {
		opts := make([]PollOption, 0, len(standardOptions))
		for i, k := range standardOptions {
			opts = append(opts, PollOption{Index: i, Text: k})
		}
		p.Options = opts
	}
	if in.Multiple != nil {
		set("multiple", *in.Multiple != p.Multiple, func() { p.Multiple = *in.Multiple })
	}
	if in.MaxChoices != nil {
		set("maxChoices", *in.MaxChoices != p.MaxChoices, func() { p.MaxChoices = *in.MaxChoices })
	}
	if in.HouseIDs != nil {
		ids := uniqueIDs(*in.HouseIDs)
		set("houseIds", !slices.Equal(ids, p.HouseIDs), func() { p.HouseIDs = ids })
	}
	if in.EntranceIDs != nil {
		ids := uniqueIDs(*in.EntranceIDs)
		set("entranceIds", !slices.Equal(ids, p.EntranceIDs), func() { p.EntranceIDs = ids })
	}
	if in.StatusIDs != nil {
		ids := uniqueIDs(*in.StatusIDs)
		set("statusIds", !slices.Equal(ids, p.StatusIDs), func() { p.StatusIDs = ids })
	}
	if in.PremiseTypes != nil {
		types := []PremiseType{}
		for _, t := range PremiseTypes { // known types in their order; unknown ones are kept to be refused
			if slices.Contains(*in.PremiseTypes, t) {
				types = append(types, t)
			}
		}
		for _, t := range *in.PremiseTypes {
			if !t.Valid() && !slices.Contains(types, t) {
				types = append(types, t)
			}
		}
		set("premiseTypes", !slices.Equal(types, p.PremiseTypes), func() { p.PremiseTypes = types })
	}
	if in.LabelIDs != nil {
		ids := uniqueIDs(*in.LabelIDs)
		set("labelIds", !slices.Equal(ids, p.LabelIDs), func() { p.LabelIDs = ids })
	}
	if in.Count != nil {
		set("count", *in.Count != p.Count, func() { p.Count = *in.Count })
	}
	if in.EndsAt != nil {
		at := in.EndsAt.UTC().Truncate(time.Minute)
		set("endsAt", !at.Equal(p.EndsAt), func() { p.EndsAt = at })
	}
	if in.LiveResults != nil {
		set("liveResults", *in.LiveResults != p.LiveResults, func() { p.LiveResults = *in.LiveResults })
	}
	if in.OpenVote != nil {
		set("openVote", *in.OpenVote != p.OpenVote, func() { p.OpenVote = *in.OpenVote })
	}
	if in.ShowOnSite != nil {
		set("showOnSite", *in.ShowOnSite != p.ShowOnSite, func() { p.ShowOnSite = *in.ShowOnSite })
	}
	if in.RuleOption != nil {
		var opt *int
		if *in.RuleOption >= 0 {
			opt = ptrTo(*in.RuleOption)
		}
		set("ruleOption", !equalIntPtr(opt, p.RuleOption), func() { p.RuleOption = opt })
	}
	if in.RulePercent != nil {
		set("rulePercent", *in.RulePercent != p.RulePercent, func() { p.RulePercent = *in.RulePercent })
	}
	if in.RuleBase != nil {
		set("ruleBase", *in.RuleBase != p.RuleBase, func() { p.RuleBase = *in.RuleBase })
	}
	return changed
}

func ptrTo[T any](v T) *T { return &v }

func uniqueIDs(ids []int64) []int64 {
	out := []int64{}
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// check validates a poll's settings; publishing also checks its end date.
func (s *PollService) check(ctx context.Context, p *Poll, publishing bool) error {
	v := validation{}
	switch n := utf8.RuneCountInString(p.Question); {
	case n == 0:
		v.add("question", "required")
	case n > maxPollQuestion:
		v.add("question", "too_long")
	}
	if utf8.RuneCountInString(p.Description) > maxPollDescription {
		v.add("description", "too_long")
	}
	if len(p.Options) < 2 || len(p.Options) > maxPollOptions {
		v.add("options", "out_of_range")
	}
	for _, o := range p.Options {
		switch n := utf8.RuneCountInString(o.Text); {
		case n == 0:
			v.add("options", "required")
		case n > maxPollOption:
			v.add("options", "too_long")
		}
	}
	if p.MaxChoices < 0 || p.MaxChoices > len(p.Options) || (!p.Multiple && p.MaxChoices != 0) {
		v.add("maxChoices", "out_of_range")
	}
	if p.Count != CountApartment && p.Count != CountPerson {
		v.add("count", "invalid")
	}
	if p.OpenVote && p.Count != CountApartment {
		v.add("openVote", "out_of_range")
	}
	if p.RuleOption != nil {
		if p.Multiple || *p.RuleOption >= len(p.Options) {
			v.add("ruleOption", "out_of_range")
		}
		if p.RulePercent < 1 || p.RulePercent > 100 {
			v.add("rulePercent", "out_of_range")
		}
	}
	if p.RuleBase != RuleOfEligible && p.RuleBase != RuleOfCast {
		v.add("ruleBase", "invalid")
	}
	for _, id := range p.HouseIDs {
		if _, err := s.R.Houses.Get(ctx, id); errors.Is(err, ErrNotFound) {
			v.add("houseIds", "invalid")
		} else if err != nil {
			return err
		}
	}
	narrowed := map[int64]bool{}
	for _, id := range p.EntranceIDs {
		e, err := s.R.Entrances.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			v.add("entranceIds", "invalid")
		} else if err != nil {
			return err
		} else {
			narrowed[e.HouseID] = true
		}
	}
	p.HouseIDs = narrowScope(p.HouseIDs, narrowed)
	if len(p.StatusIDs) == 0 {
		v.add("statusIds", "required")
	}
	for _, t := range p.PremiseTypes {
		if !t.Valid() {
			v.add("premiseTypes", "invalid")
		}
	}
	if p.Count == CountApartment && len(p.PremiseTypes) == 0 {
		v.add("premiseTypes", "required")
	}
	for _, id := range p.StatusIDs {
		if _, err := s.R.Statuses.Get(ctx, id); errors.Is(err, ErrNotFound) {
			v.add("statusIds", "invalid")
		} else if err != nil {
			return err
		}
	}
	if _, err := checkLabelIDs(ctx, s.R, "labelIds", p.LabelIDs); err != nil {
		var ve *ValidationError
		if !errors.As(err, &ve) {
			return err
		}
		v.add("labelIds", ve.Fields["labelIds"])
	}
	now := s.Now()
	switch {
	case p.EndsAt.IsZero():
		v.add("endsAt", "required")
	case publishing && !p.EndsAt.After(now):
		v.add("endsAt", "past")
	case publishing && p.EndsAt.After(now.Add(maxPollDuration)):
		v.add("endsAt", "out_of_range")
	}
	return v.err()
}

// Create adds a draft poll: standard For/Against, one apartment = one vote
// and shown on the site unless the input says otherwise.
func (s *PollService) Create(ctx context.Context, in PollInput, a Actor) (Poll, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return Poll{}, err
	}
	now := s.Now()
	p := Poll{Standard: true, Count: CountApartment, ShowOnSite: true, RuleBase: RuleOfEligible, State: PollDraft,
		HouseIDs: []int64{}, EntranceIDs: []int64{}, StatusIDs: []int64{}, LabelIDs: []int64{}, PremiseTypes: slices.Clone(DefaultVotingTypes),
		CreatedBy: a.UserID, UpdatedBy: a.UserID, CreatedAt: now, UpdatedAt: now}
	in.apply(&p)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.check(ctx, &p, false); err != nil {
			return err
		}
		if err := s.R.Polls.Create(ctx, &p); err != nil {
			return err
		}
		return s.audit(ctx, a, ActPollCreated, p.ID, nil)
	})
	return p, err
}

// openEditable are the fields an open poll may still change (see Update).
var openEditable = map[string]bool{"description": true, "endsAt": true, "liveResults": true, "openVote": true, "showOnSite": true}

// Update changes a poll. A draft changes freely; an open poll only its
// description, a later end, and switching on live results, an open vote or
// the site: everything else was promised to the people who already voted.
func (s *PollService) Update(ctx context.Context, id int64, in PollInput, a Actor) (Poll, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return Poll{}, err
	}
	var p Poll
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.R.Polls.Get(ctx, id); err != nil {
			return err
		}
		if p.State != PollDraft && p.State != PollOpen {
			return ErrConflict
		}
		before := p
		changed := in.apply(&p)
		if len(changed) == 0 {
			return nil
		}
		action := ActPollUpdated
		if p.State == PollOpen {
			v := validation{}
			for _, f := range changed {
				switch {
				case !openEditable[f]:
					v.add(f, "frozen")
				case f == "liveResults" && !p.LiveResults, f == "openVote" && !p.OpenVote, f == "showOnSite" && !p.ShowOnSite:
					v.add(f, "frozen")
				case f == "endsAt" && (!p.EndsAt.After(before.EndsAt) || p.EndsAt.After(p.PublishedAt.Add(maxPollDuration))):
					v.add(f, "out_of_range")
				}
			}
			// Only what may still change is checked: the frozen fields were
			// valid at publishing, and a label or status deleted since must
			// not block the description or a later end.
			if utf8.RuneCountInString(p.Description) > maxPollDescription {
				v.add("description", "too_long")
			}
			if err := v.err(); err != nil {
				return err
			}
			if slices.Contains(changed, "endsAt") {
				action = ActPollExtended
			}
			p.Dirty = true
		} else if err := s.check(ctx, &p, false); err != nil {
			return err
		}
		p.UpdatedBy, p.UpdatedAt = a.UserID, s.Now()
		if err := s.R.Polls.Update(ctx, &p); err != nil {
			return err
		}
		details := map[string]any{"fields": changed}
		if action == ActPollExtended {
			details["from"], details["to"] = before.EndsAt.Format(time.RFC3339), p.EndsAt.Format(time.RFC3339)
		}
		if err := s.audit(ctx, a, action, id, details); err != nil {
			return err
		}
		if p.State == PollOpen {
			return s.Refresh(ctx)
		}
		return nil
	})
	return p, err
}

// Publish opens a draft: ballots go to the voters, the announcement to the chats.
func (s *PollService) Publish(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Polls.Get(ctx, id)
		if err != nil {
			return err
		}
		if p.State != PollDraft {
			return ErrConflict
		}
		if err := s.check(ctx, &p, true); err != nil {
			return err
		}
		now := s.Now()
		p.State, p.PublishedAt, p.UpdatedBy, p.UpdatedAt = PollOpen, &now, a.UserID, now
		if err := s.R.Polls.Update(ctx, &p); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActPollPublished, id, nil); err != nil {
			return err
		}
		if err := s.Refresh(ctx); err != nil {
			return err
		}
		return s.deliver(ctx, p)
	})
}

// Close ends an open poll now and freezes its results.
func (s *PollService) Close(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Polls.Get(ctx, id)
		if err != nil {
			return err
		}
		return s.close(ctx, p, a)
	})
}

func (s *PollService) close(ctx context.Context, p Poll, a Actor) error {
	if p.State != PollOpen {
		return ErrConflict
	}
	r, err := s.Tally(ctx, p)
	if err != nil {
		return err
	}
	// Who could vote is kept with the counts, so the report of a closed poll
	// still matches them after people move.
	units, err := s.eligibleNow(ctx, p)
	if err != nil {
		return err
	}
	if err := s.R.Polls.KeepEligible(ctx, p.ID, units); err != nil {
		return err
	}
	now := s.Now()
	p.State, p.ClosedAt, p.Result, p.Dirty, p.UpdatedAt = PollClosed, &now, &r, false, now
	if a.UserID != nil {
		p.UpdatedBy = a.UserID
	}
	if err := s.R.Polls.Update(ctx, &p); err != nil {
		return err
	}
	by := "admin"
	if a.Service != "" {
		by = "time"
	}
	if err := s.audit(ctx, a, ActPollClosed, p.ID, map[string]any{"by": by, "voted": r.Cast, "eligible": r.Eligible}); err != nil {
		return err
	}
	if err := s.Refresh(ctx); err != nil {
		return err
	}
	return s.finish(ctx, p)
}

// Cancel stops an open poll without results; the chats are told why.
func (s *PollService) Cancel(ctx context.Context, id int64, reason string, a Actor) error {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	switch n := utf8.RuneCountInString(reason); {
	case n == 0:
		return &ValidationError{Fields: map[string]string{"reason": "required"}}
	case n > maxPollReason:
		return &ValidationError{Fields: map[string]string{"reason": "too_long"}}
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Polls.Get(ctx, id)
		if err != nil {
			return err
		}
		if p.State != PollOpen {
			return ErrConflict
		}
		now := s.Now()
		p.State, p.ClosedAt, p.CancelReason, p.Dirty, p.UpdatedBy, p.UpdatedAt = PollCancelled, &now, reason, false, a.UserID, now
		if err := s.R.Polls.Update(ctx, &p); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActPollCancelled, id, map[string]any{"reason": reason}); err != nil {
			return err
		}
		if err := s.Refresh(ctx); err != nil {
			return err
		}
		return s.finish(ctx, p)
	})
}

// Delete removes a draft; a published poll can only be cancelled.
func (s *PollService) Delete(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Polls.Get(ctx, id)
		if err != nil {
			return err
		}
		if p.State != PollDraft {
			return ErrConflict
		}
		if err := s.R.Polls.Delete(ctx, id); err != nil {
			return err
		}
		return s.audit(ctx, a, ActPollDeleted, id, map[string]any{"question": p.Question})
	})
}

// Get returns a poll.
func (s *PollService) Get(ctx context.Context, id int64) (Poll, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return Poll{}, err
	}
	return s.R.Polls.Get(ctx, id)
}

// PollTabStates are the states of each list tab.
var PollTabStates = map[string][]PollState{
	"drafts":   {PollDraft},
	"open":     {PollOpen},
	"finished": {PollClosed, PollCancelled},
	"":         nil,
}

// List returns the polls of a tab (drafts, open, finished, "" = all), newest first.
func (s *PollService) List(ctx context.Context, tab string, limit, offset int) ([]Poll, int, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return nil, 0, err
	}
	states, ok := PollTabStates[tab]
	if !ok {
		return nil, 0, &ValidationError{Fields: map[string]string{"tab": "invalid"}}
	}
	return s.R.Polls.List(ctx, states, limit, offset)
}

// Eligible returns the units this user may vote for in p now: none when the
// user is not an active resident or lives nowhere the poll asks.
func (s *PollService) Eligible(ctx context.Context, p Poll, userID int64) ([]PollUnit, error) {
	u, err := s.R.Users.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rs, err := s.residencies(ctx, userID)
	if err != nil {
		return nil, err
	}
	return eligibleUnits(p, u, rs), nil
}

// eligibleUnits are the units u may vote for in p, given u's residencies:
// in apartment mode the premises of the poll's houses or entrances (either
// one), statuses and premise types, by house and number. A community premise
// (no house) counts only in a poll not limited to some houses or entrances.
func eligibleUnits(p Poll, u User, rs []Residency) []PollUnit {
	in := eligibleIn(p, u, rs)
	out := make([]PollUnit, 0, len(in))
	for _, e := range in {
		out = append(out, e.Unit)
	}
	return out
}

// narrowScope drops the houses that some chosen entrance belongs to: choosing a house and some of its entrances
// means just those entrances, not the whole house (houses and entrances otherwise add up: living in either is enough).
func narrowScope(houses []int64, narrowed map[int64]bool) []int64 {
	out := make([]int64, 0, len(houses))
	for _, id := range houses {
		if !narrowed[id] {
			out = append(out, id)
		}
	}
	return out
}

// eligibleIn is eligibleUnits with the premise each unit counts in: its own,
// or, in person mode, the person's first residency in the poll's scope.
func eligibleIn(p Poll, u User, rs []Residency) []EligibleUnit {
	if !u.IsResident || u.Status != StatusActive {
		return nil
	}
	types := p.PremiseTypes
	if len(types) == 0 {
		types = DefaultVotingTypes
	}
	rs = slices.Clone(rs)
	slices.SortFunc(rs, func(a, b Residency) int {
		if a.HouseID != b.HouseID {
			return cmp.Compare(a.HouseID, b.HouseID)
		}
		if c := cmp.Compare(PremiseSortKey(a.Number), PremiseSortKey(b.Number)); c != 0 {
			return c
		}
		return cmp.Compare(a.PremiseID, b.PremiseID)
	})
	var units []EligibleUnit
	for _, r := range rs {
		limited := len(p.HouseIDs) > 0 || len(p.EntranceIDs) > 0
		inScope := slices.Contains(p.HouseIDs, r.HouseID) || (r.EntranceID != 0 && slices.Contains(p.EntranceIDs, r.EntranceID))
		if (limited && !inScope) || !slices.ContainsFunc(p.StatusIDs, r.HasStatus) {
			continue
		}
		if p.Count == CountPerson {
			return []EligibleUnit{{Unit: PollUnit{UserID: u.ID}, PremiseID: r.PremiseID}}
		}
		if !slices.Contains(types, r.PremiseType) {
			continue
		}
		unit := EligibleUnit{Unit: PollUnit{PremiseID: r.PremiseID}, PremiseID: r.PremiseID}
		if !slices.Contains(units, unit) {
			units = append(units, unit)
		}
	}
	return units
}

// eligibleNow is every unit that may vote in p now, each once, by key.
func (s *PollService) eligibleNow(ctx context.Context, p Poll) ([]EligibleUnit, error) {
	users, _, err := s.R.Users.List(ctx, UserFilter{IsResident: ptrTo(true), Status: ptrTo(StatusActive)})
	if err != nil {
		return nil, err
	}
	all, err := s.residencies(ctx, 0)
	if err != nil {
		return nil, err
	}
	byUser := map[int64][]Residency{}
	for _, r := range all {
		byUser[r.UserID] = append(byUser[r.UserID], r)
	}
	seen := map[PollUnit]bool{}
	var out []EligibleUnit
	for _, u := range users {
		for _, e := range eligibleIn(p, u, byUser[u.ID]) {
			if !seen[e.Unit] {
				seen[e.Unit] = true
				out = append(out, e)
			}
		}
	}
	slices.SortFunc(out, func(a, b EligibleUnit) int { return strings.Compare(a.Unit.Key(), b.Unit.Key()) })
	return out, nil
}

// EligibleAt returns the units that could vote in p: those kept when it
// closed (kept true), else the ones that may vote now (a poll still open, or
// one closed before the units were kept).
func (s *PollService) EligibleAt(ctx context.Context, p Poll) (units []EligibleUnit, kept bool, err error) {
	if p.State == PollClosed {
		units, kept, err = s.R.Polls.KeptEligible(ctx, p.ID)
		if err != nil || kept {
			return units, kept, err
		}
	}
	units, err = s.eligibleNow(ctx, p)
	return units, false, err
}

// Voters returns every active resident who may vote in p now, with their
// units, reading the residents and their residencies once.
func (s *PollService) Voters(ctx context.Context, p Poll) (map[int64][]PollUnit, error) {
	users, _, err := s.R.Users.List(ctx, UserFilter{IsResident: ptrTo(true), Status: ptrTo(StatusActive)})
	if err != nil {
		return nil, err
	}
	all, err := s.residencies(ctx, 0)
	if err != nil {
		return nil, err
	}
	byUser := map[int64][]Residency{}
	for _, r := range all {
		byUser[r.UserID] = append(byUser[r.UserID], r)
	}
	out := map[int64][]PollUnit{}
	for _, u := range users {
		if units := eligibleUnits(p, u, byUser[u.ID]); len(units) > 0 {
			out[u.ID] = units
		}
	}
	return out, nil
}

// EligibleUnits is how many units may vote in p now: the turnout's denominator.
func (s *PollService) EligibleUnits(ctx context.Context, p Poll) (int, error) {
	voters, err := s.Voters(ctx, p)
	if err != nil {
		return 0, err
	}
	seen := map[PollUnit]bool{}
	for _, units := range voters {
		for _, u := range units {
			seen[u] = true
		}
	}
	return len(seen), nil
}

// Tally counts p's ballots now, with the decision when p has a rule.
func (s *PollService) Tally(ctx context.Context, p Poll) (PollResult, error) {
	ballots, err := s.R.Polls.Ballots(ctx, p.ID)
	if err != nil {
		return PollResult{}, err
	}
	eligible, err := s.EligibleUnits(ctx, p)
	if err != nil {
		return PollResult{}, err
	}
	r := PollResult{Counts: make([]int, len(p.Options)), Cast: len(ballots), Eligible: eligible}
	for _, b := range ballots {
		for i := range p.Options {
			if b.Mask&(1<<i) != 0 {
				r.Counts[i]++
			}
		}
	}
	if p.RuleOption != nil && *p.RuleOption < len(r.Counts) {
		base := r.Eligible
		if p.RuleBase == RuleOfCast {
			base = r.Cast
		}
		passed := base > 0 && r.Counts[*p.RuleOption]*100 >= p.RulePercent*base
		r.Passed = &passed
	}
	return r, nil
}

// validMask reports whether mask is a possible answer to p.
func validMask(p Poll, mask uint16) bool {
	if mask == 0 || mask >= 1<<len(p.Options) {
		return false
	}
	n := 0
	for m := mask; m != 0; m &= m - 1 {
		n++
	}
	if !p.Multiple {
		return n == 1
	}
	return p.MaxChoices == 0 || n <= p.MaxChoices
}

// CastResult is what a vote did: the unit's ballot now, whether it changed,
// and, when someone else changed it after the voter last saw it, that ballot
// (nothing is written then).
type CastResult struct {
	Ballot   Ballot
	Changed  bool
	Conflict *Ballot
}

// Cast stores userID's vote for unit, when the unit's ballot is still the
// version the voter saw (0: none yet). The same answer again changes nothing.
func (s *PollService) Cast(ctx context.Context, pollID, userID int64, unit PollUnit, mask uint16, seenVersion int, via string) (CastResult, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return CastResult{}, err
	}
	var res CastResult
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		res = CastResult{}
		p, err := s.R.Polls.Get(ctx, pollID)
		if err != nil {
			return err
		}
		if !p.AcceptsVotes(s.Now()) {
			return ErrPollClosed
		}
		if p.OpenVote && s.Privacy != nil {
			u, err := s.R.Users.Get(ctx, userID)
			if err != nil {
				return err
			}
			if err := s.Privacy.Require(ctx, userID, PurposeOpenVote, u.Locale); err != nil {
				return err
			}
		}
		units, err := s.Eligible(ctx, p, userID)
		if err != nil {
			return err
		}
		if !slices.Contains(units, unit) {
			return ErrForbidden
		}
		if !validMask(p, mask) {
			return &ValidationError{Fields: map[string]string{"options": "invalid"}}
		}
		cur, err := s.R.Polls.Ballot(ctx, pollID, unit.Key())
		switch {
		case errors.Is(err, ErrNotFound):
			seenVersion = 0
		case err != nil:
			return err
		case cur.Mask == mask:
			res.Ballot = cur
			return nil
		case cur.Version != seenVersion:
			res.Conflict = &cur
			return nil
		}
		b := Ballot{PollID: pollID, Unit: unit, Mask: mask, CastBy: userID, Via: via, CastAt: s.Now()}
		if err := s.R.Polls.PutBallot(ctx, &b, seenVersion); errors.Is(err, ErrConflict) {
			// Someone of the same unit got there first.
			now, err := s.R.Polls.Ballot(ctx, pollID, unit.Key())
			if err != nil {
				return err
			}
			res.Conflict = &now
			return nil
		} else if err != nil {
			return err
		}
		from := uint16(0)
		if seenVersion > 0 {
			from = cur.Mask
		}
		if err := s.R.Polls.AddChange(ctx, &BallotChange{PollID: pollID, Unit: unit, From: from, To: mask, By: userID, Via: via, At: b.CastAt}); err != nil {
			return err
		}
		action, details := ActPollVoteCast, map[string]any{"unit": unit.Key(), "to": maskOptions(mask), "via": via}
		if from != 0 {
			action, details["from"] = ActPollVoteChanged, maskOptions(from)
		}
		if err := s.audit(ctx, Actor{UserID: &userID}, action, pollID, details); err != nil {
			return err
		}
		// Only what the chats show makes the poll dirty: turnout, or the
		// results when they are live. A changed vote changes neither.
		if !p.Dirty && (from == 0 || p.LiveResults) {
			p.Dirty = true
			if err := s.R.Polls.Update(ctx, &p); err != nil {
				return err
			}
		}
		res.Ballot, res.Changed = b, true
		return nil
	})
	return res, err
}

// maskOptions lists the option indexes of a mask.
func maskOptions(mask uint16) []int {
	out := []int{}
	for i := range 16 {
		if mask&(1<<i) != 0 {
			out = append(out, i)
		}
	}
	return out
}

// UnitBallot is one unit a person may vote for, with its ballot (nil when
// it has not voted) and who cast it.
type UnitBallot struct {
	Unit PollUnit
	// HouseName, Number and Type describe the premise in apartment mode;
	// HouseName is "" for a community premise.
	HouseName  string
	Number     string
	Type       PremiseType
	Ballot     *Ballot
	CastByName string
	// ByOther says the ballot was cast by someone other than the person viewing it.
	ByOther bool
}

// MyBallots returns the units userID may vote for in a poll, with their ballots.
func (s *PollService) MyBallots(ctx context.Context, pollID, userID int64) ([]UnitBallot, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return nil, err
	}
	p, err := s.R.Polls.Get(ctx, pollID)
	if err != nil {
		return nil, err
	}
	units, err := s.Eligible(ctx, p, userID)
	if err != nil {
		return nil, err
	}
	out := make([]UnitBallot, 0, len(units))
	for _, u := range units {
		ub, err := s.unitBallot(ctx, pollID, u)
		if err != nil {
			return nil, err
		}
		ub.ByOther = ub.Ballot != nil && ub.Ballot.CastBy != userID
		out = append(out, ub)
	}
	return out, nil
}

func (s *PollService) unitBallot(ctx context.Context, pollID int64, u PollUnit) (UnitBallot, error) {
	ub := UnitBallot{Unit: u}
	if u.PremiseID != 0 {
		p, err := s.R.Premises.Get(ctx, u.PremiseID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return ub, err
		}
		ub.Number, ub.Type = p.Number, p.Type
		if p.HouseID != 0 {
			h, err := s.R.Houses.Get(ctx, p.HouseID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return ub, err
			}
			ub.HouseName = h.Name
		}
	}
	b, err := s.R.Polls.Ballot(ctx, pollID, u.Key())
	if errors.Is(err, ErrNotFound) {
		return ub, nil
	}
	if err != nil {
		return ub, err
	}
	ub.Ballot = &b
	if b.CastBy != 0 {
		if by, err := s.R.Users.Get(ctx, b.CastBy); err == nil {
			ub.CastByName = strings.TrimSpace(by.FirstName + " " + by.LastName)
		}
	}
	return ub, nil
}

// OptionText is option i of p as people read it.
func (s *PollService) OptionText(loc string, p Poll, i int) string {
	if i < 0 || i >= len(p.Options) {
		return ""
	}
	if p.Standard {
		return s.I18n.T(loc, "polls.option."+p.Options[i].Text, nil, nil)
	}
	return p.Options[i].Text
}

// Refresh rewrites polls.list from the latest published polls shown on the site.
func (s *PollService) Refresh(ctx context.Context) error {
	all, _, err := s.R.Polls.List(ctx, []PollState{PollOpen, PollClosed, PollCancelled}, 200, 0)
	if err != nil {
		return err
	}
	loc := s.locale(ctx)
	rows := []DataRow{}
	for _, p := range all {
		if !p.ShowOnSite {
			continue
		}
		if len(rows) == PollsListRows {
			break
		}
		r := p.Result
		if r == nil && p.State == PollOpen {
			// A poll that cannot be counted now keeps its row without numbers
			// rather than holding up the table for every other poll.
			if t, err := s.Tally(ctx, p); err == nil {
				r = &t
			}
		}
		cells := map[string]json.RawMessage{
			"id":         json.RawMessage(strconv.FormatInt(p.ID, 10)),
			"question":   jsonString(p.Question),
			"state":      jsonString(string(p.State)),
			"ends_at":    jsonString(p.EndsAt.UTC().Format(time.RFC3339)),
			"count_mode": jsonString(string(p.Count)),
		}
		if p.ClosedAt != nil {
			cells["closed_at"] = jsonString(p.ClosedAt.UTC().Format(time.RFC3339))
		}
		if r != nil {
			cells["voted"] = json.RawMessage(strconv.Itoa(r.Cast))
			cells["eligible"] = json.RawMessage(strconv.Itoa(r.Eligible))
		}
		if r != nil && (p.State == PollClosed || p.LiveResults) {
			type line struct {
				Option  string `json:"option"`
				Count   int    `json:"count"`
				Percent int    `json:"percent"`
			}
			lines := make([]line, 0, len(r.Counts))
			for i, n := range r.Counts {
				lines = append(lines, line{s.OptionText(loc, p, i), n, percent(n, r.Cast)})
			}
			raw, err := json.Marshal(lines)
			if err != nil {
				return err
			}
			cells["results"] = jsonString(string(raw))
		}
		rows = append(rows, DataRow{Cells: cells})
	}
	return s.Data.ReplaceOwnedRows(ctx, PollsOwner, PollsListKey, rows)
}

// percent is n of total in whole percent, rounded half up; 0 of nothing.
func percent(n, total int) int {
	if total == 0 {
		return 0
	}
	return (n*200 + total) / (total * 2)
}

func equalIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// residencies are a user's residencies (0 = everyone's) with the owner rights powers of attorney add.
func (s *PollService) residencies(ctx context.Context, userID int64) ([]Residency, error) {
	var (
		rs  []Residency
		err error
	)
	if userID == 0 {
		rs, err = s.R.Residencies.List(ctx)
	} else {
		rs, err = s.R.Residencies.ListByUser(ctx, userID)
	}
	if err != nil {
		return nil, err
	}
	return WithProxyRights(ctx, s.R, s.Now(), rs)
}
