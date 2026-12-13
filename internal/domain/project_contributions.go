package domain

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Contributions (§5.2): residents say "I contributed" and the Money team confirms it; the team records what it
// received itself. Every call starts with the module's one permission check (authorize).

const (
	maxContribNote      = 300
	maxOtherSourceName  = 120
	maxContribReason    = 500
	maxPendingPerPerson = 5
	contribPerHour      = 10
	contribPerDay       = 30
	queueLimit          = 200
)

// ContributionInput is a contribution as a resident or the team enters it. StageID is the team's choice
// (0: the default stage); a resident's always goes to the open collection.
type ContributionInput struct {
	StageID   int64
	PremiseID *int64
	OtherName string
	Amount    int64
	Day       string
	Way       PayWayKind
	Note      string
}

// MoneyTotals are the money of one collection or of a whole project (§5.3). Pending and PendingCount are
// filled only for those who see who gave how much.
type MoneyTotals struct {
	Collected    int64
	OtherSources int64
	// Others are the other sources by name with their confirmed money.
	Others       []OtherSourceSum
	Contributed  int
	Pending      int64
	PendingCount int
}

// ProjectPremise is one of the viewer's homes as the project sees it.
type ProjectPremise struct {
	PremiseID int64
	// Counted: the premise counts for the project, so its residents may say "I contributed".
	Counted bool
	// Contributed is the premise's confirmed money to the whole project (whoever recorded it).
	Contributed int64
	// Suggested is the open collection's suggested amount for the premise (§5.4); nil: none.
	Suggested *int64
}

// ProjectMoney is a project's collection as one viewer may see it (§6).
type ProjectMoney struct {
	Totals MoneyTotals
	// Stages are each stage's totals by stage id (the hidden stage too).
	Stages map[int64]MoneyTotals
	// SeesMoney: the viewer sees who gave how much (Money or Project tick, admins).
	SeesMoney bool
	// Open is the stage whose collection is open (the hidden stage for a project without stages); nil: none.
	Open *ProjectStage
	// Premises are the viewer's homes (their residencies); empty for anyone else.
	Premises []ProjectPremise
	// Submissions are the viewer's own "I contributed", newest first (withdrawn ones left out).
	Submissions []Contribution
	// Contributors are the premises that contributed: for the team, and for residents with Open collection.
	Contributors []int64
	// CanContribute: the viewer may say "I contributed" now.
	CanContribute bool
	// TeamSuggested is the equal suggestion per premise, and AreaMissing how many counted premises have no area
	// in "by area" mode: for the team only.
	TeamSuggested *int64
	AreaMissing   int
}

// ceilUnits divides num by den and rounds up to whole currency units (100 minor units).
func ceilUnits(num, den *big.Int) int64 {
	den = new(big.Int).Mul(den, big.NewInt(100))
	q, m := new(big.Int).QuoRem(num, den, new(big.Int))
	if m.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64() * 100
}

// SuggestEqualShare is the equal share of target among counted premises, rounded up to whole units; nil without a
// target or premises.
func SuggestEqualShare(target *int64, counted int) *int64 {
	if target == nil || *target <= 0 || counted <= 0 {
		return nil
	}
	v := ceilUnits(big.NewInt(*target), big.NewInt(int64(counted)))
	return &v
}

// SuggestAreaShare is target × area ÷ total area, rounded up to whole units; nil without a target or an area.
func SuggestAreaShare(target *int64, area *int64, total int64) *int64 {
	if target == nil || *target <= 0 || area == nil || *area <= 0 || total <= 0 {
		return nil
	}
	v := ceilUnits(new(big.Int).Mul(big.NewInt(*target), big.NewInt(*area)), big.NewInt(total))
	return &v
}

// openStage returns the stage whose collection is open, if any.
func openStage(stages []ProjectStage) *ProjectStage {
	for i := range stages {
		if stages[i].CollectionOpen {
			st := stages[i]
			return &st
		}
	}
	return nil
}

