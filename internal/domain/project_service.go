package domain

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// The projects module.
const (
	ProjectsCode          = "projects"
	ProjectsListKey       = "projects.list" // the module's data item: published projects for the site
	maxProjectTitle       = 120
	maxProjectSummary     = 300
	maxProjectDescription = 5000
	maxPayWays            = 5
	maxPayText            = 300
	maxPayShort           = 200
	maxSitePage           = 300
	maxLinkedPolls        = 10
	maxProjectTeam        = 30
	maxDeleteReason       = 500
	// DefaultCurrency is the module's currency until an admin picks another (§5.2).
	DefaultCurrency = "UAH"
)

// ProjectsOwner is the data owner of the projects module's items.
var ProjectsOwner = ModuleOwner(ProjectsCode)

var (
	currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)
	ibanRe     = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)
	sitePathRe = regexp.MustCompile(`^/[A-Za-z0-9][A-Za-z0-9._~/-]*$`)
)

// ProjectService runs projects: admins create them and set their teams, the teams run
// them from the cabinet, residents follow them (§8).
type ProjectService struct {
	R             Repos
	Now           Clock
	Modules       *ModuleService
	Data          *DataService
	Catalog       *CatalogService // stores cover images
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	// Notifier sends the team and residents their bot messages about contributions; nil sends nothing.
	Notifier  *Notifier
	PublicURL string
	// Limits counts residents' "I contributed" per person; nil = no limit.
	Limits *ratelimit.Limiter
	// Store keeps the module's files (receipts, closing photos) next to Property's documents; nil refuses uploads.
	Store DocumentStore
	// WakeBackup asks the file backup to run now; may be nil.
	WakeBackup func()
	// RemoveBackup removes a deleted file's backup copy where that can be done (S3); may be nil.
	RemoveBackup func(ctx context.Context, d Document) error
	// Privacy asks residents for consent where the rules want it; nil asks nothing.
	Privacy *PrivacyService
	// BotURL is the bot's https address for the status message's buttons ("" or nil: no buttons).
	BotURL func() string
	// LoginLink mints a one-time login link to a cabinet path for the bot's deep link; nil answers without one.
	LoginLink func(ctx context.Context, userID int64, next string) (string, error)
	// ReportButtons puts the report row (📊 Report, 📣 Post report to chats) on the bot's project card;
	// ReportCards answers its presses.
	ReportButtons bool
	// Messengers answer the deep link at once (a login link never waits in the outbox).
	Messengers Messengers
	// Feed publishes the project's updates as Feed posts (§9); nil = no updates.
	Feed *FeedService
	// Requests hears of the project's status changes and updates for the requests it leads (#459); nil = none.
	Requests *RequestService
	// Location is the time zone of the report's dates; nil = the server's.
	Location *time.Location
	// dialogMu serialises the bot's dialog steps: an album of photos comes as several updates at once.
	dialogMu sync.Mutex
}

// Def is the projects module's registry entry.
func (s *ProjectService) Def() ModuleDef {
	return ModuleDef{Code: ProjectsCode, NameKey: "modules.projects.name", DescriptionKey: "modules.projects.description",
		Nav:    []ModuleNav{{Key: "projects", Path: "/my/projects", LabelKey: "cabinet.nav.projects", Icon: "project"}},
		Ensure: s.ensure,
		Purposes: []Purpose{
			{Code: PurposeContributions, Category: privacy.CategoryFinance, TitleKey: "privacy.purpose.contributions.title",
				DescriptionKey: "privacy.purpose.contributions.about",
				// The money stays in the accounts, without the person: deleting and anonymizing alike.
				OnWithdraw: func(ctx context.Context, userID int64, _ string) error {
					return s.R.Contributions.AnonymizeBy(ctx, userID)
				},
				DataKeys: []string{"privacy.data.amount", "privacy.data.payDate", "privacy.data.payWay", "privacy.data.note", "privacy.data.premise"}},
			{Code: PurposeOpenCollectionListing, Category: privacy.CategoryVisibility, Optional: true,
				TitleKey: "privacy.purpose.openCollection.title", DescriptionKey: "privacy.purpose.openCollection.about",
				DataKeys: []string{"privacy.data.premiseContributed"}},
			{Code: PurposeTeamListing, Category: privacy.CategoryVisibility, TitleKey: "privacy.purpose.team.title",
				DescriptionKey: "privacy.purpose.team.about", DataKeys: []string{"privacy.data.name", "privacy.data.teamRole"}},
		}}
}

// Purposes of the projects module.
const (
	PurposeContributions         = "projects.contributions"
	PurposeOpenCollectionListing = "projects.open_collection_listing"
	PurposeTeamListing           = "projects.team_listing"
)

func (s *ProjectService) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

func (s *ProjectService) audit(ctx context.Context, a Actor, action string, id int64, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: ProjectTarget(id), Details: a.AuditDetails(details), IP: a.IP})
}

