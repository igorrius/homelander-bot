package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Projects in the bot (§9.1): /projects lists the running projects, a project's card shows what the cabinet's
// project page shows the person, and its buttons start the dialogs (project_dialogs.go).

const (
	botListLimit = 20 // projects in /projects
	botMineLimit = 5  // own contributions on a card
)

// botAccess is what u is to p in the bot. The bot sees a person as they are (admins keep their rights there, so
// they get every team button), and an admin also as the resident the cabinet makes of them (§8), so their own homes
// and "I contributed" are there too.
func (s *ProjectService) botAccess(ctx context.Context, p Project, u User) (ProjectAccess, error) {
	acc, err := s.access(ctx, p, u)
	acc.Resident = acc.Resident || acc.Admin
	return acc, err
}

// botVisible reports whether the bot shows p to the person: published projects they can see. Drafts are never in
// the bot, also not for admins and the team: it is for running projects.
func botVisible(p Project, acc ProjectAccess) bool { return p.Published() && acc.CanView(p) }

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n-1])) + "…"
}

// say sends m to a private chat at once (not through the outbox: dialogs need the message id, login links are
// secrets).
func (s *ProjectService) say(ctx context.Context, messenger, chatID string, m OutMessage) (SentMessage, error) {
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return SentMessage{}, err
	}
	return ms.Send(ctx, Destination{ChatID: chatID}, m)
}

// progressShort is a project's progress in a few words: "stages 2 of 5", "40%", or "" when only the status says it.
func (s *ProjectService) progressShort(loc string, d ProjectDetail) string {
	pr := d.Progress()
	switch {
	case pr == nil:
		return ""
	case pr.FromStages:
		return s.t(loc, "notify.projects.card.stagesShort", map[string]any{"Done": pr.Done, "Total": pr.Total})
	}
	return strconv.Itoa(pr.Percent) + "%"
}

// listMessage is /projects: the running published projects u can see, one button each.
func (s *ProjectService) listMessage(ctx context.Context, u User, loc string) (OutMessage, error) {
	yes := true
	list, _, err := s.R.Projects.List(ctx, ProjectFilter{Statuses: tabStatuses(ProjectTabActive), Published: &yes, Limit: 500})
	if err != nil {
		return OutMessage{}, err
	}
	m := OutMessage{Text: s.t(loc, "notify.projects.card.listTitle", nil), Keyboard: [][]LinkButton{}}
	for _, p := range list {
		acc, err := s.botAccess(ctx, p, u)
		if err != nil {
			return m, err
		}
		if !botVisible(p, acc) {
			continue
		}
		d := ProjectDetail{Project: p}
		if d.Stages, err = s.R.Projects.Stages(ctx, p.ID); err != nil {
			return m, err
		}
		parts := []string{cut(p.Title, 40)}
		if pr := s.progressShort(loc, d); pr != "" {
			parts = append(parts, pr)
		}
		parts = append(parts, s.t(loc, "notify.projects.status.state."+string(p.Status), nil))
		m.Keyboard = append(m.Keyboard, []LinkButton{{Text: "🏗 " + strings.Join(parts, " · "), Data: projButton("o", p.ID)}})
		if len(m.Keyboard) == botListLimit {
			break
		}
	}
	if len(m.Keyboard) == 0 {
		m.Text = s.t(loc, "notify.projects.card.listEmpty", nil)
	}
	return m, nil
}