// money works out d's collection as d.Access may see it.
func (s *ProjectService) money(ctx context.Context, d ProjectDetail) (ProjectMoney, error) {
	acc, p := d.Access, d.Project
	if !p.CollectionOn {
		// No collection (§4.3): nothing about money for anyone; the contributions stay, hidden.
		return ProjectMoney{Stages: map[int64]MoneyTotals{}}, nil
	}
	m := ProjectMoney{Stages: map[int64]MoneyTotals{}, SeesMoney: acc.UserID != 0 && acc.SeesMoney(p), Open: openStage(d.Stages)}
	sums, err := s.R.Contributions.Sums(ctx, p.ID)
	if err != nil {
		return m, err
	}
	others, err := s.R.Contributions.OtherSources(ctx, p.ID)
	if err != nil {
		return m, err
	}
	q := ScopeOf(p)
	per, total, err := s.R.Contributions.Contributed(ctx, p.ID, q)
	if err != nil {
		return m, err
	}
	byName := map[string]int{}
	for _, st := range d.Stages {
		sm := sums[st.ID]
		t := MoneyTotals{Collected: sm.Collected, OtherSources: sm.OtherSources, Others: []OtherSourceSum{}, Contributed: per[st.ID]}
		if m.SeesMoney {
			t.Pending, t.PendingCount = sm.Pending, sm.PendingCount
		}
		for _, o := range others {
			if o.StageID == st.ID {
				t.Others = append(t.Others, OtherSourceSum{Name: o.Name, Amount: o.Amount})
			}
		}
		m.Stages[st.ID] = t
		m.Totals.Collected += t.Collected
		m.Totals.OtherSources += t.OtherSources
		m.Totals.Pending += t.Pending
		m.Totals.PendingCount += t.PendingCount
	}
	m.Totals.Others = []OtherSourceSum{}
	for _, o := range others {
		if i, ok := byName[o.Name]; ok {
			m.Totals.Others[i].Amount += o.Amount
			continue
		}
		byName[o.Name] = len(m.Totals.Others)
		m.Totals.Others = append(m.Totals.Others, OtherSourceSum{Name: o.Name, Amount: o.Amount})
	}
	m.Totals.Contributed = total
	if acc.UserID == 0 {
		return m, nil // the site: totals only
	}
	if m.SeesMoney || p.ShowContributors {
		if m.Contributors, err = s.R.Contributions.Contributors(ctx, p.ID); err != nil {
			return m, err
		}
		if !m.SeesMoney {
			if m.Contributors, err = s.listedContributors(ctx, m.Contributors); err != nil {
				return m, err
			}
		}
	}
	collecting := m.Open != nil && p.Published() && !p.Status.Finished()
	var areaTotal int64
	if m.Open != nil && m.Open.Suggest == SuggestArea && m.Open.Target != nil {
		withArea, sum, err := s.R.Contributions.CountedAreas(ctx, q)
		if err != nil {
			return m, err
		}
		areaTotal = sum
		if m.SeesMoney {
			m.AreaMissing = d.Counted - withArea
		}
	}
	if m.SeesMoney && m.Open != nil && m.Open.Suggest == SuggestEqual {
		m.TeamSuggested = SuggestEqualShare(m.Open.Target, d.Counted)
	}
	if !acc.Resident {
		return m, nil
	}
	rs, err := s.R.Residencies.ListByUser(ctx, acc.UserID)
	if err != nil {
		return m, err
	}
	homes := []int64{}
	for _, r := range rs {
		if !slices.Contains(homes, r.PremiseID) {
			homes = append(homes, r.PremiseID)
		}
	}
	counted, err := s.R.Contributions.CountedAmong(ctx, q, homes)
	if err != nil {
		return m, err
	}
	given, err := s.R.Contributions.PremiseTotals(ctx, p.ID, homes)
	if err != nil {
		return m, err
	}
	var areas map[int64]Premise
	if areaTotal > 0 {
		if areas, err = s.R.Premises.GetMany(ctx, homes); err != nil {
			return m, err
		}
	}
	m.Premises = []ProjectPremise{}
	for _, id := range homes {
		pp := ProjectPremise{PremiseID: id, Counted: slices.Contains(counted, id), Contributed: given[id]}
		if pp.Counted && collecting {
			switch m.Open.Suggest {
			case SuggestEqual:
				pp.Suggested = SuggestEqualShare(m.Open.Target, d.Counted)
			case SuggestArea:
				pp.Suggested = SuggestAreaShare(m.Open.Target, areas[id].AreaTotal, areaTotal)
			}
		}
		m.Premises = append(m.Premises, pp)
	}
	m.CanContribute = collecting && len(counted) > 0
	mine, _, err := s.R.Contributions.List(ctx, ContributionFilter{ProjectID: p.ID, CreatedBy: acc.UserID, Origin: OriginResident,
		States: []ContributionState{ContribPending, ContribConfirmed, ContribRejected, ContribCancelled}, Limit: 50})
	if err != nil {
		return m, err
	}
	m.Submissions = mine
	return m, nil
}