// ProjectSettings are the module's settings.
type ProjectSettings struct {
	Currency string `json:"currency"`
	// BalanceAllowed lets a project show its balance (collected − spent) to residents, on the site and in the chats
	// with its own "Show the balance to residents" switch (a standing community fund, say). Off by default: then
	// only the Money and Project team and admins see a balance (owner, 2026-12-10).
	BalanceAllowed bool `json:"balanceAllowed"`
}

// Settings returns the module's settings with their defaults filled in.
func (s *ProjectService) Settings(ctx context.Context) (ProjectSettings, error) {
	out := ProjectSettings{Currency: DefaultCurrency}
	v, err := s.Modules.Get(ctx, ProjectsCode)
	if err != nil {
		return out, err
	}
	if len(v.Settings) > 0 {
		_ = json.Unmarshal(v.Settings, &out)
	}
	if out.Currency == "" {
		out.Currency = DefaultCurrency
	}
	return out, nil
}

// SaveSettings stores the module's settings: the currency is a three-letter code (ISO 4217).
func (s *ProjectService) SaveSettings(ctx context.Context, in ProjectSettings, a Actor) (ProjectSettings, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return in, err
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if !currencyRe.MatchString(in.Currency) {
		return in, &ValidationError{Fields: map[string]string{"currency": "invalid"}}
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return in, err
	}
	return in, s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.Modules.SaveSettings(ctx, ProjectsCode, raw, a); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
}

// ProjectInput is what changes in a project; nil fields stay as they are.
type ProjectInput struct {
	Title, Summary, Description *string
	Status                      *ProjectStatus
	Scope                       *ProjectScope
	HouseIDs, EntranceIDs       *[]int64
	PremiseTypes                *[]PremiseType
	// Days "YYYY-MM-DD"; "" clears.
	PlannedStart, PlannedEnd, ActualEnd *string
	PayWays                             *[]PayWay
	ShowContributors, ShowExpenses      *bool
	ShowOnSite, ShowBalance             *bool
	SitePage                            *string
	PollIDs                             *[]int64
	// LabelIDs are Announce to (§9).
	LabelIDs *[]int64
	// CollectionOn and ExpensesOn switch the parts of the project (§4.3).
	CollectionOn, ExpensesOn *bool
	// EstimateOn and ShowEstimate switch the estimate and its place in the residents' cabinet.
	EstimateOn, ShowEstimate *bool
	// Progress sets the team's percentage (0–100) for a project without stages; ClearProgress removes it.
	Progress      *int
	ClearProgress bool
	// Collection is the project's own collection while it has no stages (its hidden stage).
	Collection *StageInput
}

