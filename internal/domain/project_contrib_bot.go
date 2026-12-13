package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Contributions in the bot (§9, step 2 only): the Money team (or the admins when the project has no Money
// member) gets each new "I contributed" with Confirm / Reject; the resident gets the result. Every decision,
// in the bot or the cabinet, turns the team's messages into the outcome without buttons.

// ReasonWaitTime is how long the bot takes a team member's next private text as a reject reason.
const ReasonWaitTime = 10 * time.Minute

const contribButtonPrefix = "prc:"

// contribButton is the data of a button under a team message: c confirm, r reject (asks the reason), x back.
func contribButton(op string, id int64) string {
	return contribButtonPrefix + op + ":" + strconv.FormatInt(id, 10)
}

func parseContribButton(data string) (string, int64, bool) {
	rest, ok := strings.CutPrefix(data, contribButtonPrefix)
	if !ok {
		return "", 0, false
	}
	op, raw, ok := strings.Cut(rest, ":")
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || (op != "c" && op != "r" && op != "x") {
		return "", 0, false
	}
	return op, id, true
}

// moneySigns are the signs of the usual currencies; others show their code.
var moneySigns = map[string]string{"UAH": "₴", "USD": "$", "EUR": "€", "PLN": "zł", "GBP": "£"}

// FormatMoney shows minor units in a language: "12 500,50 ₴" in Ukrainian, "12,500.50 ₴" in English; whole
// amounts without kopecks.
func FormatMoney(loc, currency string, minor int64) string {
	group, point := ",", "."
	if loc != "en" {
		group, point = " ", ","
	}
	neg := minor < 0
	if neg {
		minor = -minor
	}
	whole := strconv.FormatInt(minor/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(group)
		}
		b.WriteRune(r)
	}
	out := b.String()
	if cents := minor % 100; cents != 0 {
		out += point + strconv.FormatInt(100+cents, 10)[1:]
	}
	if neg {
		out = "-" + out
	}
	sign := moneySigns[currency]
	if sign == "" {
		sign = currency
	}
	return out + " " + sign
}

// wayKey is the text key of a way to pay ("other" is a plural word in the translations).
func wayKey(w PayWayKind) string {
	if w == PayOther {
		return "notify.projects.way.misc"
	}
	return "notify.projects.way." + string(w)
}

// userLoc is the language a person reads the bot in.
func (s *ProjectService) userLoc(ctx context.Context, u User) string {
	if s.I18n == nil {
		return "uk"
	}
	return s.I18n.Pick(u.Locale, s.locale(ctx))
}

func (s *ProjectService) t(loc, key string, data map[string]any) string {
	return s.I18n.T(loc, key, data, nil)
}

// sourceText names a contribution's source: "House 1, apt 17" or the other source's name.
func (s *ProjectService) sourceText(ctx context.Context, loc string, c Contribution) (string, error) {
	if c.PremiseID == nil {
		return c.OtherName, nil
	}
	pm, err := s.R.Premises.Get(ctx, *c.PremiseID)
	if err != nil {
		return "", err
	}
	house, err := houseName(ctx, s.R, s.I18n, loc, pm.HouseID)
	if err != nil {
		return "", err
	}
	label := PremiseLabel(s.I18n, loc, pm.Type, pm.Number)
	if house == "" {
		return label, nil
	}
	return house + ", " + label, nil
}

func (s *ProjectService) personName(ctx context.Context, id *int64) string {
	if id == nil {
		return ""
	}
	u, err := s.R.Users.Get(ctx, *id)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(u.FirstName + " " + u.LastName)
}

