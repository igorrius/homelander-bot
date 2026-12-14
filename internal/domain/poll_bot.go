package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Polls in Telegram: a ballot in each voter's private chat, an announcement
// pinned in the chats of the poll's labels, results when it ends.

// userLocale is the language a person reads the bot in.
func (s *PollService) userLocale(ctx context.Context, u User) string {
	if u.Locale != "" {
		return u.Locale
	}
	return s.locale(ctx)
}

func (s *PollService) statusNames(ctx context.Context, loc string, p Poll) ([]string, error) {
	var out []string
	for _, id := range p.StatusIDs {
		st, err := s.R.Statuses.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		name := st.Names[loc]
		if name == "" {
			name = st.Code
		}
		out = append(out, strings.ToLower(name))
	}
	return out, nil
}

func (s *PollService) botURL() string {
	if s.BotURL == nil {
		return ""
	}
	return s.BotURL()
}

// announcement is a poll's chat message as it should look now.
func (s *PollService) announcement(ctx context.Context, p Poll) (OutMessage, error) {
	loc := s.locale(ctx)
	names, err := s.statusNames(ctx, loc, p)
	if err != nil {
		return OutMessage{}, err
	}
	var r PollResult
	if p.Result != nil {
		r = *p.Result
	} else if p.State == PollOpen {
		if r, err = s.Tally(ctx, p); err != nil {
			return OutMessage{}, err
		}
	}
	var res *PollResult
	if p.State == PollOpen && p.LiveResults {
		res = &r
	}
	return renderAnnouncement(s.I18n, loc, p, names, r.Cast, r.Eligible, res, s.botURL(), s.Location), nil
}

// deliver sends a fresh ballot to every voter and the pinned announcement to the chats.
func (s *PollService) deliver(ctx context.Context, p Poll) error {
	voters, err := s.Voters(ctx, p)
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(voters))
	for id := range voters {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.sendBallot(ctx, u, p, voters[id], ""); err != nil {
			return err
		}
	}
	if len(p.LabelIDs) == 0 {
		return nil
	}
	m, err := s.announcement(ctx, p)
	if err != nil {
		return err
	}
	m.Pin = true
	_, err = s.Notifier.SendToLabels(ctx, p.LabelIDs, m, PollOrigin(p.ID))
	return err
}

// ballotMessage is a person's ballot for their units: the unit's ballot when
// there is one, a chooser when there are several. header goes on top.
func (s *PollService) ballotMessage(ctx context.Context, u User, p Poll, units []PollUnit, header string) (OutMessage, error) {
	loc := s.userLocale(ctx, u)
	var m OutMessage
	if len(units) == 1 {
		ub, err := s.unitBallot(ctx, p.ID, units[0])
		if err != nil {
			return m, err
		}
		ub.ByOther = ub.Ballot != nil && ub.Ballot.CastBy != u.ID
		step := stepChoose
		if ub.Ballot != nil {
			step = stepAccepted
		}
		m = renderBallot(s.I18n, loc, p, ub, step, 0, false, s.Location)
	} else {
		var err error
		if m, err = s.chooser(ctx, loc, p, units); err != nil {
			return m, err
		}
	}
	if header != "" {
		m.Text = esc(header) + "\n\n" + m.Text
	}
	rows, err := s.reportRows(ctx, u, loc, p)
	m.Keyboard = append(m.Keyboard, rows...)
	return m, err
}

// reportRows is the report row of a poll's bot messages for u (reports design §9): 📊 Report for admins and people
// in its scope, 📣 Post report to chats for admins when the poll has labels; nothing for drafts and cancelled polls,
// or without ReportButtons.
func (s *PollService) reportRows(ctx context.Context, u User, loc string, p Poll) ([][]LinkButton, error) {
	if !s.ReportButtons || s.I18n == nil || p.State == PollDraft || p.State == PollCancelled || u.Status != StatusActive {
		return nil, nil
	}
	ok, err := s.InReportScope(ctx, p, u)
	if err != nil || !ok {
		return nil, err
	}
	return [][]LinkButton{reportRow(s.I18n, loc, ReportPoll, p.ID, u.Can(PermPollsResultsView) && len(p.LabelIDs) > 0)}, nil
}