// fieldChange is a field's value before and after a change, for the audit.
type fieldChange struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// apply copies the set fields of in into p and returns what changed, by the input's JSON name.
func (in ProjectInput) apply(p *Project) map[string]fieldChange {
	changed := map[string]fieldChange{}
	str := func(name string, v *string, dst *string) {
		if v == nil {
			return
		}
		if t := strings.TrimSpace(*v); t != *dst {
			changed[name] = fieldChange{*dst, t}
			*dst = t
		}
	}
	flag := func(name string, v *bool, dst *bool) {
		if v != nil && *v != *dst {
			changed[name] = fieldChange{*dst, *v}
			*dst = *v
		}
	}
	idList := func(name string, v *[]int64, dst *[]int64, keepOrder bool) {
		if v == nil {
			return
		}
		ids := []int64{}
		for _, id := range *v {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		if !keepOrder {
			slices.Sort(ids)
		}
		if !slices.Equal(ids, *dst) {
			changed[name] = fieldChange{*dst, ids}
			*dst = ids
		}
	}
	str("title", in.Title, &p.Title)
	str("summary", in.Summary, &p.Summary)
	if in.Description != nil {
		// Line breaks are kept; only the ends are trimmed.
		if d := strings.TrimSpace(strings.ReplaceAll(*in.Description, "\r\n", "\n")); d != p.Description {
			changed["description"] = fieldChange{p.Description, d}
			p.Description = d
		}
	}
	if in.Status != nil && *in.Status != p.Status {
		changed["status"] = fieldChange{p.Status, *in.Status}
		p.Status = *in.Status
	}
	if in.Scope != nil && *in.Scope != p.Scope {
		changed["scope"] = fieldChange{p.Scope, *in.Scope}
		p.Scope = *in.Scope
	}
	idList("houseIds", in.HouseIDs, &p.HouseIDs, false)
	idList("entranceIds", in.EntranceIDs, &p.EntranceIDs, false)
	idList("pollIds", in.PollIDs, &p.PollIDs, true)
	idList("labelIds", in.LabelIDs, &p.LabelIDs, false)
	// A scope keeps only its own list.
	if p.Scope != ScopeHouses && len(p.HouseIDs) > 0 {
		changed["houseIds"] = fieldChange{p.HouseIDs, []int64{}}
		p.HouseIDs = []int64{}
	}
	if p.Scope != ScopeEntrances && len(p.EntranceIDs) > 0 {
		changed["entranceIds"] = fieldChange{p.EntranceIDs, []int64{}}
		p.EntranceIDs = []int64{}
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
		if !slices.Equal(types, p.PremiseTypes) {
			changed["premiseTypes"] = fieldChange{p.PremiseTypes, types}
			p.PremiseTypes = types
		}
	}
	str("plannedStart", in.PlannedStart, &p.PlannedStart)
	str("plannedEnd", in.PlannedEnd, &p.PlannedEnd)
	str("actualEnd", in.ActualEnd, &p.ActualEnd)
	if in.PayWays != nil {
		ways := make([]PayWay, 0, len(*in.PayWays))
		for _, w := range *in.PayWays {
			ways = append(ways, w.normalized())
		}
		if !slices.Equal(ways, p.PayWays) {
			changed["payWays"] = fieldChange{p.PayWays, ways}
			p.PayWays = ways
		}
	}
	flag("showContributors", in.ShowContributors, &p.ShowContributors)
	flag("showExpenses", in.ShowExpenses, &p.ShowExpenses)
	flag("showOnSite", in.ShowOnSite, &p.ShowOnSite)
	flag("showBalance", in.ShowBalance, &p.ShowBalance)
	flag("collectionOn", in.CollectionOn, &p.CollectionOn)
	flag("expensesOn", in.ExpensesOn, &p.ExpensesOn)
	flag("estimateOn", in.EstimateOn, &p.EstimateOn)
	flag("showEstimate", in.ShowEstimate, &p.ShowEstimate)
	str("sitePage", in.SitePage, &p.SitePage)
	if next := in.Progress; next != nil || in.ClearProgress {
		if !equalPtr(next, p.Progress) {
			changed["progress"] = fieldChange{p.Progress, next}
			p.Progress = next
		}
	}
	return changed
}

// normalized trims a way to pay and keeps only its kind's fields.
func (w PayWay) normalized() PayWay {
	out := PayWay{Kind: w.Kind}
	switch w.Kind {
	case PayJar:
		out.URL = strings.TrimSpace(w.URL)
	case PayAccount:
		out.Recipient = strings.TrimSpace(w.Recipient)
		out.IBAN = strings.ToUpper(strings.Join(strings.Fields(w.IBAN), ""))
		out.Purpose = strings.TrimSpace(w.Purpose)
	default:
		out.Text = strings.TrimSpace(w.Text)
	}
	return out
}

func textLen(v validation, field, s string, limit int, required bool) {
	switch n := utf8.RuneCountInString(s); {
	case n == 0 && required:
		v.add(field, "required")
	case n > limit:
		v.add(field, "too_long")
	}
}

// webURL reports whether s is an absolute http(s) address with a host.
func webURL(s string, httpsOnly bool) bool {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "https" || (!httpsOnly && u.Scheme == "http")
}

// checkPayWays validates the ways to pay; errors name the entry: "payWays.1.iban".
func checkPayWays(v validation, ways []PayWay) {
	if len(ways) > maxPayWays {
		v.add("payWays", "too_many")
	}
	for i, w := range ways {
		f := "payWays." + strconv.Itoa(i) + "."
		switch w.Kind {
		case PayJar:
			if w.URL == "" {
				v.add(f+"url", "required")
			} else if len(w.URL) > maxPayText || !webURL(w.URL, false) {
				v.add(f+"url", "invalid")
			}
		case PayAccount:
			textLen(v, f+"recipient", w.Recipient, maxProjectTitle, true)
			if w.IBAN == "" {
				v.add(f+"iban", "required")
			} else if !ibanRe.MatchString(w.IBAN) {
				v.add(f+"iban", "invalid")
			}
			textLen(v, f+"purpose", w.Purpose, maxPayShort, false)
		case PayCash:
			textLen(v, f+"text", w.Text, maxPayShort, true)
		case PayOther:
			textLen(v, f+"text", w.Text, maxPayText, true)
		default:
			v.add(f+"kind", "invalid")
		}
	}
}

// checkSitePage accepts "", a site path ("/cameras") or an https address.
func checkSitePage(s string) bool {
	if s == "" {
		return true
	}
	if len(s) > maxSitePage {
		return false
	}
	if strings.HasPrefix(s, "/") {
		return sitePathRe.MatchString(s) && !strings.Contains(s, "//") && !strings.Contains(s, "..")
	}
	return webURL(s, true)
}

// check validates a project; changed are the fields being changed (nil: all), so a house
// archived or a poll turned draft since does not block other edits.
func (s *ProjectService) check(ctx context.Context, p *Project, changed map[string]fieldChange) error {
	v := validation{}
	touched := func(name string) bool {
		if changed == nil {
			return true
		}
		_, ok := changed[name]
		return ok
	}
	textLen(v, "title", p.Title, maxProjectTitle, true)
	textLen(v, "summary", p.Summary, maxProjectSummary, false)
	textLen(v, "description", p.Description, maxProjectDescription, false)
	if !p.Status.Valid() {
		v.add("status", "invalid")
	}
	if !p.Scope.Valid() {
		v.add("scope", "invalid")
	}
	if p.Scope == ScopeHouses && len(p.HouseIDs) == 0 {
		v.add("houseIds", "required")
	}
	if p.Scope == ScopeEntrances && len(p.EntranceIDs) == 0 {
		v.add("entranceIds", "required")
	}
	if touched("houseIds") {
		for _, id := range p.HouseIDs {
			h, err := s.R.Houses.Get(ctx, id)
			if errors.Is(err, ErrNotFound) || (err == nil && h.Archived) {
				v.add("houseIds", "invalid")
			} else if err != nil {
				return err
			}
		}
	}
	if touched("entranceIds") {
		for _, id := range p.EntranceIDs {
			if _, err := s.R.Entrances.Get(ctx, id); errors.Is(err, ErrNotFound) {
				v.add("entranceIds", "invalid")
			} else if err != nil {
				return err
			}
		}
	}
	if len(p.PremiseTypes) == 0 {
		v.add("premiseTypes", "required")
	}
	for _, t := range p.PremiseTypes {
		if !t.Valid() {
			v.add("premiseTypes", "invalid")
		}
	}
	for _, d := range []struct {
		name, day string
	}{{"plannedStart", p.PlannedStart}, {"plannedEnd", p.PlannedEnd}, {"actualEnd", p.ActualEnd}} {
		if d.day != "" {
			if _, err := ParseDay(d.day); err != nil {
				v.add(d.name, "invalid")
			}
		}
	}
	if p.PlannedStart != "" && p.PlannedEnd != "" && p.PlannedEnd < p.PlannedStart {
		v.add("plannedEnd", "before_start")
	}
	checkPayWays(v, p.PayWays)
	if !checkSitePage(p.SitePage) {
		v.add("sitePage", "invalid")
	}
	if p.Progress != nil && (*p.Progress < 0 || *p.Progress > 100) {
		v.add("progressPercent", "out_of_range")
	}
	if touched("labelIds") {
		if _, err := checkLabelIDs(ctx, s.R, "labelIds", p.LabelIDs); err != nil {
			var ve *ValidationError
			if !errors.As(err, &ve) {
				return err
			}
			v.add("labelIds", ve.Fields["labelIds"])
		}
	}
	if len(p.PollIDs) > maxLinkedPolls {
		v.add("pollIds", "too_many")
	}
	if touched("pollIds") {
		for _, id := range p.PollIDs {
			poll, err := s.R.Polls.Get(ctx, id)
			if errors.Is(err, ErrNotFound) || (err == nil && poll.State == PollDraft) {
				v.add("pollIds", "invalid")
			} else if err != nil {
				return err
			}
		}
	}
	return v.err()
}

// Create adds a draft project for the whole community, apartments and non-residential
// premises, shown on the site once published. Holders of projects.manage only.
func (s *ProjectService) Create(ctx context.Context, in ProjectInput, u User, a Actor) (Project, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return Project{}, err
	}
	if !u.Can(PermProjectsManage) {
		return Project{}, ErrForbidden
	}
	now := s.Now()
	p := Project{Status: ProjectIdea, Scope: ScopeCommunity, HouseIDs: []int64{}, EntranceIDs: []int64{}, PollIDs: []int64{}, LabelIDs: []int64{},
		PremiseTypes: slices.Clone(DefaultVotingTypes), PayWays: []PayWay{}, ShowOnSite: true,
		CreatedBy: a.UserID, UpdatedBy: a.UserID, CreatedAt: now, UpdatedAt: now}
	in.Collection = nil
	in.apply(&p)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.check(ctx, &p, nil); err != nil {
			return err
		}
		if err := s.R.Projects.Create(ctx, &p); err != nil {
			return err
		}
		hidden := ProjectStage{ProjectID: p.ID, Hidden: true, Status: ProjectIdea, Suggest: SuggestNone, CreatedAt: now, UpdatedAt: now}
		if err := s.R.Projects.CreateStage(ctx, &hidden); err != nil {
			return err
		}
		return s.audit(ctx, a, ActProjectCreated, p.ID, map[string]any{"title": p.Title})
	})
	return p, err
}