// checkContribution validates and cleans in; today is the latest day allowed.
func checkContribution(v validation, in *ContributionInput, today string) {
	if in.Amount <= 0 {
		v.add("amount", "required")
	} else if in.Amount > maxTarget {
		v.add("amount", "out_of_range")
	}
	if in.Day == "" {
		in.Day = today
	}
	if _, err := ParseDay(in.Day); err != nil {
		v.add("day", "invalid")
	} else if in.Day > today {
		v.add("day", "future")
	}
	switch in.Way {
	case PayJar, PayAccount, PayCash, PayOther:
	default:
		v.add("way", "invalid")
	}
	in.Note = strings.TrimSpace(strings.ReplaceAll(in.Note, "\r\n", "\n"))
	if utf8.RuneCountInString(in.Note) > maxContribNote {
		v.add("note", "too_long")
	}
}

func contribReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	v := validation{}
	textLen(v, "reason", reason, maxContribReason, true)
	return reason, v.err()
}

// contribDetails are a contribution's audit details.
func contribDetails(c Contribution) map[string]any {
	d := map[string]any{"contribution": c.ID, "stage": c.StageID, "amount": c.Amount, "day": c.Day, "way": c.Way, "state": c.State}
	if c.PremiseID != nil {
		d["premise"] = *c.PremiseID
	} else {
		d["otherName"] = c.OtherName
	}
	if c.Note != "" {
		d["note"] = c.Note
	}
	if c.Reason != "" {
		d["reason"] = c.Reason
	}
	return d
}

// log keeps a version of c in its history and in the audit log.
func (s *ProjectService) log(ctx context.Context, c Contribution, action, reason string, a Actor, extra map[string]any) error {
	ev := ContributionEvent{ContributionID: c.ID, At: s.Now(), By: a.UserID, Action: strings.TrimPrefix(action, "contribution."),
		Snapshot: c.Snapshot(), Reason: reason}
	if err := s.R.Contributions.AddEvent(ctx, &ev); err != nil {
		return err
	}
	d := contribDetails(c)
	for k, v := range extra {
		d[k] = v
	}
	return s.audit(ctx, a, action, c.ProjectID, d)
}

// contributionOf loads a contribution of project p.
func (s *ProjectService) contributionOf(ctx context.Context, p Project, cid int64) (Contribution, error) {
	c, err := s.R.Contributions.Get(ctx, cid)
	if err == nil && c.ProjectID != p.ID {
		err = ErrNotFound
	}
	return c, err
}