// pollCard is a poll in the bot for someone who cannot vote in it now (it ended, or the ballot is not theirs) but
// may see its report: the question, why, the turnout and the results when they are visible, and the report row.
// false when there is nothing to show beyond the reason.
func (s *PollService) pollCard(ctx context.Context, u User, loc string, p Poll, reason string) (bool, error) {
	rows, err := s.reportRows(ctx, u, loc, p)
	if err != nil || len(rows) == 0 {
		return false, err
	}
	var r PollResult
	if p.State == PollClosed && p.Result != nil {
		r = *p.Result
	} else if r, err = s.Tally(ctx, p); err != nil {
		return false, err
	}
	lines := []string{pollHeader(p), "", turnoutLine(s.I18n, loc, p, r.Cast, r.Eligible, true)}
	if p.ResultsVisible() {
		lines = append(lines, "", resultsTable(s.I18n, loc, p, r))
	}
	lines = append(lines, "", "<i>"+esc(tr(s.I18n, loc, reason, nil))+"</i>")
	m := OutMessage{HTML: true, Text: strings.Join(lines, "\n"), Keyboard: rows}
	_, err = s.Notifier.SendToUser(ctx, u.ID, m, "poll-card:"+strconv.FormatInt(p.ID, 10))
	return err == nil, err
}

// unit reads a unit key from a button. A key from before the premises
// register ("h<house>a<n>", on messages sent before the upgrade) is mapped to
// its premise through the upgrade's own mapping.
func (s *PollService) unit(ctx context.Context, key string) (PollUnit, error) {
	if !legacyUnit.MatchString(key) {
		return ParsePollUnit(key)
	}
	id, err := s.R.Premises.LegacyUnit(ctx, key)
	if errors.Is(err, ErrNotFound) {
		return PollUnit{}, errBadUnit
	}
	return PollUnit{PremiseID: id}, err
}

// chooser asks which premise a person votes for.
func (s *PollService) chooser(ctx context.Context, loc string, p Poll, units []PollUnit) (OutMessage, error) {
	m := OutMessage{HTML: true, Text: pollHeader(p) + "\n" + tr(s.I18n, loc, "polls.until", map[string]any{"Until": pollTime(p.EndsAt, s.Location)}) +
		"\n\n" + esc(tr(s.I18n, loc, "polls.ballot.chooseUnit", nil))}
	for _, u := range units {
		ub, err := s.unitBallot(ctx, p.ID, u)
		if err != nil {
			return m, err
		}
		text := flatText(s.I18n, loc, ub)
		if ub.Ballot != nil {
			text = "✅ " + text
		}
		m.Keyboard = append(m.Keyboard, []LinkButton{{Text: text, Data: pollButton("s", p.ID, u.Key(), 0, 0)}})
	}
	return m, nil
}

func tr(t Translator, loc, key string, data map[string]any) string { return t.T(loc, key, data, nil) }

// sendBallot sends a person a fresh ballot (older ones become stale).
func (s *PollService) sendBallot(ctx context.Context, u User, p Poll, units []PollUnit, header string) error {
	if err := s.R.Polls.SupersedeBallots(ctx, p.ID, u.ID); err != nil {
		return err
	}
	m, err := s.ballotMessage(ctx, u, p, units, header)
	if err != nil {
		return err
	}
	_, err = s.Notifier.SendToUser(ctx, u.ID, m, PollOrigin(p.ID))
	return err
}

// pollOfOrigin reads the poll id of an outbox origin "poll:<id>".
func pollOfOrigin(origin string) (int64, bool) {
	raw, ok := strings.CutPrefix(origin, "poll:")
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, ok && err == nil
}