// ProjectDetail is a project with its stages (the hidden one included), team and the
// number of premises that count for it.
type ProjectDetail struct {
	Project
	Stages []ProjectStage
	Team   []TeamMember
	// TeamHidden are the team members whose names this viewer may not see: the rules ask consent to
	// show them to residents and they have not given it.
	TeamHidden map[int64]bool
	Counted    int
	Access     ProjectAccess
	// Money is the collection as the viewer may see it (§5.3, §6).
	Money ProjectMoney
	// Spent is the live expenses' total by stage while the project keeps expenses (§7); SpentTotal their sum.
	Spent      map[int64]int64
	SpentTotal int64
	// Closing are the photos and acts of each Done stage's closing, by stage: filled by Get for signed-in viewers.
	Closing map[int64][]ProjectFile
	// BalancePublic: the module allows it and the project shows its balance to everyone (see BalanceShown).
	BalancePublic bool
}

// Balance is collected − spent, and whether this viewer may see it: the Money and Project team and admins always
// while both parts are on; everyone else only with BalancePublic.
func (d ProjectDetail) Balance() (int64, bool) {
	if !d.CollectionOn || !d.ExpensesOn || (!d.Money.SeesMoney && !d.BalancePublic) {
		return 0, false
	}
	return d.Money.Totals.Collected - d.SpentTotal, true
}