// listedContributors keeps the premises residents may see in the open collection: all of them when
// the rules ask no consent for it, else those where a resident agreed to be listed.
func (s *ProjectService) listedContributors(ctx context.Context, premises []int64) ([]int64, error) {
	if s.Privacy == nil {
		return premises, nil
	}
	users, all, err := s.Privacy.Consented(ctx, PurposeOpenCollectionListing)
	if err != nil || all {
		return premises, err
	}
	listed := map[int64]bool{}
	for id := range users {
		rs, err := s.R.Residencies.ListByUser(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, r := range rs {
			listed[r.PremiseID] = true
		}
	}
	out := []int64{}
	for _, p := range premises {
		if listed[p] {
			out = append(out, p)
		}
	}
	return out, nil
}

// allowContribute counts a resident's "I contributed" against the hourly and daily limits.
func (s *ProjectService) allowContribute(userID int64) bool {
	if s.Limits == nil {
		return true
	}
	id := strconv.FormatInt(userID, 10)
	return s.Limits.Allow("contrib:h:"+id, contribPerHour, time.Hour) && s.Limits.Allow("contrib:d:"+id, contribPerDay, 24*time.Hour)
}

// Submit records a resident's "I contributed" to the open collection of project id, pending until the Money
// team (or the admins) confirms it. The premise is one of the resident's homes that counts for the project
// (it may be left out when there is only one).
func (s *ProjectService) Submit(ctx context.Context, id int64, in ContributionInput, u User, a Actor) (Contribution, error) {
	var c Contribution
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, acc, err := s.authorize(ctx, id, u, OpProjectView)
		if err != nil {
			return err
		}
		if !acc.Resident {
			return ErrResidentsOnly
		}
		if p.Status.Finished() {
			return ErrProjectFinished
		}
		if !p.CollectionOn {
			return &ValidationError{Fields: map[string]string{"collection": "off"}}
		}
		stages, err := s.R.Projects.Stages(ctx, p.ID)
		if err != nil {
			return err
		}
		open := openStage(stages)
		if open == nil || !p.Published() {
			return &ValidationError{Fields: map[string]string{"collection": "closed"}}
		}
		if s.Privacy != nil {
			if err := s.Privacy.Require(ctx, u.ID, PurposeContributions, s.userLoc(ctx, u)); err != nil {
				return err
			}
		}
		rs, err := s.R.Residencies.ListByUser(ctx, u.ID)
		if err != nil {
			return err
		}
		homes := []int64{}
		for _, r := range rs {
			homes = append(homes, r.PremiseID)
		}
		counted, err := s.R.Contributions.CountedAmong(ctx, ScopeOf(p), homes)
		if err != nil {
			return err
		}
		if in.PremiseID == nil && len(counted) == 1 {
			in.PremiseID = &counted[0]
		}
		v := validation{}
		if in.PremiseID == nil {
			v.add("premiseId", "required")
		} else if !slices.Contains(counted, *in.PremiseID) {
			v.add("premiseId", "not_yours")
		}
		checkContribution(v, &in, Day(s.Now()))
		if err := v.err(); err != nil {
			return err
		}
		_, pending, err := s.R.Contributions.List(ctx, ContributionFilter{ProjectID: p.ID, CreatedBy: u.ID, Origin: OriginResident,
			States: []ContributionState{ContribPending}, Limit: 1})
		if err != nil {
			return err
		}
		if pending >= maxPendingPerPerson {
			return &ValidationError{Fields: map[string]string{"contribution": "too_many_pending"}}
		}
		if !s.allowContribute(u.ID) {
			return ErrRateLimited
		}
		now := s.Now()
		c = Contribution{ProjectID: p.ID, StageID: open.ID, PremiseID: in.PremiseID, Amount: in.Amount, Day: in.Day, Way: in.Way,
			Note: in.Note, State: ContribPending, Origin: OriginResident, CreatedBy: &u.ID, UpdatedBy: &u.ID, CreatedAt: now, UpdatedAt: now}
		if err := s.R.Contributions.Create(ctx, &c); err != nil {
			return err
		}
		if err := s.log(ctx, c, ActContribSubmitted, "", a, nil); err != nil {
			return err
		}
		return s.notifyTeam(ctx, p, c, u)
	})
	return c, err
}

// Withdraw takes back the resident's own pending "I contributed".
func (s *ProjectService) Withdraw(ctx context.Context, id, cid int64, u User, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectView)
		if err != nil {
			return err
		}
		c, err := s.contributionOf(ctx, p, cid)
		if err != nil {
			return err
		}
		if c.Origin != OriginResident || c.CreatedBy == nil || *c.CreatedBy != u.ID || c.State == ContribWithdrawn {
			return ErrNotFound
		}
		if c.State != ContribPending {
			return ErrNotPending
		}
		now := s.Now()
		c.State, c.DecidedAt, c.UpdatedBy, c.UpdatedAt = ContribWithdrawn, &now, &u.ID, now
		if err := s.R.Contributions.Update(ctx, &c); err != nil {
			return err
		}
		if err := s.log(ctx, c, ActContribWithdrawn, "", a, nil); err != nil {
			return err
		}
		return s.closeTeamMessages(ctx, p, c, u)
	})
}