// Sent records a ballot or announcement the outbox sent, so it can be edited
// later. Messages without buttons (results, notices) are not recorded.
func (s *PollService) Sent(ctx context.Context, it OutboxItem, sent SentMessage) error {
	id, ok := pollOfOrigin(it.Origin)
	if !ok || len(it.Msg.Keyboard) == 0 || it.Msg.Edit != "" {
		return nil
	}
	m := PollMessage{PollID: id, Kind: PollMsgAnnouncement, Messenger: it.Messenger, To: it.To, MessageID: sent.ID, CreatedAt: s.Now()}
	// A ballot goes to a voter by id; the announcement reaches people through a label (LabelID set).
	if it.UserID != nil && it.LabelID == nil {
		m.Kind, m.UserID = PollMsgBallot, it.UserID
		// A ballot's buttons carry its unit; a chooser's do not.
		if b, err := parsePollButton(it.Msg.Keyboard[0][0].Data); err == nil && b.Op != "s" {
			m.Unit = b.Unit
		}
	}
	return s.R.Polls.AddMessage(ctx, &m)
}

// userOf maps a messenger account to its user; ErrNotFound when unknown.
func (s *PollService) userOf(ctx context.Context, messenger, externalID string) (User, error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalID)
	if err != nil {
		return User{}, err
	}
	return s.R.Users.Get(ctx, ch.UserID)
}

// toast keeps the ballot as it is (its buttons work again once the reason
// goes away) and says why nothing happened.
func (s *PollService) toast(loc, key string) ButtonReply {
	return ButtonReply{Keep: true, Toast: tr(s.I18n, loc, key, nil)}
}

func (s *PollService) textReply(loc, key string) ButtonReply {
	return ButtonReply{Text: esc(tr(s.I18n, loc, key, nil)), HTML: true}
}

// BusyText is what a ballot shows while a vote is stored, in the voter's
// language; presses that only change the view show nothing.
func (s *PollService) BusyText(ctx context.Context, messenger, fromExternalID, data string) string {
	b, err := parsePollButton(data)
	if err != nil || (b.Op != "v" && b.Op != "d" && b.Op != "c" && b.Op != "o") {
		return ""
	}
	loc := s.locale(ctx)
	if u, err := s.userOf(ctx, messenger, fromExternalID); err == nil {
		loc = s.userLocale(ctx, u)
	}
	return tr(s.I18n, loc, "bot.busy.vote", nil)
}

// OnButton answers a press under a ballot; what the ballot becomes keeps the report row.
func (s *PollService) OnButton(ctx context.Context, messenger, fromExternalID, messageID, data string) (ButtonReply, error) {
	r, err := s.onButton(ctx, messenger, fromExternalID, messageID, data)
	if err != nil || r.Keep || r.Text == "" || !s.ReportButtons {
		return r, err
	}
	b, berr := parsePollButton(data)
	u, uerr := s.userOf(ctx, messenger, fromExternalID)
	p, perr := s.R.Polls.Get(ctx, b.PollID)
	if berr != nil || uerr != nil || perr != nil {
		return r, nil
	}
	rows, err := s.reportRows(ctx, u, s.userLocale(ctx, u), p)
	r.Keyboard = append(r.Keyboard, rows...)
	return r, err
}