// BalanceShown reports whether a project shows its balance to everyone: the module's settings allow it, the
// project's switch is on and it keeps both the collection and expenses.
func (p Project) BalanceShown(set ProjectSettings) bool {
	return set.BalanceAllowed && p.ShowBalance && p.CollectionOn && p.ExpensesOn
}

// VisibleStages are the stages people see: none while the project has only its hidden one.
func (d ProjectDetail) VisibleStages() []ProjectStage {
	out := []ProjectStage{}
	for _, st := range d.Stages {
		if !st.Hidden {
			out = append(out, st)
		}
	}
	return out
}

// HiddenStage is the project's own stage while it has no stages; nil once it has some.
func (d ProjectDetail) HiddenStage() *ProjectStage {
	for i := range d.Stages {
		if d.Stages[i].Hidden {
			return &d.Stages[i]
		}
	}
	return nil
}

// ReadyToFinish reports whether the work looks finished while the project does not (owner, 2026-12-03): it has
// stages, every stage that is not Cancelled is Done (at least one), and the project is neither Done nor Cancelled.
// The management pages then suggest finishing it.
func (d ProjectDetail) ReadyToFinish() bool {
	if d.Status.Finished() {
		return false
	}
	done := 0
	for _, st := range d.VisibleStages() {
		switch st.Status {
		case ProjectCancelled:
			continue
		case ProjectDone:
			done++
		default:
			return false
		}
	}
	return done > 0
}

// ProjectProgress is how far the work is (§4.3): from the stages, or the team's percentage without stages.
type ProjectProgress struct {
	// FromStages: Done of Total stages (Cancelled ones left out of both); otherwise Percent is the team's.
	FromStages  bool
	Done, Total int
	Percent     int
}

// Progress is the project's progress from its work, never from money; nil when only the status says it: no
// stages and no percentage, or every stage cancelled.
func (d ProjectDetail) Progress() *ProjectProgress {
	vis := d.VisibleStages()
	if len(vis) == 0 {
		if d.Project.Progress == nil {
			return nil
		}
		return &ProjectProgress{Percent: *d.Project.Progress}
	}
	out := ProjectProgress{FromStages: true}
	for _, st := range vis {
		switch st.Status {
		case ProjectCancelled:
			continue
		case ProjectDone:
			out.Done++
		}
		out.Total++
	}
	if out.Total == 0 {
		return nil
	}
	out.Percent = out.Done * 100 / out.Total
	return &out
}

// Counted returns how many premises count for the project (§4.2).
func (s *ProjectService) Counted(ctx context.Context, p Project) (int, error) {
	return s.R.Projects.CountPremises(ctx, p.Scope, p.HouseIDs, p.EntranceIDs, p.PremiseTypes)
}

func (s *ProjectService) detail(ctx context.Context, p Project, acc ProjectAccess) (ProjectDetail, error) {
	d := ProjectDetail{Project: p, Access: acc}
	var err error
	if d.Stages, err = s.R.Projects.Stages(ctx, p.ID); err != nil {
		return d, err
	}
	if d.Team, err = s.R.Projects.Team(ctx, p.ID); err != nil {
		return d, err
	}
	if s.Privacy != nil && !acc.Admin && !acc.InTeam() && len(d.Team) > 0 {
		ok, all, err := s.Privacy.Consented(ctx, PurposeTeamListing)
		if err != nil {
			return d, err
		}
		if !all {
			d.TeamHidden = map[int64]bool{}
			for _, m := range d.Team {
				d.TeamHidden[m.UserID] = !ok[m.UserID]
			}
		}
	}
	if d.Counted, err = s.Counted(ctx, p); err != nil {
		return d, err
	}
	if d.Money, err = s.money(ctx, d); err != nil {
		return d, err
	}
	d.Spent = map[int64]int64{}
	if p.ExpensesOn {
		if d.Spent, err = s.R.Expenses.Spent(ctx, p.ID); err != nil {
			return d, err
		}
		for _, v := range d.Spent {
			d.SpentTotal += v
		}
	}
	if p.ShowBalance && p.CollectionOn && p.ExpensesOn {
		set, err := s.Settings(ctx)
		if err != nil {
			return d, err
		}
		d.BalancePublic = p.BalanceShown(set)
	}
	return d, nil
}

// Get returns a project as u may see it, with what u may do.
func (s *ProjectService) Get(ctx context.Context, id int64, u User) (ProjectDetail, error) {
	p, acc, err := s.authorize(ctx, id, u, OpProjectView)
	if err != nil {
		return ProjectDetail{}, err
	}
	d, err := s.detail(ctx, p, acc)
	if err != nil {
		return d, err
	}
	d.Closing = map[int64][]ProjectFile{}
	if acc.UserID != 0 && slices.ContainsFunc(d.Stages, func(st ProjectStage) bool { return st.Status == ProjectDone }) {
		_, d.Closing, err = s.projectFiles(ctx, p.ID)
	}
	return d, err
}