// OnCommand answers /projects with the running projects the person can see.
func (s *ProjectService) OnCommand(ctx context.Context, messenger, fromExternalID, chatID string) (bool, error) {
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil || !on || s.I18n == nil {
		return false, err
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if u.Status != StatusActive {
		return false, nil
	}
	m, err := s.listMessage(ctx, u, s.userLoc(ctx, u))
	if err != nil {
		return false, err
	}
	_, err = s.say(ctx, messenger, chatID, m)
	return err == nil, err
}

// InMenuFor says whether /projects is in the person's menu: while the module is on, for whoever sees the cabinet.
func (s *ProjectService) InMenuFor(ctx context.Context, u User) bool {
	if !SeesCabinet(u) {
		return false
	}
	on, err := s.Modules.Enabled(ctx, ProjectsCode)
	return err == nil && on
}

// premiseText names a premise: "House 1, apt 17".
func (s *ProjectService) premiseText(ctx context.Context, loc string, id int64) (string, error) {
	return s.sourceText(ctx, loc, Contribution{PremiseID: &id})
}

// noticeMessage is a short text with a button back to the project's card (none without a project).
func (s *ProjectService) noticeMessage(loc, text string, projectID int64) OutMessage {
	m := OutMessage{Text: text, Keyboard: [][]LinkButton{}}
	if projectID > 0 {
		m.Keyboard = [][]LinkButton{{{Text: s.t(loc, "notify.projects.card.back", nil), Data: projButton("o", projectID)}}}
	}
	return m
}

// payKey is the text key of a way to pay's name on the card ("other" is a plural word in the translations).
func payKey(w PayWayKind) string {
	if w == PayOther {
		return "notify.projects.card.pay.misc"
	}
	return "notify.projects.card.pay." + string(w)
}

// payWayLines are the ways to pay as the card shows them: jars as links, IBANs as copyable text.
func (s *ProjectService) payWayLines(loc string, ways []PayWay) []string {
	var out []string
	for _, w := range ways {
		name := "<b>" + esc(s.t(loc, payKey(w.Kind), nil)) + "</b>"
		switch w.Kind {
		case PayJar:
			link := esc(w.URL)
			if webURL(w.URL, false) {
				link = `<a href="` + esc(w.URL) + `">` + esc(w.URL) + `</a>`
			}
			out = append(out, "• "+name+": "+link)
		case PayAccount:
			line := "• " + name + ": " + esc(w.Recipient)
			if w.IBAN != "" {
				line += "\n   " + esc(s.t(loc, "notify.projects.card.pay.iban", nil)) + ": <code>" + esc(w.IBAN) + "</code>"
			}
			if w.Purpose != "" {
				line += "\n   " + esc(s.t(loc, "notify.projects.card.pay.purpose", nil)) + ": " + esc(w.Purpose)
			}
			out = append(out, line)
		default:
			out = append(out, "• "+name+": "+esc(w.Text))
		}
	}
	return out
}

// closeable are the stages a Work member may close: shown ones neither Done nor Cancelled.
func closeable(d ProjectDetail) []ProjectStage {
	out := []ProjectStage{}
	for _, st := range d.VisibleStages() {
		if !st.Status.Finished() {
			out = append(out, st)
		}
	}
	return out
}

// mineLines are the person's own part of the collection: the suggestion and what each counted home gave, and
// their own "I contributed" with states.
func (s *ProjectService) mineLines(ctx context.Context, loc, currency string, d ProjectDetail) ([]string, error) {
	money := func(v int64) string { return FormatMoney(loc, currency, v) }
	var out []string
	for _, pp := range d.Money.Premises {
		if !pp.Counted || (pp.Suggested == nil && pp.Contributed == 0) {
			continue
		}
		name, err := s.premiseText(ctx, loc, pp.PremiseID)
		if err != nil {
			return nil, err
		}
		data := map[string]any{"Premise": esc(name), "Contributed": money(pp.Contributed)}
		key := "notify.projects.card.contributedBy"
		if pp.Suggested != nil {
			data["Suggested"] = money(*pp.Suggested)
			key = "notify.projects.card.suggestedOnly"
			if pp.Contributed > 0 {
				key = "notify.projects.card.suggested"
			}
		}
		out = append(out, s.t(loc, key, data))
	}
	if len(d.Money.Submissions) > 0 {
		out = append(out, "<b>"+esc(s.t(loc, "notify.projects.card.mine", nil))+"</b>")
	}
	for i, c := range d.Money.Submissions {
		if i == botMineLimit {
			break
		}
		src, err := s.sourceText(ctx, loc, c)
		if err != nil {
			return nil, err
		}
		day, _ := ParseDay(c.Day)
		state := s.t(loc, "notify.projects.card.state."+string(c.State), map[string]any{"Reason": esc(c.Reason)})
		out = append(out, "• "+money(c.Amount)+" · "+esc(src)+" · "+day.Format("02.01")+" — "+state)
	}
	return out, nil
}

// pollLines are the project's linked polls (the polls module on, drafts left out) and a Vote button for each that
// takes votes: the polls module's own, which sends a fresh ballot.
func (s *ProjectService) pollLines(ctx context.Context, loc string, p Project) ([]string, [][]LinkButton, error) {
	if len(p.PollIDs) == 0 {
		return nil, nil, nil
	}
	if on, err := s.Modules.Enabled(ctx, PollsCode); err != nil || !on {
		return nil, nil, err
	}
	var lines []string
	var kb [][]LinkButton
	for _, id := range p.PollIDs {
		pl, err := s.R.Polls.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, nil, err
		}
		if pl.State == PollDraft {
			continue
		}
		lines = append(lines, s.t(loc, "notify.projects.card.poll", map[string]any{"Question": esc(pl.Question)}))
		if pl.AcceptsVotes(s.Now()) {
			kb = append(kb, []LinkButton{{Text: s.t(loc, "notify.projects.card.vote", map[string]any{"Question": cut(pl.Question, 40)}),
				Data: pollButton("o", pl.ID, "", 0, 0)}})
		}
	}
	return lines, kb, nil
}