func (s *PollService) onButton(ctx context.Context, messenger, fromExternalID, messageID, data string) (ButtonReply, error) {
	b, err := parsePollButton(data)
	if err != nil {
		return ButtonReply{}, ErrNotFound
	}
	u, err := s.userOf(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return s.toast(s.locale(ctx), "polls.ballot.notEligible"), nil
	}
	if err != nil {
		return ButtonReply{}, err
	}
	loc := s.userLocale(ctx, u)
	on, err := s.Modules.Enabled(ctx, PollsCode)
	if err != nil {
		return ButtonReply{}, err
	}
	if !on {
		return s.toast(loc, "polls.ballot.off"), nil
	}
	p, err := s.R.Polls.Get(ctx, b.PollID)
	if errors.Is(err, ErrNotFound) || (err == nil && p.State == PollDraft) {
		return s.textReply(loc, "polls.ballot.stale"), nil
	}
	if err != nil {
		return ButtonReply{}, err
	}
	if stale, err := s.staleBallot(ctx, p.ID, u.ID, messageID); err != nil {
		return ButtonReply{}, err
	} else if stale {
		return s.reply(renderBallot(s.I18n, loc, p, UnitBallot{}, stepStale, 0, false, s.Location), ""), nil
	}
	units, err := s.Eligible(ctx, p, u.ID)
	if err != nil {
		return ButtonReply{}, err
	}
	unit, unitErr := s.unit(ctx, b.Unit)
	if unitErr != nil && !errors.Is(unitErr, errBadUnit) {
		return ButtonReply{}, unitErr
	}
	if !p.AcceptsVotes(s.Now()) {
		// Show a unit's vote only to someone of that unit: the button data
		// names the unit, and a ballot is secret unless the poll is open-vote.
		return s.finalReply(ctx, loc, p, unit, unitErr == nil && slices.Contains(units, unit))
	}
	if len(units) == 0 {
		return s.toast(loc, "polls.ballot.notEligible"), nil
	}
	multi := len(units) > 1
	switch b.Op {
	case "o": // from /polls: a fresh ballot message
		if err := s.sendBallot(ctx, u, p, units, ""); err != nil {
			return ButtonReply{}, err
		}
		return ButtonReply{Keep: true}, nil
	case "u":
		m, err := s.chooser(ctx, loc, p, units)
		if err != nil {
			return ButtonReply{}, err
		}
		if err := s.R.Polls.SetMessageUnit(ctx, p.ID, u.ID, messageID, ""); err != nil {
			return ButtonReply{}, err
		}
		return s.reply(m, ""), nil
	}
	if unitErr != nil || !slices.Contains(units, unit) {
		return s.toast(loc, "polls.ballot.notEligible"), nil
	}
	ub, err := s.unitBallot(ctx, p.ID, unit)
	if err != nil {
		return ButtonReply{}, err
	}
	ub.ByOther = ub.Ballot != nil && ub.Ballot.CastBy != u.ID
	view := func(step ballotStep, mask uint16, toast string) (ButtonReply, error) {
		return s.reply(renderBallot(s.I18n, loc, p, ub, step, mask, multi, s.Location), toast), nil
	}
	if b.Op == "s" && messageID != "" { // the chooser becomes this unit's ballot
		if err := s.R.Polls.SetMessageUnit(ctx, p.ID, u.ID, messageID, unit.Key()); err != nil {
			return ButtonReply{}, err
		}
	}
	switch b.Op {
	case "s", "n":
		if ub.Ballot != nil {
			return view(stepAccepted, 0, "")
		}
		return view(stepChoose, 0, "")
	case "e":
		mask := uint16(0)
		if p.Multiple && ub.Ballot != nil {
			mask = ub.Ballot.Mask
		}
		return view(stepChoose, mask, "")
	case "t":
		return view(stepChoose, b.Mask, "")
	case "v", "d", "c":
		if b.Mask == 0 {
			return ButtonReply{Keep: true, Toast: tr(s.I18n, loc, "polls.ballot.toastPick", nil)}, nil
		}
		// Someone else of the flat voted: ask before changing their vote.
		if b.Op != "c" && ub.ByOther && ub.Ballot.Mask != b.Mask {
			return view(stepConfirm, b.Mask, "")
		}
		res, err := s.Cast(ctx, p.ID, u.ID, unit, b.Mask, b.Version, ViaTelegram)
		var ve *ValidationError
		var cr *ConsentRequiredError
		switch {
		case errors.Is(err, ErrPollClosed):
			p, _ = s.R.Polls.Get(ctx, p.ID)
			return s.finalReply(ctx, loc, p, unit, true)
		case errors.Is(err, ErrForbidden):
			return s.toast(loc, "polls.ballot.notEligible"), nil
		case errors.As(err, &cr):
			// An open vote shows the flat's answer: the bot sends the consent text to agree to first.
			if _, err := s.Privacy.AskInBot(ctx, u.ID, cr.Purpose); err != nil {
				return ButtonReply{}, err
			}
			return s.toast(loc, "polls.ballot.consentFirst"), nil
		case errors.As(err, &ve):
			return ButtonReply{Keep: true, Toast: tr(s.I18n, loc, "polls.ballot.toastPick", nil)}, nil
		case err != nil:
			return ButtonReply{}, err
		}
		if ub, err = s.unitBallot(ctx, p.ID, unit); err != nil {
			return ButtonReply{}, err
		}
		ub.ByOther = ub.Ballot != nil && ub.Ballot.CastBy != u.ID
		switch {
		case res.Conflict != nil:
			return view(stepConfirm, b.Mask, tr(s.I18n, loc, "polls.ballot.toastChanged", nil))
		case !res.Changed:
			return view(stepAccepted, 0, tr(s.I18n, loc, "polls.ballot.toastSame", nil))
		}
		return view(stepAccepted, 0, tr(s.I18n, loc, "polls.ballot.toastAccepted", nil))
	}
	return ButtonReply{}, ErrNotFound
}