// Project tabs.
const (
	ProjectTabActive   = "active"
	ProjectTabFinished = "finished"
	ProjectTabDrafts   = "drafts"
)

func tabStatuses(tab string) []ProjectStatus {
	if tab == ProjectTabFinished {
		return []ProjectStatus{ProjectDone, ProjectCancelled}
	}
	return []ProjectStatus{ProjectIdea, ProjectPreparation, ProjectExecution}
}

// List returns the published projects of a tab ("active" or "finished") for the cabinet:
// residents and staff (CanReadResidents) only.
func (s *ProjectService) List(ctx context.Context, tab string, u User, limit, offset int) ([]ProjectDetail, int, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return nil, 0, err
	}
	if !CanReadResidents(u) {
		return nil, 0, ErrResidentsOnly
	}
	yes := true
	list, total, err := s.R.Projects.List(ctx, ProjectFilter{Statuses: tabStatuses(tab), Published: &yes, Limit: limit, Offset: offset})
	if err != nil {
		return nil, 0, err
	}
	out, err := s.details(ctx, list, u)
	return out, total, err
}

func (s *ProjectService) details(ctx context.Context, list []Project, u User) ([]ProjectDetail, error) {
	out := make([]ProjectDetail, 0, len(list))
	for _, p := range list {
		acc, err := s.access(ctx, p, u)
		if err != nil {
			return nil, err
		}
		d, err := s.detail(ctx, p, acc)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// AdminList returns a tab of the admin panel for a holder of projects.manage: "drafts", "active" (published) or
// "finished" (published).
func (s *ProjectService) AdminList(ctx context.Context, tab string, u User, limit, offset int) ([]ProjectDetail, int, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return nil, 0, err
	}
	if !u.Can(PermProjectsManage) {
		return nil, 0, ErrForbidden
	}
	f := ProjectFilter{Limit: limit, Offset: offset}
	published := tab != ProjectTabDrafts
	f.Published = &published
	if published {
		f.Statuses = tabStatuses(tab)
	}
	list, total, err := s.R.Projects.List(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.details(ctx, list, u)
	return out, total, err
}

// Mine returns the projects of u's teams, drafts included, newest first: the cabinet's My projects. Admins
// manage every project in the admin panel (AdminList), not here (owner, 2026-12-03).
func (s *ProjectService) Mine(ctx context.Context, u User) ([]ProjectDetail, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return nil, err
	}
	if u.Status != StatusActive {
		return []ProjectDetail{}, nil
	}
	teams, err := s.R.Projects.TeamOf(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	f := ProjectFilter{IDs: []int64{}}
	for id := range teams {
		f.IDs = append(f.IDs, id)
	}
	list, _, err := s.R.Projects.List(ctx, f)
	if err != nil {
		return nil, err
	}
	return s.details(ctx, list, u)
}

// ManagesAny reports whether u may manage at least one project (holders of projects.manage always).
func (s *ProjectService) ManagesAny(ctx context.Context, u User) (bool, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return false, err
	}
	if u.Status != StatusActive {
		return false, nil
	}
	if u.Can(PermProjectsManage) {
		return true, nil
	}
	teams, err := s.R.Projects.TeamOf(ctx, u.ID)
	return len(teams) > 0, err
}

// Update changes a project: the "Project" tick or an admin. A Done or Cancelled
// project changes only by an admin. The project's own collection (Collection) can be
// set only while it has no stages.
func (s *ProjectService) Update(ctx context.Context, id int64, in ProjectInput, u User, a Actor) (ProjectDetail, error) {
	var out ProjectDetail
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, acc, err := s.authorize(ctx, id, u, OpProjectEdit)
		if err != nil {
			return err
		}
		changed := in.apply(&p)
		statusChange, statusChanged := changed["status"]
		delete(changed, "status")
		if statusChanged && p.Status == ProjectDone && p.ActualEnd == "" {
			p.ActualEnd = Day(s.Now())
			changed["actualEnd"] = fieldChange{"", p.ActualEnd}
		}
		if err := s.check(ctx, &p, changed); err != nil {
			return err
		}
		if err := s.checkParts(ctx, p, changed); err != nil {
			return err
		}
		if len(changed) > 0 || statusChanged {
			p.UpdatedBy, p.UpdatedAt = a.UserID, s.Now()
			if err := s.R.Projects.Update(ctx, &p); err != nil {
				return err
			}
		}
		if len(changed) > 0 {
			if err := s.audit(ctx, a, ActProjectUpdated, p.ID, map[string]any{"changes": changed}); err != nil {
				return err
			}
		}
		if statusChanged {
			if err := s.audit(ctx, a, ActProjectStatusChanged, p.ID, map[string]any{"from": statusChange.From, "to": statusChange.To}); err != nil {
				return err
			}
			if err := s.tellRequests(ctx, ProjectChange{Project: p, From: statusChange.From.(ProjectStatus), To: p.Status}, u, a); err != nil {
				return err
			}
		}
		if c, ok := changed["collectionOn"]; ok && c.To == false {
			if err := s.closeCollection(ctx, p, a); err != nil {
				return err
			}
		}
		if c, ok := changed["estimateOn"]; ok && c.To == false {
			if err := s.freezeTargets(ctx, p, a); err != nil {
				return err
			}
		}
		if in.Collection != nil {
			if err := s.updateHidden(ctx, p, *in.Collection, a); err != nil {
				return err
			}
		}
		if out, err = s.detail(ctx, p, acc); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return out, err
}

// checkParts refuses switching the collection off while contributions wait for confirmation, and a percentage
// on a project whose progress comes from its stages (§4.3).
func (s *ProjectService) checkParts(ctx context.Context, p Project, changed map[string]fieldChange) error {
	v := validation{}
	if c, ok := changed["collectionOn"]; ok && c.To == false {
		sums, err := s.R.Contributions.Sums(ctx, p.ID)
		if err != nil {
			return err
		}
		for _, sm := range sums {
			if sm.PendingCount > 0 {
				v.add("collectionOn", "pending")
				break
			}
		}
	}
	if c, ok := changed["progress"]; ok && c.To != (*int)(nil) {
		stages, err := s.R.Projects.Stages(ctx, p.ID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(stages, func(st ProjectStage) bool { return !st.Hidden }) {
			v.add("progressPercent", "from_stages")
		}
	}
	if c, ok := changed["showBalance"]; ok && c.To == true {
		set, err := s.Settings(ctx)
		if err != nil {
			return err
		}
		if !set.BalanceAllowed {
			v.add("showBalance", "balance_off")
		}
	}
	return v.err()
}

// closeCollection closes the open collection of a project whose collection was switched off, so switching it on
// again never reopens "I contributed" by surprise; its target and suggestion stay.
func (s *ProjectService) closeCollection(ctx context.Context, p Project, a Actor) error {
	stages, err := s.R.Projects.Stages(ctx, p.ID)
	if err != nil {
		return err
	}
	for _, st := range stages {
		if !st.CollectionOpen {
			continue
		}
		st.CollectionOpen, st.UpdatedAt = false, s.Now()
		if err := s.R.Projects.UpdateStage(ctx, &st); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActStageUpdated, p.ID, stageDetails(st, map[string]fieldChange{"collectionOpen": {true, false}})); err != nil {
			return err
		}
	}
	return nil
}

// Publish makes a draft visible to residents (and the site). Admins only.
func (s *ProjectService) Publish(ctx context.Context, id int64, u User, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectAdmin)
		if err != nil {
			return err
		}
		if p.Published() {
			return ErrConflict
		}
		if err := s.check(ctx, &p, map[string]fieldChange{}); err != nil {
			return err
		}
		now := s.Now()
		p.PublishedAt, p.UpdatedBy, p.UpdatedAt = &now, a.UserID, now
		if err := s.R.Projects.Update(ctx, &p); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActProjectPublished, p.ID, map[string]any{"title": p.Title}); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
}