// card is project id as the person sees it in the bot, with the buttons for what they may do. A project that is
// missing, a draft or not theirs to see gets one polite text, so the bot tells nothing about it.
func (s *ProjectService) card(ctx context.Context, u User, loc string, id int64) (OutMessage, error) {
	unavailable := OutMessage{Text: s.t(loc, "notify.projects.start.unavailable", nil), Keyboard: [][]LinkButton{}}
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil {
		return OutMessage{}, err
	} else if !on {
		return OutMessage{Text: s.t(loc, "notify.projects.bot.off", nil), Keyboard: [][]LinkButton{}}, nil
	}
	p, err := s.R.Projects.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return unavailable, nil
	} else if err != nil {
		return OutMessage{}, err
	}
	acc, err := s.botAccess(ctx, p, u)
	if err != nil {
		return OutMessage{}, err
	}
	if u.Status != StatusActive || !botVisible(p, acc) {
		return unavailable, nil
	}
	d, err := s.detail(ctx, p, acc)
	if err != nil {
		return OutMessage{}, err
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return OutMessage{}, err
	}
	scope, err := s.ScopeText(ctx, loc, p)
	if err != nil {
		return OutMessage{}, err
	}
	money := func(v int64) string { return FormatMoney(loc, set.Currency, v) }
	lines := []string{"🏗 <b>" + esc(p.Title) + "</b>", esc(scope) + " · " + s.statusWord(loc, p.Status)}
	if p.Summary != "" {
		lines = append(lines, esc(p.Summary))
	}
	var body []string
	if pr := d.Progress(); pr != nil {
		key, data := "notify.projects.status.percent", map[string]any(nil)
		if pr.FromStages {
			key, data = "notify.projects.status.stages", map[string]any{"Done": pr.Done, "Total": pr.Total}
		}
		body = append(body, s.t(loc, key, data)+"  "+bar(pr.Percent)+" "+strconv.Itoa(pr.Percent)+"%")
	}
	if now := closeable(d); len(now) > 0 && !p.Status.Finished() {
		body = append(body, s.t(loc, "notify.projects.card.now", map[string]any{"Stage": esc(now[0].Title),
			"Status": s.t(loc, "notify.projects.status.state."+string(now[0].Status), nil)}))
	}
	moneyLines, open, collecting := s.moneyLines(loc, set.Currency, d)
	body = append(body, moneyLines...)
	if open != "" {
		body = append(body, open)
	}
	if d.Money.SeesMoney && d.Money.Totals.PendingCount > 0 {
		body = append(body, s.t(loc, "notify.projects.card.pending", map[string]any{"N": d.Money.Totals.PendingCount,
			"Amount": money(d.Money.Totals.Pending)}))
	}
	if p.ExpensesOn {
		body = append(body, s.t(loc, "notify.projects.status.spent", map[string]any{"Spent": money(d.SpentTotal)}))
	}
	if b, ok := d.Balance(); ok {
		body = append(body, s.t(loc, "notify.projects.status.balance", map[string]any{"Balance": money(b)}))
	}
	if len(body) > 0 {
		lines = append(lines, "")
		lines = append(lines, body...)
	}
	if collecting && len(p.PayWays) > 0 {
		lines = append(lines, "", "<b>"+esc(s.t(loc, "notify.projects.card.howToPay", nil))+"</b>")
		lines = append(lines, s.payWayLines(loc, p.PayWays)...)
	}
	if p.CollectionOn {
		mine, err := s.mineLines(ctx, loc, set.Currency, d)
		if err != nil {
			return OutMessage{}, err
		}
		if len(mine) > 0 {
			lines = append(lines, "")
			lines = append(lines, mine...)
		}
	}
	polls, voteRows, err := s.pollLines(ctx, loc, p)
	if err != nil {
		return OutMessage{}, err
	}
	if len(polls) > 0 {
		lines = append(lines, "")
		lines = append(lines, polls...)
	}
	kb := [][]LinkButton{}
	if d.Money.CanContribute {
		kb = append(kb, []LinkButton{{Text: s.t(loc, "notify.projects.status.contribute", nil), Data: projButton("d", "c", p.ID)}})
	}
	if p.CollectionOn {
		for _, c := range d.Money.Submissions {
			if c.State != ContribPending || c.PremiseID == nil {
				continue
			}
			name, err := s.premiseText(ctx, loc, *c.PremiseID)
			if err != nil {
				return OutMessage{}, err
			}
			kb = append(kb, []LinkButton{{Text: s.t(loc, "notify.projects.card.withdraw", map[string]any{"Amount": money(c.Amount), "Premise": name}),
				Data: projButton("w", p.ID, c.ID)}})
		}
	}
	kb = append(kb, voteRows...)
	if p.CollectionOn && d.Money.Totals.PendingCount > 0 && acc.Can(p, OpProjectMoney) == nil {
		kb = append(kb, []LinkButton{{Text: s.t(loc, "notify.projects.card.toConfirm", map[string]any{"N": d.Money.Totals.PendingCount}),
			Data: projButton("q", p.ID)}})
	}
	kb = append(kb, s.teamRows(loc, d)...)
	if s.ReportButtons && len(acc.ReportLevels(p)) > 0 {
		kb = append(kb, reportRow(s.I18n, loc, ReportProject, p.ID, acc.CanPostReport(p) == nil && len(p.LabelIDs) > 0))
	}
	kb = append(kb, []LinkButton{{Text: s.t(loc, "notify.projects.card.cabinet", nil), Data: projButton("k", p.ID)},
		{Text: s.t(loc, "notify.projects.card.list", nil), Data: projButton("l")}})
	return OutMessage{HTML: true, Text: strings.Join(lines, "\n"), Keyboard: kb}, nil
}