// teamText is a contribution as the team's message shows it, in loc.
func (s *ProjectService) teamText(ctx context.Context, loc string, p Project, c Contribution) (string, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return "", err
	}
	src, err := s.sourceText(ctx, loc, c)
	if err != nil {
		return "", err
	}
	stage := ""
	if st, err := s.stageByID(ctx, p.ID, c.StageID); err == nil && !st.Hidden {
		stage = st.Title
	}
	day, _ := ParseDay(c.Day)
	lines := []string{s.t(loc, "notify.projects.contribution.new", map[string]any{"Project": p.Title}),
		s.t(loc, "notify.projects.contribution.line", map[string]any{"Source": src, "Amount": FormatMoney(loc, set.Currency, c.Amount),
			"Way": s.t(loc, wayKey(c.Way), nil), "Day": day.Format("02.01.2006")})}
	if stage != "" {
		lines = append(lines, s.t(loc, "notify.projects.contribution.stage", map[string]any{"Stage": stage}))
	}
	if name := s.personName(ctx, c.CreatedBy); name != "" {
		lines = append(lines, s.t(loc, "notify.projects.contribution.from", map[string]any{"Name": name}))
	}
	if c.Note != "" {
		lines = append(lines, s.t(loc, "notify.projects.contribution.note", map[string]any{"Note": c.Note}))
	}
	return strings.Join(lines, "\n"), nil
}

func (s *ProjectService) stageByID(ctx context.Context, projectID, stageID int64) (ProjectStage, error) {
	stages, err := s.R.Projects.Stages(ctx, projectID)
	if err != nil {
		return ProjectStage{}, err
	}
	for _, st := range stages {
		if st.ID == stageID {
			return st, nil
		}
	}
	return ProjectStage{}, ErrNotFound
}

// outcomeText is the line a decided contribution's team message ends with.
func (s *ProjectService) outcomeText(ctx context.Context, loc string, c Contribution) string {
	name := s.personName(ctx, c.UpdatedBy)
	switch c.State {
	case ContribConfirmed:
		return s.t(loc, "notify.projects.contribution.confirmedBy", map[string]any{"Name": name})
	case ContribRejected:
		return s.t(loc, "notify.projects.contribution.rejectedBy", map[string]any{"Name": name, "Reason": c.Reason})
	case ContribWithdrawn:
		return s.t(loc, "notify.projects.contribution.withdrawn", nil)
	case ContribCancelled:
		return s.t(loc, "notify.projects.contribution.cancelled", nil)
	}
	return ""
}

func (s *ProjectService) url(path string) string { return strings.TrimRight(s.PublicURL, "/") + path }

// Where the people who confirm a project's contributions keep their queue: the team in the cabinet, the admins
// (a project without a Money member) in the admin panel (owner, 2026-12-03).
const (
	teamQueuePath  = "/my/projects?tab=queue"
	adminQueuePath = "/admin/modules/projects?tab=queue"
)

// queuePath is the To confirm a project's "I contributed" waits in: the admin panel's when it has no active Money
// member, the cabinet's otherwise.
func (s *ProjectService) queuePath(ctx context.Context, p Project) (string, error) {
	money, err := s.moneyMembers(ctx, p)
	if err != nil || len(money) > 0 {
		return teamQueuePath, err
	}
	return adminQueuePath, nil
}

// teamKeyboard is Confirm / Reject and a link to the queue at path.
func (s *ProjectService) teamKeyboard(loc string, c Contribution, path string) [][]LinkButton {
	kb := [][]LinkButton{{{Text: s.t(loc, "notify.projects.contribution.confirm", nil), Data: contribButton("c", c.ID)},
		{Text: s.t(loc, "notify.projects.contribution.reject", nil), Data: contribButton("r", c.ID)}}}
	if u := s.url(path); strings.HasPrefix(u, "https://") {
		kb = append(kb, []LinkButton{{Text: s.t(loc, "notify.projects.contribution.queue", nil), URL: u}})
	}
	return kb
}

// confirmers are the people a new "I contributed" goes to: the project's active Money members, or the active
// holders of projects.manage when it has none (§8).
func (s *ProjectService) confirmers(ctx context.Context, p Project) ([]User, error) {
	out, err := s.moneyMembers(ctx, p)
	if err != nil || len(out) > 0 {
		return out, err
	}
	active := StatusActive
	admins, _, err := s.R.Users.List(ctx, UserFilter{Permission: PermProjectsManage, Status: &active, Limit: 100})
	return admins, err
}