// Delete removes a project. A published one needs a reason. Admins only. It is refused while
// the project has confirmed contributions: cancel it instead (§4).
func (s *ProjectService) Delete(ctx context.Context, id int64, reason string, u User, a Actor) error {
	reason = strings.TrimSpace(reason)
	var dropped []string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectAdmin)
		if err != nil {
			return err
		}
		v := validation{}
		textLen(v, "reason", reason, maxDeleteReason, p.Published())
		if err := v.err(); err != nil {
			return err
		}
		sums, err := s.R.Contributions.Sums(ctx, p.ID)
		if err != nil {
			return err
		}
		for _, sm := range sums {
			if sm.Collected > 0 {
				return ErrProjectHasMoney
			}
		}
		spent, err := s.R.Expenses.Spent(ctx, p.ID)
		if err != nil {
			return err
		}
		if len(spent) > 0 {
			return ErrProjectHasExpenses
		}
		files, err := s.R.Expenses.Files(ctx, p.ID)
		if err != nil {
			return err
		}
		for _, f := range files {
			if err := s.deleteFile(ctx, f, "project deleted", a); err != nil {
				return err
			}
			dropped = append(dropped, f.StoredName)
		}
		if s.Notifier != nil && s.I18n != nil {
			// The chats' copies of its status message say it is gone and lose their buttons.
			if _, err := s.retire(ctx, p, s.stubMessage(ctx, p, "notify.projects.status.removed"), MessageFinal); err != nil {
				return err
			}
		}
		if err := s.tellRequests(ctx, ProjectChange{Project: p, From: p.Status, To: p.Status, Deleted: true}, u, a); err != nil {
			return err
		}
		if err := s.R.Projects.Delete(ctx, p.ID); err != nil {
			return err
		}
		details := map[string]any{"title": p.Title, "published": p.Published()}
		if reason != "" {
			details["reason"] = reason
		}
		if err := s.audit(ctx, a, ActProjectDeleted, p.ID, details); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	s.afterFiles(err, nil, dropped)
	return err
}