// teamRows are the team's buttons by the person's ticks (admins: all), only while the project runs. Everyone else
// never sees them; each press checks the permission again.
func (s *ProjectService) teamRows(loc string, d ProjectDetail) [][]LinkButton {
	p, acc := d.Project, d.Access
	if p.Status.Finished() {
		return nil
	}
	btn := func(key, code string) LinkButton {
		return LinkButton{Text: s.t(loc, key, nil), Data: projButton("d", code, p.ID)}
	}
	var rows [][]LinkButton
	var money []LinkButton
	if p.CollectionOn && acc.Can(p, OpProjectMoney) == nil {
		money = append(money, btn("notify.projects.card.record", "r"))
	}
	if p.ExpensesOn && acc.Can(p, OpExpenses) == nil {
		money = append(money, btn("notify.projects.card.expense", "e"))
	}
	if len(money) > 0 {
		rows = append(rows, money)
	}
	if acc.Can(p, OpStageStatus) == nil && len(closeable(d)) > 0 {
		rows = append(rows, []LinkButton{btn("notify.projects.card.close", "s")})
	}
	if acc.Can(p, OpProjectEdit) == nil {
		row := []LinkButton{btn("notify.projects.card.post", "p")}
		if p.CollectionOn {
			key := "notify.projects.card.openCollection"
			if d.Money.Open != nil {
				key = "notify.projects.card.closeCollection"
			}
			row = append(row, btn(key, "g"))
		}
		rows = append(rows, row)
	}
	return rows
}