// moneyMembers are the project's active team members with the Money tick.
func (s *ProjectService) moneyMembers(ctx context.Context, p Project) ([]User, error) {
	team, err := s.R.Projects.Team(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	var out []User
	for _, m := range team {
		if !m.Perms.Money {
			continue
		}
		u, err := s.R.Users.Get(ctx, m.UserID)
		if errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		if u.Status == StatusActive {
			out = append(out, u)
		}
	}
	return out, nil
}

// notifyTeam sends a new "I contributed" to the people who confirm it, in the submission's transaction.
func (s *ProjectService) notifyTeam(ctx context.Context, p Project, c Contribution, _ User) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	people, err := s.confirmers(ctx, p)
	if err != nil {
		return err
	}
	path, err := s.queuePath(ctx, p)
	if err != nil {
		return err
	}
	for _, u := range people {
		loc := s.userLoc(ctx, u)
		text, err := s.teamText(ctx, loc, p, c)
		if err != nil {
			return err
		}
		if _, err := s.Notifier.SendToUser(ctx, u.ID, OutMessage{Text: text, Keyboard: s.teamKeyboard(loc, c, path)}, ContributionOriginOf(c.ID)); err != nil {
			return err
		}
	}
	return nil
}

// ContributionSent records a team message the outbox sent, so a decision can edit it.
func (s *ProjectService) ContributionSent(ctx context.Context, it OutboxItem, sent SentMessage) error {
	raw, ok := strings.CutPrefix(it.Origin, "contribution:")
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || len(it.Msg.Keyboard) == 0 || it.Msg.Edit != "" {
		return nil
	}
	return s.R.Contributions.AddMessage(ctx, ContributionMessage{ContributionID: id, Messenger: it.Messenger, To: it.To,
		MessageID: sent.ID, UserID: it.UserID, CreatedAt: s.Now()})
}

// decidedText is a team message once its contribution is decided: the contribution and the outcome.
func (s *ProjectService) decidedText(ctx context.Context, loc string, p Project, c Contribution) (string, error) {
	text, err := s.teamText(ctx, loc, p, c)
	if err != nil {
		return "", err
	}
	return text + "\n\n" + s.outcomeText(ctx, loc, c), nil
}

// closeTeamMessages turns every team message about c into its outcome, without buttons.
func (s *ProjectService) closeTeamMessages(ctx context.Context, p Project, c Contribution, _ User) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	msgs, err := s.R.Contributions.Messages(ctx, c.ID)
	if err != nil {
		return err
	}
	for _, m := range msgs {
		loc := s.locale(ctx)
		if m.UserID != nil {
			if u, err := s.R.Users.Get(ctx, *m.UserID); err == nil {
				loc = s.userLoc(ctx, u)
			}
		}
		text, err := s.decidedText(ctx, loc, p, c)
		if err != nil {
			return err
		}
		if err := s.Notifier.Edit(ctx, m.Messenger, m.To, m.MessageID, OutMessage{Text: text, Keyboard: [][]LinkButton{}},
			ContributionOriginOf(c.ID)); err != nil {
			return err
		}
	}
	return nil
}

// notifyDecision closes the team's messages and tells the resident who said "I contributed" the result.
func (s *ProjectService) notifyDecision(ctx context.Context, p Project, c Contribution, by User) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	if err := s.closeTeamMessages(ctx, p, c, by); err != nil {
		return err
	}
	key := "notify.projects.result.confirmed"
	if c.State == ContribRejected {
		key = "notify.projects.result.rejected"
	}
	return s.tellResident(ctx, p, c, key)
}

// notifyCancelled tells the resident whose "I contributed" the team had confirmed that it was cancelled, with the
// reason: it changes their result (§9). Contributions the team recorded itself have no one to tell.
func (s *ProjectService) notifyCancelled(ctx context.Context, p Project, c Contribution) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	return s.tellResident(ctx, p, c, "notify.projects.result.cancelled")
}