// defaultStage is where the team's contribution goes when it does not pick one: the open collection, else
// the last stage not finished, else the last stage.
func defaultStage(stages []ProjectStage) ProjectStage {
	if st := openStage(stages); st != nil {
		return *st
	}
	for i := len(stages) - 1; i >= 0; i-- {
		if !stages[i].Status.Finished() {
			return stages[i]
		}
	}
	return stages[len(stages)-1]
}

// teamInput checks the team's stage and source of a contribution.
func (s *ProjectService) teamInput(ctx context.Context, p Project, in *ContributionInput, v validation) error {
	stages, err := s.R.Projects.Stages(ctx, p.ID)
	if err != nil {
		return err
	}
	if len(stages) == 0 {
		return ErrNotFound
	}
	if in.StageID == 0 {
		in.StageID = defaultStage(stages).ID
	} else if !slices.ContainsFunc(stages, func(st ProjectStage) bool { return st.ID == in.StageID }) {
		v.add("stageId", "invalid")
	}
	in.OtherName = cleanText(in.OtherName)
	switch {
	case in.PremiseID != nil && in.OtherName != "":
		v.add("source", "both")
	case in.PremiseID != nil:
		if _, err := s.R.Premises.Get(ctx, *in.PremiseID); errors.Is(err, ErrNotFound) {
			v.add("premiseId", "invalid")
		} else if err != nil {
			return err
		}
	case in.OtherName == "":
		v.add("source", "required")
	default:
		textLen(v, "otherName", in.OtherName, maxOtherSourceName, true)
	}
	checkContribution(v, in, Day(s.Now()))
	return nil
}

// Record adds a contribution the team received: confirmed at once, from any premise (also one outside the
// scope) or another source. The Money tick or an admin.
func (s *ProjectService) Record(ctx context.Context, id int64, in ContributionInput, u User, a Actor) (Contribution, error) {
	var c Contribution
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectMoney)
		if err == nil {
			err = moneyOn(p)
		}
		if err != nil {
			return err
		}
		v := validation{}
		if err := s.teamInput(ctx, p, &in, v); err != nil {
			return err
		}
		if err := v.err(); err != nil {
			return err
		}
		now := s.Now()
		c = Contribution{ProjectID: p.ID, StageID: in.StageID, PremiseID: in.PremiseID, OtherName: in.OtherName, Amount: in.Amount,
			Day: in.Day, Way: in.Way, Note: in.Note, State: ContribConfirmed, Origin: OriginTeam, CreatedBy: &u.ID, ConfirmedBy: &u.ID,
			UpdatedBy: &u.ID, CreatedAt: now, DecidedAt: &now, UpdatedAt: now}
		if err := s.R.Contributions.Create(ctx, &c); err != nil {
			return err
		}
		if err := s.log(ctx, c, ActContribRecorded, "", a, nil); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return c, err
}

// decide confirms or rejects a pending contribution.
func (s *ProjectService) decide(ctx context.Context, id, cid int64, confirm bool, reason string, u User, a Actor) (Contribution, error) {
	var c Contribution
	if !confirm {
		var err error
		if reason, err = contribReason(reason); err != nil {
			return c, err
		}
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectMoney)
		if err == nil {
			err = moneyOn(p)
		}
		if err != nil {
			return err
		}
		if c, err = s.contributionOf(ctx, p, cid); err != nil {
			return err
		}
		if c.State != ContribPending {
			return ErrNotPending
		}
		now := s.Now()
		c.ConfirmedBy, c.DecidedAt, c.UpdatedBy, c.UpdatedAt = &u.ID, &now, &u.ID, now
		action := ActContribConfirmed
		if confirm {
			c.State = ContribConfirmed
		} else {
			c.State, c.Reason, action = ContribRejected, reason, ActContribRejected
		}
		if err := s.R.Contributions.Update(ctx, &c); err != nil {
			return err
		}
		if err := s.log(ctx, c, action, reason, a, nil); err != nil {
			return err
		}
		if err := s.notifyDecision(ctx, p, c, u); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return c, err
}