// OnStart answers the deep link "project_<id>" of a status message's buttons (§9.1): the project's card, sent at
// once. A person the bot does not know gets the bot's usual /start (false).
func (s *ProjectService) OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error) {
	raw, ok := strings.CutPrefix(payload, "project_")
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || id <= 0 {
		return false, nil
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if u.Status != StatusActive || s.I18n == nil {
		return false, nil
	}
	m, err := s.card(ctx, u, s.userLoc(ctx, u), id)
	if err != nil {
		return false, err
	}
	_, err = s.say(ctx, messenger, chatID, m)
	return err == nil, err
}

// loginLink sends a one-time login link to the project's cabinet page at once (§9: never through the outbox, the
// token would wait there for 30 days).
func (s *ProjectService) loginLink(ctx context.Context, messenger, chatID string, u User, loc string, id int64) (ButtonReply, error) {
	toast := func(key string) (ButtonReply, error) { return ButtonReply{Keep: true, Toast: s.t(loc, key, nil)}, nil }
	p, err := s.R.Projects.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return toast("notify.projects.start.unavailable")
	} else if err != nil {
		return ButtonReply{}, err
	}
	if _, _, err := s.authorize(ctx, id, CabinetUser(u), OpProjectView); err != nil || !p.Published() || s.LoginLink == nil {
		return toast("notify.projects.start.unavailable")
	}
	link, err := s.LoginLink(ctx, u.ID, "/my/projects/"+strconv.FormatInt(p.ID, 10))
	if errors.Is(err, ErrRateLimited) {
		return toast("notify.projects.start.tooMany")
	} else if err != nil {
		return ButtonReply{}, err
	}
	text := s.t(loc, "notify.projects.start.open", map[string]any{"Project": p.Title})
	if _, err := s.say(ctx, messenger, chatID, linkMessage(text, s.t(loc, "notify.projects.result.button", nil), link)); err != nil {
		return ButtonReply{}, err
	}
	return ButtonReply{Keep: true}, nil
}

func cardReply(m OutMessage, toast string) ButtonReply {
	return ButtonReply{Text: m.Text, HTML: m.HTML, Keyboard: m.Keyboard, Toast: toast}
}

// withdraw asks before taking back one's own pending "I contributed" (ask) or takes it back.
func (s *ProjectService) withdraw(ctx context.Context, u User, loc string, b projPress, ask bool) (ButtonReply, error) {
	back := func(toastKey string) (ButtonReply, error) {
		m, err := s.card(ctx, u, loc, b.ProjectID)
		return cardReply(m, s.t(loc, toastKey, nil)), err
	}
	c, err := s.R.Contributions.Get(ctx, b.Arg)
	if errors.Is(err, ErrNotFound) || (err == nil && (c.ProjectID != b.ProjectID || c.CreatedBy == nil || *c.CreatedBy != u.ID ||
		c.Origin != OriginResident)) {
		return back("notify.projects.bot.gone")
	} else if err != nil {
		return ButtonReply{}, err
	}
	if c.State != ContribPending {
		return back("notify.projects.bot.alreadyDecided")
	}
	if ask {
		set, err := s.Settings(ctx)
		if err != nil {
			return ButtonReply{}, err
		}
		src, err := s.sourceText(ctx, loc, c)
		if err != nil {
			return ButtonReply{}, err
		}
		return ButtonReply{Text: s.t(loc, "notify.projects.card.withdrawAsk", map[string]any{"Amount": FormatMoney(loc, set.Currency, c.Amount),
			"Premise": src}), Keyboard: [][]LinkButton{{{Text: s.t(loc, "notify.projects.card.withdrawYes", nil), Data: projButton("W", b.ProjectID, c.ID)},
			{Text: s.t(loc, "notify.projects.card.withdrawNo", nil), Data: projButton("o", b.ProjectID)}}}}, nil
	}
	err = s.Withdraw(ctx, b.ProjectID, c.ID, CabinetUser(u), Actor{UserID: &u.ID})
	switch {
	case errors.Is(err, ErrNotPending):
		return back("notify.projects.bot.alreadyDecided")
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, ErrResidentsOnly):
		return back("notify.projects.bot.gone")
	case err != nil:
		return ButtonReply{}, err
	}
	return back("notify.projects.card.withdrawn")
}

// BusyText is what a message shows while a press saves something (the poll ballot's way): nothing for presses that
// only change what it shows.
func (s *ProjectService) BusyText(ctx context.Context, messenger, fromExternalID, data string) string {
	b, ok := parseProjButton(data)
	saves := b.Op == "W" || (b.Op == "a" && slices.Contains([]string{"ok", "pin"}, b.Value))
	if !ok || s.I18n == nil || !saves {
		return ""
	}
	loc := s.locale(ctx)
	if u, err := s.botUser(ctx, messenger, fromExternalID); err == nil {
		loc = s.userLoc(ctx, u)
	}
	return s.t(loc, "bot.busy.save", nil)
}