// tellResident sends the resident who said "I contributed" c the text key, with a link to the project.
func (s *ProjectService) tellResident(ctx context.Context, p Project, c Contribution, key string) error {
	if c.Origin != OriginResident || c.CreatedBy == nil {
		return nil
	}
	u, err := s.R.Users.Get(ctx, *c.CreatedBy)
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if u.Status != StatusActive {
		return nil
	}
	loc := s.userLoc(ctx, u)
	set, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	src, err := s.sourceText(ctx, loc, c)
	if err != nil {
		return err
	}
	text := s.t(loc, key, map[string]any{"Project": p.Title, "Amount": FormatMoney(loc, set.Currency, c.Amount), "Source": src, "Reason": c.Reason})
	m := linkMessage(text, s.t(loc, "notify.projects.result.button", nil), s.url("/my/projects/"+strconv.FormatInt(p.ID, 10)))
	_, err = s.Notifier.SendToUser(ctx, u.ID, m, ContributionOriginOf(c.ID))
	return err
}

// botUser maps a messenger account to its user.
func (s *ProjectService) botUser(ctx context.Context, messenger, externalID string) (User, error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalID)
	if err != nil {
		return User{}, err
	}
	return s.R.Users.Get(ctx, ch.UserID)
}

// OnButton answers Confirm, Reject and Cancel under a team message. The press runs the same domain call as
// the cabinet, so rules, audit and visibility are the same.
func (s *ProjectService) OnButton(ctx context.Context, messenger, fromExternalID, messageID, data string) (ButtonReply, error) {
	if strings.HasPrefix(data, projectButtonPrefix) {
		return s.onProjectButton(ctx, messenger, fromExternalID, messageID, data)
	}
	op, cid, ok := parseContribButton(data)
	if !ok {
		return ButtonReply{}, ErrNotFound
	}
	loc := s.locale(ctx)
	toast := func(key string) (ButtonReply, error) { return ButtonReply{Keep: true, Toast: s.t(loc, key, nil)}, nil }
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return toast("notify.projects.bot.noAccess")
	} else if err != nil {
		return ButtonReply{}, err
	}
	loc = s.userLoc(ctx, u)
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil {
		return ButtonReply{}, err
	} else if !on {
		return toast("notify.projects.bot.off")
	}
	c, err := s.R.Contributions.Get(ctx, cid)
	if errors.Is(err, ErrNotFound) {
		return ButtonReply{Text: s.t(loc, "notify.projects.bot.gone", nil), Keyboard: [][]LinkButton{}}, nil
	} else if err != nil {
		return ButtonReply{}, err
	}
	p, _, err := s.authorize(ctx, c.ProjectID, u, OpProjectMoney)
	if err == nil {
		err = moneyOn(p)
	}
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, ErrProjectFinished), errors.Is(err, ErrCollectionOff):
		return toast("notify.projects.bot.noAccess")
	case err != nil:
		return ButtonReply{}, err
	}
	decided := func(c Contribution) (ButtonReply, error) {
		text, err := s.decidedText(ctx, loc, p, c)
		if err != nil {
			return ButtonReply{}, err
		}
		nav, err := s.queueNav(ctx, loc, p, u)
		return ButtonReply{Text: text, Keyboard: nav}, err
	}
	if c.State != ContribPending {
		_ = s.R.Contributions.DropWait(ctx, messenger, fromExternalID)
		return decided(c)
	}
	a := Actor{UserID: &u.ID}
	switch op {
	case "c":
		c, err := s.Confirm(ctx, p.ID, c.ID, u, a)
		if errors.Is(err, ErrNotPending) {
			if c, err = s.R.Contributions.Get(ctx, cid); err != nil {
				return ButtonReply{}, err
			}
		} else if err != nil {
			return ButtonReply{}, err
		}
		return decided(c)
	case "r":
		// The bot now waits for the reason only: a dialog the person had open ends.
		if err := s.R.Projects.DropDialog(ctx, messenger, fromExternalID); err != nil {
			return ButtonReply{}, err
		}
		if err := s.R.Contributions.SetWait(ctx, ReasonWait{Messenger: messenger, ExternalID: fromExternalID, ContributionID: c.ID,
			ChatID: fromExternalID, MessageID: messageID, Until: s.Now().Add(ReasonWaitTime)}); err != nil {
			return ButtonReply{}, err
		}
		text, err := s.teamText(ctx, loc, p, c)
		if err != nil {
			return ButtonReply{}, err
		}
		return ButtonReply{Text: text + "\n\n" + s.t(loc, "notify.projects.bot.askReason", nil),
			Keyboard: [][]LinkButton{{{Text: s.t(loc, "notify.projects.bot.back", nil), Data: contribButton("x", c.ID)}}}}, nil
	default: // "x": back to Confirm / Reject
		if err := s.R.Contributions.DropWait(ctx, messenger, fromExternalID); err != nil {
			return ButtonReply{}, err
		}
		text, err := s.teamText(ctx, loc, p, c)
		if err != nil {
			return ButtonReply{}, err
		}
		path, err := s.queuePath(ctx, p)
		return ButtonReply{Text: text, Keyboard: s.teamKeyboard(loc, c, path)}, err
	}
}