// Confirm counts a pending contribution. The Money tick or an admin.
func (s *ProjectService) Confirm(ctx context.Context, id, cid int64, u User, a Actor) (Contribution, error) {
	return s.decide(ctx, id, cid, true, "", u, a)
}

// Reject turns down a pending contribution with a reason. The Money tick or an admin.
func (s *ProjectService) Reject(ctx context.Context, id, cid int64, reason string, u User, a Actor) (Contribution, error) {
	return s.decide(ctx, id, cid, false, reason, u, a)
}

// EditContribution corrects a confirmed contribution with a reason; the history keeps the version before.
// The Money tick or an admin.
func (s *ProjectService) EditContribution(ctx context.Context, id, cid int64, in ContributionInput, reason string, u User, a Actor) (Contribution, error) {
	var c Contribution
	reason, rerr := contribReason(reason)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectMoney)
		if err == nil {
			err = moneyOn(p)
		}
		if err != nil {
			return err
		}
		if c, err = s.contributionOf(ctx, p, cid); err != nil {
			return err
		}
		if c.State != ContribConfirmed {
			return ErrNotConfirmed
		}
		v := validation{}
		if in.StageID == 0 {
			in.StageID = c.StageID
		}
		if err := s.teamInput(ctx, p, &in, v); err != nil {
			return err
		}
		if rerr != nil {
			v.add("reason", "required")
		}
		if err := v.err(); err != nil {
			return err
		}
		before := c.Snapshot()
		c.StageID, c.PremiseID, c.OtherName, c.Amount, c.Day, c.Way, c.Note = in.StageID, in.PremiseID, in.OtherName, in.Amount, in.Day, in.Way, in.Note
		if snapshotEqual(c.Snapshot(), before) {
			return nil
		}
		c.UpdatedBy, c.UpdatedAt = &u.ID, s.Now()
		if err := s.R.Contributions.Update(ctx, &c); err != nil {
			return err
		}
		if err := s.log(ctx, c, ActContribUpdated, reason, a, map[string]any{"before": before}); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return c, err
}

// snapshotEqual compares two versions by value (premise ids by what they point at).
func snapshotEqual(a, b ContributionSnapshot) bool {
	if !equalPtr(a.PremiseID, b.PremiseID) {
		return false
	}
	a.PremiseID, b.PremiseID = nil, nil
	return a == b
}

// CancelContribution stops counting a confirmed contribution, with a reason. The Money tick or an admin.
func (s *ProjectService) CancelContribution(ctx context.Context, id, cid int64, reason string, u User, a Actor) (Contribution, error) {
	var c Contribution
	reason, err := contribReason(reason)
	if err != nil {
		return c, err
	}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectMoney)
		if err == nil {
			err = moneyOn(p)
		}
		if err != nil {
			return err
		}
		if c, err = s.contributionOf(ctx, p, cid); err != nil {
			return err
		}
		if c.State != ContribConfirmed {
			return ErrNotConfirmed
		}
		c.State, c.Reason, c.UpdatedBy, c.UpdatedAt = ContribCancelled, reason, &u.ID, s.Now()
		if err := s.R.Contributions.Update(ctx, &c); err != nil {
			return err
		}
		if err := s.log(ctx, c, ActContribCancelled, reason, a, nil); err != nil {
			return err
		}
		if err := s.notifyCancelled(ctx, p, c); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return c, err
}

// Contributions lists a project's contributions (withdrawn ones left out unless asked for) for the Money and
// Project team and admins.
func (s *ProjectService) Contributions(ctx context.Context, id int64, f ContributionFilter, u User) ([]Contribution, int, error) {
	p, _, err := s.authorize(ctx, id, u, OpMoneyView)
	if err == nil {
		err = moneyOn(p)
	}
	if err != nil {
		return nil, 0, err
	}
	f.ProjectID, f.ProjectIDs, f.CreatedBy, f.Origin = p.ID, nil, 0, ""
	if len(f.States) == 0 {
		f.States = []ContributionState{ContribPending, ContribConfirmed, ContribRejected, ContribCancelled}
	}
	return s.R.Contributions.List(ctx, f)
}