// onProjectButton answers the presses under the bot's project screens.
func (s *ProjectService) onProjectButton(ctx context.Context, messenger, fromExternalID, messageID, data string) (ButtonReply, error) {
	b, ok := parseProjButton(data)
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
	if u.Status != StatusActive {
		return toast("notify.projects.bot.noAccess")
	}
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil {
		return ButtonReply{}, err
	} else if !on {
		return toast("notify.projects.bot.off")
	}
	switch b.Op {
	case "l":
		m, err := s.listMessage(ctx, u, loc)
		return cardReply(m, ""), err
	case "o":
		m, err := s.card(ctx, u, loc, b.ProjectID)
		return cardReply(m, ""), err
	case "k":
		return s.loginLink(ctx, messenger, fromExternalID, u, loc, b.ProjectID)
	case "w", "W":
		return s.withdraw(ctx, u, loc, b, b.Op == "w")
	case "q":
		return s.queueView(ctx, u, loc, b.ProjectID)
	}
	s.dialogMu.Lock()
	defer s.dialogMu.Unlock()
	if b.Op == "d" {
		return s.beginDialog(ctx, messenger, fromExternalID, messageID, u, loc, dialogCodes[b.Code], b.ProjectID)
	}
	return s.pressDialog(ctx, messenger, fromExternalID, messageID, u, loc, b)
}

// pendingOf is the project's pending contributions, oldest first: the first one and how many there are.
func (s *ProjectService) pendingOf(ctx context.Context, projectID int64) (*Contribution, int, error) {
	list, n, err := s.R.Contributions.List(ctx, ContributionFilter{ProjectID: projectID, States: []ContributionState{ContribPending},
		OldestFirst: true, Limit: 1})
	if err != nil || len(list) == 0 {
		return nil, n, err
	}
	return &list[0], n, nil
}

// queueView is the card's To confirm: the project's oldest pending contribution with step 2's Confirm / Reject, so a
// decision here is the same as under the team's notification (the resident's result, the other messages closed).
// The Money tick or an admin, as the cabinet's To confirm.
func (s *ProjectService) queueView(ctx context.Context, u User, loc string, pid int64) (ButtonReply, error) {
	toCard := func(key string) (ButtonReply, error) {
		m, err := s.card(ctx, u, loc, pid)
		return cardReply(m, s.t(loc, key, nil)), err
	}
	p, _, err := s.authorize(ctx, pid, u, OpProjectMoney)
	if err == nil {
		err = moneyOn(p)
	}
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, ErrProjectFinished), errors.Is(err, ErrCollectionOff):
		return toCard("notify.projects.bot.noAccess")
	case err != nil:
		return ButtonReply{}, err
	}
	c, n, err := s.pendingOf(ctx, pid)
	if err != nil {
		return ButtonReply{}, err
	}
	if c == nil {
		return toCard("notify.projects.card.nothingToConfirm")
	}
	text, err := s.teamText(ctx, loc, p, *c)
	if err != nil {
		return ButtonReply{}, err
	}
	return ButtonReply{Text: text + "\n\n" + s.t(loc, "notify.projects.card.queueLeft", map[string]any{"N": n}),
		Keyboard: [][]LinkButton{{{Text: s.t(loc, "notify.projects.contribution.confirm", nil), Data: contribButton("c", c.ID)},
			{Text: s.t(loc, "notify.projects.contribution.reject", nil), Data: contribButton("r", c.ID)}},
			{{Text: s.t(loc, "notify.projects.card.back", nil), Data: projButton("o", pid)}}}}, nil
}

// queueNav is the row under a decided contribution: the next one waiting in the project for someone who may confirm,
// and the project's card (a published project only).
func (s *ProjectService) queueNav(ctx context.Context, loc string, p Project, u User) ([][]LinkButton, error) {
	row := []LinkButton{}
	if _, _, err := s.authorize(ctx, p.ID, u, OpProjectMoney); err == nil && p.CollectionOn {
		_, n, err := s.pendingOf(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			row = append(row, LinkButton{Text: s.t(loc, "notify.projects.card.next", map[string]any{"N": n}), Data: projButton("q", p.ID)})
		}
	}
	if p.Published() {
		row = append(row, LinkButton{Text: s.t(loc, "notify.projects.card.back", nil), Data: projButton("o", p.ID)})
	}
	if len(row) == 0 {
		return [][]LinkButton{}, nil
	}
	return [][]LinkButton{row}, nil
}