// OnText takes a private text as the answer the bot waits for: a team member's reason to reject a contribution,
// or the current step of the person's dialog (§9.1); false when the bot is not waiting for one from them.
func (s *ProjectService) OnText(ctx context.Context, messenger, fromExternalID, text string) (bool, error) {
	if strings.HasPrefix(strings.TrimSpace(text), "/") {
		return false, nil
	}
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil || !on {
		return false, err
	}
	w, err := s.R.Contributions.Wait(ctx, messenger, fromExternalID, s.Now())
	if errors.Is(err, ErrNotFound) {
		if s.I18n == nil {
			return false, nil
		}
		s.dialogMu.Lock()
		defer s.dialogMu.Unlock()
		return s.typed(ctx, messenger, fromExternalID, dialogInput{Text: &text})
	} else if err != nil {
		return false, err
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if err != nil {
		return true, s.R.Contributions.DropWait(ctx, messenger, fromExternalID)
	}
	loc := s.userLoc(ctx, u)
	say := func(key string) error {
		if s.Notifier == nil {
			return nil
		}
		_, err := s.Notifier.SendPrivate(ctx, messenger, w.ChatID, OutMessage{Text: s.t(loc, key, nil)}, ContributionOriginOf(w.ContributionID))
		return err
	}
	c, err := s.R.Contributions.Get(ctx, w.ContributionID)
	if err != nil {
		return true, err
	}
	_, err = s.Reject(ctx, c.ProjectID, c.ID, text, u, Actor{UserID: &u.ID})
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		return true, say("notify.projects.bot.reasonTooLong") // the wait stays: they write it again
	case errors.Is(err, ErrNotPending):
		_ = s.R.Contributions.DropWait(ctx, messenger, fromExternalID)
		return true, say("notify.projects.bot.alreadyDecided")
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, ErrProjectFinished), errors.Is(err, ErrModuleOff),
		errors.Is(err, ErrCollectionOff):
		_ = s.R.Contributions.DropWait(ctx, messenger, fromExternalID)
		return true, say("notify.projects.bot.noAccess")
	case err != nil:
		return true, err
	}
	if err := s.R.Contributions.DropWait(ctx, messenger, fromExternalID); err != nil {
		return true, err
	}
	if s.Notifier == nil {
		return true, nil
	}
	p, err := s.R.Projects.Get(ctx, c.ProjectID)
	if err != nil {
		return true, err
	}
	if c, err = s.R.Contributions.Get(ctx, c.ID); err != nil {
		return true, err
	}
	// The message the reason was asked under shows the outcome, as the team's notifications do (the card's To
	// confirm is not one of them).
	if w.MessageID != "" {
		if text, err := s.decidedText(ctx, loc, p, c); err == nil {
			_ = s.Notifier.Edit(ctx, messenger, Destination{ChatID: w.ChatID}, w.MessageID, OutMessage{Text: text, Keyboard: [][]LinkButton{}},
				ContributionOriginOf(c.ID))
		}
	}
	nav, err := s.queueNav(ctx, loc, p, u)
	if err != nil {
		return true, err
	}
	_, err = s.Notifier.SendPrivate(ctx, messenger, w.ChatID, OutMessage{Text: s.t(loc, "notify.projects.bot.rejected", nil), Keyboard: nav},
		ContributionOriginOf(w.ContributionID))
	return true, err
}