// ContributionHistory returns one contribution with every version of it, for the Money and Project team and
// admins.
func (s *ProjectService) ContributionHistory(ctx context.Context, id, cid int64, u User) (Contribution, []ContributionEvent, error) {
	p, _, err := s.authorize(ctx, id, u, OpMoneyView)
	if err == nil {
		err = moneyOn(p)
	}
	if err != nil {
		return Contribution{}, nil, err
	}
	c, err := s.contributionOf(ctx, p, cid)
	if err != nil {
		return c, nil, err
	}
	evs, err := s.R.Contributions.Events(ctx, c.ID)
	return c, evs, err
}

// ContributionQueueItem is a pending contribution with its project.
type ContributionQueueItem struct {
	Contribution
	Project Project
	Stage   ProjectStage
}

// confirmable returns the projects of u's confirmation queue. In the admin panel (u holds projects.manage) it is every project
// collecting money without an active Money member — the projects whose "I contributed" the bot sends to the admins
// (owner's decision), finished ones included. In the cabinet (u as CabinetUser gives it) it is the projects of the
// person's Money ticks that are not finished. An admin still confirms any project's contributions from its page.
func (s *ProjectService) confirmable(ctx context.Context, u User) ([]int64, error) {
	ids := []int64{}
	if u.Status != StatusActive {
		return ids, nil
	}
	if u.Can(PermProjectsManage) {
		all, _, err := s.R.Projects.List(ctx, ProjectFilter{})
		if err != nil {
			return nil, err
		}
		for _, p := range all {
			if !p.CollectionOn {
				continue
			}
			money, err := s.moneyMembers(ctx, p)
			if err != nil {
				return nil, err
			}
			if len(money) == 0 {
				ids = append(ids, p.ID)
			}
		}
		return ids, nil
	}
	teams, err := s.R.Projects.TeamOf(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	for id, perms := range teams {
		if !perms.Money {
			continue
		}
		p, err := s.R.Projects.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if p.CollectionOn && !p.Status.Finished() {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// CanConfirm reports whether u may confirm contributions from the queue: holders of projects.manage, and people
// with the Money tick in a project that is not finished.
func (s *ProjectService) CanConfirm(ctx context.Context, u User) (bool, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return false, err
	}
	if u.Can(PermProjectsManage) {
		return true, nil
	}
	ids, err := s.confirmable(ctx, u)
	return len(ids) > 0, err
}

// Queue returns the pending contributions u may confirm, oldest first.
func (s *ProjectService) Queue(ctx context.Context, u User) ([]ContributionQueueItem, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return nil, err
	}
	ids, err := s.confirmable(ctx, u)
	if err != nil {
		return nil, err
	}
	list, _, err := s.R.Contributions.List(ctx, ContributionFilter{ProjectIDs: ids, States: []ContributionState{ContribPending},
		OldestFirst: true, Limit: queueLimit})
	if err != nil {
		return nil, err
	}
	out := make([]ContributionQueueItem, 0, len(list))
	projects := map[int64]Project{}
	stages := map[int64][]ProjectStage{}
	for _, c := range list {
		p, ok := projects[c.ProjectID]
		if !ok {
			if p, err = s.R.Projects.Get(ctx, c.ProjectID); err != nil {
				return nil, err
			}
			projects[p.ID] = p
			if stages[p.ID], err = s.R.Projects.Stages(ctx, p.ID); err != nil {
				return nil, err
			}
		}
		it := ContributionQueueItem{Contribution: c, Project: p}
		for _, st := range stages[p.ID] {
			if st.ID == c.StageID {
				it.Stage = st
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// QueueCount counts the pending contributions u may confirm, as Queue would list them without its limit
// (0 while the module is off).
func (s *ProjectService) QueueCount(ctx context.Context, u User) (int, error) {
	if s.Modules.Require(ctx, ProjectsCode) != nil {
		return 0, nil
	}
	ids, err := s.confirmable(ctx, u)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	_, n, err := s.R.Contributions.List(ctx, ContributionFilter{ProjectIDs: ids, States: []ContributionState{ContribPending}, Limit: 1})
	return n, err
}