func (s *PollService) reply(m OutMessage, toast string) ButtonReply {
	return ButtonReply{Text: m.Text, HTML: m.HTML, Keyboard: m.Keyboard, Toast: toast}
}

// finalReply is a ballot of a poll that ended or was cancelled.
func (s *PollService) finalReply(ctx context.Context, loc string, p Poll, unit PollUnit, haveUnit bool) (ButtonReply, error) {
	ub := UnitBallot{Unit: unit}
	if haveUnit {
		var err error
		if ub, err = s.unitBallot(ctx, p.ID, unit); err != nil {
			return ButtonReply{}, err
		}
	}
	step := stepClosed
	if p.State == PollCancelled {
		step = stepCancelled
	}
	return s.reply(renderBallot(s.I18n, loc, p, ub, step, 0, false, s.Location), tr(s.I18n, loc, "polls.ended", nil)), nil
}

// staleBallot says whether messageID is a ballot of this person a newer one replaced.
func (s *PollService) staleBallot(ctx context.Context, pollID, userID int64, messageID string) (bool, error) {
	if messageID == "" {
		return false, nil
	}
	m, err := s.R.Polls.BallotMessage(ctx, pollID, userID, messageID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return m.Superseded, err
}

// OnStart answers the deep link "poll_<id>" of an announcement's Vote button
// with a fresh ballot; false for someone the bot does not know.
func (s *PollService) OnStart(ctx context.Context, messenger, fromExternalID, _ string, payload string) (bool, error) {
	raw, ok := strings.CutPrefix(payload, "poll_")
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil {
		return false, nil
	}
	u, err := s.userOf(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if on, err := s.Modules.Enabled(ctx, PollsCode); err != nil || !on {
		return false, err
	}
	loc := s.userLocale(ctx, u)
	notice := func(key string) (bool, error) {
		_, err := s.Notifier.SendToUser(ctx, u.ID, OutMessage{Text: tr(s.I18n, loc, key, nil)}, PollOrigin(id))
		return err == nil, err
	}
	p, err := s.R.Polls.Get(ctx, id)
	if errors.Is(err, ErrNotFound) || (err == nil && p.State == PollDraft) {
		return notice("polls.ballot.stale")
	}
	if err != nil {
		return false, err
	}
	// Someone who cannot vote now but may see the report gets the poll's card with 📊 Report.
	cardOr := func(key string) (bool, error) {
		if ok, err := s.pollCard(ctx, u, loc, p, key); ok || err != nil {
			return ok, err
		}
		return notice(key)
	}
	if !p.AcceptsVotes(s.Now()) {
		if p.State == PollCancelled {
			return notice("polls.ended")
		}
		return cardOr("polls.ended")
	}
	units, err := s.Eligible(ctx, p, u.ID)
	if err != nil {
		return false, err
	}
	if len(units) == 0 {
		return cardOr("polls.ballot.notEligible")
	}
	return true, s.sendBallot(ctx, u, p, units, "")
}

// OnCommand answers /polls with the open polls the person may vote in.
func (s *PollService) OnCommand(ctx context.Context, messenger, fromExternalID, _ string) (bool, error) {
	if on, err := s.Modules.Enabled(ctx, PollsCode); err != nil || !on {
		return false, err
	}
	u, err := s.userOf(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	loc := s.userLocale(ctx, u)
	open, err := s.R.Polls.Open(ctx)
	if err != nil {
		return false, err
	}
	m := OutMessage{Text: tr(s.I18n, loc, "polls.list.title", nil)}
	for _, p := range open {
		if !p.AcceptsVotes(s.Now()) {
			continue
		}
		units, err := s.Eligible(ctx, p, u.ID)
		if err != nil {
			return false, err
		}
		if len(units) == 0 {
			continue
		}
		q := p.Question
		if utf8.RuneCountInString(q) > 60 {
			q = string([]rune(q)[:59]) + "…"
		}
		m.Keyboard = append(m.Keyboard, []LinkButton{{Text: "📊 " + q, Data: pollButton("o", p.ID, "", 0, 0)}})
	}
	if len(m.Keyboard) == 0 {
		m.Text = tr(s.I18n, loc, "polls.list.empty", nil)
	}
	_, err = s.Notifier.SendToUser(ctx, u.ID, m, "polls-list")
	return err == nil, err
}

// InMenuFor says whether /polls is in the person's menu: while the module is on, for a resident or a holder of
// polls.results.view.
func (s *PollService) InMenuFor(ctx context.Context, u User) bool {
	if !u.Resident() && !u.Can(PermPollsResultsView) {
		return false
	}
	on, err := s.Modules.Enabled(ctx, PollsCode)
	return err == nil && on
}

// finish turns a closed or cancelled poll's messages into their final state:
// announcements edited and unpinned, results (or the notice) posted to the
// chats, every current ballot edited.
func (s *PollService) finish(ctx context.Context, p Poll) error {
	origin := PollOrigin(p.ID)
	ann, err := s.announcement(ctx, p)
	if err != nil {
		return err
	}
	msgs, err := s.R.Polls.Messages(ctx, p.ID, "")
	if err != nil {
		return err
	}
	for _, m := range msgs {
		if m.Superseded {
			continue
		}
		out := ann
		if m.Kind == PollMsgBallot {
			if out, err = s.finalBallot(ctx, p, m); err != nil {
				return err
			}
		}
		if err := s.Notifier.Edit(ctx, m.Messenger, m.To, m.MessageID, out, origin); err != nil {
			return err
		}
	}
	if _, err := s.Notifier.Unpin(ctx, origin); err != nil {
		return err
	}
	if len(p.LabelIDs) == 0 {
		return nil
	}
	loc := s.locale(ctx)
	var notice OutMessage
	if p.State == PollClosed && p.Result != nil {
		names, err := s.statusNames(ctx, loc, p)
		if err != nil {
			return err
		}
		notice = renderResults(s.I18n, loc, p, names, *p.Result)
	} else {
		notice = OutMessage{HTML: true, Text: pollHeader(p) + "\n\n" +
			tr(s.I18n, loc, "polls.cancelled", map[string]any{"Reason": esc(p.CancelReason)})}
	}
	_, err = s.Notifier.SendToLabels(ctx, p.LabelIDs, notice, origin)
	return err
}

func (s *PollService) finalBallot(ctx context.Context, p Poll, m PollMessage) (OutMessage, error) {
	loc := s.locale(ctx)
	var voter *User
	if m.UserID != nil {
		if u, err := s.R.Users.Get(ctx, *m.UserID); err == nil {
			loc, voter = s.userLocale(ctx, u), &u
		}
	}
	ub := UnitBallot{}
	if unit, err := ParsePollUnit(m.Unit); err == nil {
		if ub, err = s.unitBallot(ctx, p.ID, unit); err != nil {
			return OutMessage{}, err
		}
	}
	step := stepClosed
	if p.State == PollCancelled {
		step = stepCancelled
	}
	out := renderBallot(s.I18n, loc, p, ub, step, 0, false, s.Location)
	if voter != nil {
		// A closed poll's ballot keeps the way to its report.
		rows, err := s.reportRows(ctx, *voter, loc, p)
		if err != nil {
			return out, err
		}
		out.Keyboard = append(out.Keyboard, rows...)
	}
	return out, nil
}