// Reopen sets a Done or Cancelled project back to Idea, Preparation or Execution. Admins only.
func (s *ProjectService) Reopen(ctx context.Context, id int64, status ProjectStatus, u User, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectAdmin)
		if err != nil {
			return err
		}
		if !p.Status.Finished() {
			return ErrConflict
		}
		if !status.Valid() || status.Finished() {
			return &ValidationError{Fields: map[string]string{"status": "invalid"}}
		}
		from := p.Status
		p.Status, p.UpdatedBy, p.UpdatedAt = status, a.UserID, s.Now()
		if err := s.R.Projects.Update(ctx, &p); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActProjectStatusChanged, p.ID, map[string]any{"from": from, "to": status, "reopened": true}); err != nil {
			return err
		}
		if err := s.tellRequests(ctx, ProjectChange{Project: p, From: from, To: status}, u, a); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
}

// SetTeam makes a project's team exactly these members: active users with at least one
// tick. Admins only (§8).
func (s *ProjectService) SetTeam(ctx context.Context, id int64, members []TeamMember, u User, a Actor) ([]TeamMember, error) {
	var out []TeamMember
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectAdmin)
		if err != nil {
			return err
		}
		old, err := s.R.Projects.Team(ctx, p.ID)
		if err != nil {
			return err
		}
		since := map[int64]TeamMember{}
		for _, m := range old {
			since[m.UserID] = m
		}
		v := validation{}
		if len(members) > maxProjectTeam {
			v.add("members", "too_many")
		}
		now := s.Now()
		seen := map[int64]bool{}
		next := []TeamMember{}
		for _, m := range members {
			if seen[m.UserID] {
				continue
			}
			seen[m.UserID] = true
			if !m.Perms.Any() {
				v.add("members", "no_permissions")
				continue
			}
			usr, err := s.R.Users.Get(ctx, m.UserID)
			if errors.Is(err, ErrNotFound) || (err == nil && usr.Status != StatusActive) {
				v.add("members", "invalid")
				continue
			} else if err != nil {
				return err
			}
			nm := TeamMember{ProjectID: p.ID, UserID: m.UserID, Perms: m.Perms, AddedBy: a.UserID, AddedAt: now}
			if was, ok := since[m.UserID]; ok {
				nm.AddedBy, nm.AddedAt = was.AddedBy, was.AddedAt
			}
			next = append(next, nm)
		}
		if err := v.err(); err != nil {
			return err
		}
		slices.SortFunc(next, func(x, y TeamMember) int { return int(x.UserID - y.UserID) })
		if teamEqual(old, next) {
			out = next
			return nil
		}
		if err := s.R.Projects.SetTeam(ctx, p.ID, next); err != nil {
			return err
		}
		if s.Privacy != nil {
			// A new member is asked in the bot whether residents may see their name.
			for _, m := range next {
				if _, was := since[m.UserID]; was {
					continue
				}
				if _, err := s.Privacy.AskInBot(ctx, m.UserID, PurposeTeamListing); err != nil {
					return err
				}
			}
		}
		type entry struct {
			User int64 `json:"user"`
			ProjectPerms
		}
		list := func(ms []TeamMember) []entry {
			out := make([]entry, 0, len(ms))
			for _, m := range ms {
				out = append(out, entry{m.UserID, m.Perms})
			}
			return out
		}
		out = next
		return s.audit(ctx, a, ActProjectTeamChanged, p.ID, map[string]any{"before": list(old), "after": list(next)})
	})
	return out, err
}

func teamEqual(a, b []TeamMember) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].UserID != b[i].UserID || a[i].Perms != b[i].Perms {
			return false
		}
	}
	return true
}

// SetCover stores an image as the project's cover; nil data removes the cover.
func (s *ProjectService) SetCover(ctx context.Context, id int64, data []byte, u User, a Actor) (Project, error) {
	var p Project
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, _, err = s.authorize(ctx, id, u, OpProjectEdit); err != nil {
			return err
		}
		from := p.CoverAssetID
		if data == nil {
			if p.CoverAssetID == nil {
				return nil
			}
			p.CoverAssetID = nil
		} else {
			as, err := s.Catalog.UploadImage(ctx, data, a)
			if err != nil {
				return err
			}
			p.CoverAssetID = &as.ID
		}
		p.UpdatedBy, p.UpdatedAt = a.UserID, s.Now()
		if err := s.R.Projects.Update(ctx, &p); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActProjectUpdated, p.ID, map[string]any{"changes": map[string]fieldChange{"cover": {from, p.CoverAssetID}}}); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return p, err
}

// Cover returns the cover image of a project u may see.
func (s *ProjectService) Cover(ctx context.Context, id int64, u User) (Asset, error) {
	p, _, err := s.authorize(ctx, id, u, OpProjectView)
	if err != nil {
		return Asset{}, err
	}
	if p.CoverAssetID == nil {
		return Asset{}, ErrNotFound
	}
	return s.R.Site.GetAsset(ctx, *p.CoverAssetID)
}

// tellRequests passes a status change (or the deletion) of a project or stage to the requests it leads (#459).
func (s *ProjectService) tellRequests(ctx context.Context, ch ProjectChange, u User, a Actor) error {
	if s.Requests == nil {
		return nil
	}
	return s.Requests.ProjectChanged(ctx, ch, u, a)
}
