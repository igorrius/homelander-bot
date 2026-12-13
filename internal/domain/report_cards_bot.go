package domain

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
)

// Reports in the bot (reports design §9): the poll and project cards carry 📊 Report, which sends the PDF of the
// person's level privately, and for those who may post 📣 Post report to chats, which asks first (post / post and
// pin / cancel) in a new private message. start=home (the button of the register and coverage cards) answers with a
// login link to the cabinet's My home.

// Buttons of the bot's report screens: "rep:" then
//
//	f:<kind>:<id>          send the report's PDF at the person's level
//	p:<kind>:<id>          ask before posting the card to the chats
//	a:<kind>:<id>:<value>  post it: ok, or pin (pinned without sound)
//	x:<kind>:<id>          do not post
const reportButtonPrefix = "rep:"

// homeStart is the start payload of the community reports' cards: a login link to My home.
const homeStart = "home"

// ReportButton is the data of a report button of the bot.
func ReportButton(op string, kind ReportKind, id int64, value ...string) string {
	parts := append([]string{op, string(kind), strconv.FormatInt(id, 10)}, value...)
	return reportButtonPrefix + strings.Join(parts, ":")
}

type reportPress struct {
	Op    string
	Kind  ReportKind
	ID    int64
	Value string
}

func parseReportButton(data string) (reportPress, bool) {
	rest, ok := strings.CutPrefix(data, reportButtonPrefix)
	if !ok {
		return reportPress{}, false
	}
	f := strings.Split(rest, ":")
	if len(f) < 3 {
		return reportPress{}, false
	}
	id, err := strconv.ParseInt(f[2], 10, 64)
	b := reportPress{Op: f[0], Kind: ReportKind(f[1]), ID: id}
	if err != nil || id <= 0 || (b.Kind != ReportPoll && b.Kind != ReportProject) {
		return b, false
	}
	switch b.Op {
	case "f", "p", "x":
		return b, len(f) == 3
	case "a":
		if len(f) != 4 || (f[3] != "ok" && f[3] != "pin") {
			return b, false
		}
		b.Value = f[3]
		return b, true
	}
	return b, false
}

// reportRow is the row of report buttons on a bot card: 📊 Report, and 📣 Post report to chats when the person
// may post (and the report has labels to go to).
func reportRow(t Translator, loc string, kind ReportKind, id int64, canPost bool) []LinkButton {
	row := []LinkButton{{Text: t.T(loc, "reports.bot.report", nil, nil), Data: ReportButton("f", kind, id)}}
	if canPost {
		row = append(row, LinkButton{Text: t.T(loc, "reports.bot.post", nil, nil), Data: ReportButton("p", kind, id)})
	}
	return row
}

// botUser maps a messenger account to an active user; ErrNotFound for anyone else.
func (s *ReportCards) botUser(ctx context.Context, messenger, externalID string) (User, error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalID)
	if err != nil {
		return User{}, err
	}
	u, err := s.R.Users.Get(ctx, ch.UserID)
	if err == nil && u.Status != StatusActive {
		return User{}, ErrNotFound
	}
	return u, err
}

func (s *ReportCards) userLoc(ctx context.Context, u User) string { return s.I18n.Pick(u.Locale, s.locale(ctx)) }

// botLevel is the level of a report the person gets in the bot (steps 1–2): a poll's closed level for holders of
// polls.results.view, the
// open one for people in its scope; a project's highest of ProjectAccess.ReportLevels (the bot sees admins as
// admins). ErrForbidden or ErrNotFound when there is none for them.
func (s *ReportCards) botLevel(ctx context.Context, kind ReportKind, id int64, u User) (cardSubject, ReportLevel, error) {
	sub := cardSubject{kind: kind, id: id}
	switch kind {
	case ReportPoll:
		if err := s.Polls.Modules.Require(ctx, PollsCode); err != nil {
			return sub, "", err
		}
		p, err := s.R.Polls.Get(ctx, id)
		if err != nil {
			return sub, "", err
		}
		if p.State == PollDraft || p.State == PollCancelled {
			return sub, "", ErrNotFound
		}
		sub.poll, sub.title = p, p.Question
		if u.Can(PermPollsResultsView) {
			return sub, ReportClosed, nil
		}
		ok, err := s.Polls.InReportScope(ctx, p, u)
		if err != nil {
			return sub, "", err
		}
		if !ok {
			return sub, "", ErrForbidden
		}
		return sub, ReportOpen, nil
	case ReportProject:
		if err := s.Projects.Modules.Require(ctx, ProjectsCode); err != nil {
			return sub, "", err
		}
		p, err := s.R.Projects.Get(ctx, id)
		if err != nil {
			return sub, "", err
		}
		acc, err := s.Projects.botAccess(ctx, p, u)
		if err != nil {
			return sub, "", err
		}
		levels := acc.ReportLevels(p)
		if len(levels) == 0 {
			return sub, "", ErrForbidden
		}
		sub.proj, sub.title = p, p.Title
		return sub, levels[len(levels)-1], nil
	}
	return sub, "", ErrNotFound
}

// BusyText is what a card shows while its press works, in the person's language: the report being drawn, the card
// being posted; nothing for the presses that only answer.
func (s *ReportCards) BusyText(ctx context.Context, messenger, fromExternalID, data string) string {
	b, ok := parseReportButton(data)
	if !ok || s.I18n == nil || (b.Op != "f" && b.Op != "a") {
		return ""
	}
	loc := s.locale(ctx)
	if u, err := s.botUser(ctx, messenger, fromExternalID); err == nil {
		loc = s.userLoc(ctx, u)
	}
	if b.Op == "f" {
		return s.t(loc, "reports.bot.drawing", nil)
	}
	return s.t(loc, "reports.bot.posting", nil)
}

// OnButton answers the report buttons.
func (s *ReportCards) OnButton(ctx context.Context, messenger, fromExternalID, _, data string) (ButtonReply, error) {
	b, ok := parseReportButton(data)
	if !ok || s.I18n == nil {
		return ButtonReply{}, ErrNotFound
	}
	loc := s.locale(ctx)
	toast := func(key string) (ButtonReply, error) { return ButtonReply{Keep: true, Toast: s.t(loc, key, nil)}, nil }
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return toast("reports.bot.noAccess")
	} else if err != nil {
		return ButtonReply{}, err
	}
	loc = s.userLoc(ctx, u)
	switch b.Op {
	case "f":
		return s.sendPDF(ctx, messenger, fromExternalID, u, loc, b)
	case "p":
		return s.askPost(ctx, messenger, fromExternalID, u, loc, b)
	case "a":
		return s.botPost(ctx, u, loc, b)
	}
	return ButtonReply{Text: s.t(loc, "reports.bot.notPosted", nil), Keyboard: [][]LinkButton{}}, nil
}

// refusal is the sentence for an error the bot can explain; "" for the others.
func refusalKey(err error) string {
	var ve *ValidationError
	switch {
	case errors.Is(err, ErrReportBusy):
		return "report.busy"
	case errors.Is(err, ErrModuleOff):
		return "reports.bot.off"
	case errors.As(err, &ve) && ve.Fields["labelIds"] == "required":
		return "reports.post.noLabels"
	case errors.As(err, &ve) && ve.Fields["labelIds"] == "no_chats":
		return "reports.post.noChats"
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, ErrConflict):
		return "reports.bot.noAccess"
	}
	return ""
}

// sendPDF draws the report at the person's level and sends it to them privately, at once (files are not kept in
// the outbox). A closed-level PDF is audited as a download.
func (s *ReportCards) sendPDF(ctx context.Context, messenger, chatID string, u User, loc string, b reportPress) (ButtonReply, error) {
	refuse := func(err error) (ButtonReply, error) {
		if k := refusalKey(err); k != "" {
			return ButtonReply{Keep: true, Toast: s.t(loc, k, nil)}, nil
		}
		return ButtonReply{}, err
	}
	sub, level, err := s.botLevel(ctx, b.Kind, b.ID, u)
	if err != nil {
		return refuse(err)
	}
	rep, err := s.build(ctx, sub, level, loc)
	if err != nil {
		return refuse(err)
	}
	var pdf bytes.Buffer
	if err := s.Draw.PDF(ctx, &pdf, rep); err != nil {
		return refuse(err)
	}
	m, err := s.Messengers.Get(messenger)
	if err != nil {
		return ButtonReply{}, err
	}
	fs, ok := m.(FileSender)
	if !ok {
		return ButtonReply{}, errors.New("this messenger cannot send files")
	}
	caption := cardEmoji[rep.Kind] + " " + cut(rep.Title, captionTitle)
	if level == ReportClosed {
		caption += "\n" + s.t(loc, "report.level.closed", nil)
	}
	name := string(b.Kind) + "-" + strconv.FormatInt(b.ID, 10) + "-report-" + string(level) + ".pdf"
	if err := fs.SendFile(ctx, Destination{ChatID: chatID}, OutFile{Name: name, Caption: caption, Data: &pdf}); err != nil {
		return ButtonReply{}, err
	}
	if level == ReportClosed {
		a := Actor{UserID: &u.ID, Via: ViaTelegram}
		var err error
		if b.Kind == ReportPoll {
			err = s.Polls.ReportExported(ctx, a, b.ID, level, "pdf")
		} else {
			err = s.Projects.ReportExported(ctx, a, b.ID, level, "pdf")
		}
		if err != nil {
			return ButtonReply{}, err
		}
	}
	return ButtonReply{Keep: true, Toast: s.t(loc, "reports.bot.sent", nil)}, nil
}

// askPost sends the confirm step as a new private message: where the card goes, and post / post and pin / cancel.
func (s *ReportCards) askPost(ctx context.Context, messenger, chatID string, u User, loc string, b reportPress) (ButtonReply, error) {
	pv, err := s.Preview(ctx, b.Kind, b.ID, nil, u)
	if err == nil && len(pv.Labels) == 0 {
		err = &ValidationError{Fields: map[string]string{"labelIds": "required"}}
	} else if err == nil && len(pv.Places) == 0 {
		err = &ValidationError{Fields: map[string]string{"labelIds": "no_chats"}}
	}
	if err != nil {
		if k := refusalKey(err); k != "" {
			return ButtonReply{Keep: true, Toast: s.t(loc, k, nil)}, nil
		}
		return ButtonReply{}, err
	}
	sub, err := s.subject(ctx, b.Kind, b.ID, nil, u)
	if err != nil {
		return ButtonReply{}, err
	}
	names := make([]string, 0, len(pv.Places))
	people := 0
	for _, p := range pv.Places {
		if p.User != 0 {
			people++ // counted, not named: whoever posts may not see people's names
			continue
		}
		names = append(names, "• "+esc(p.Title))
	}
	if people > 0 {
		names = append(names, "• "+esc(s.I18n.T(loc, "reports.bot.postPeople", map[string]any{"N": people}, people)))
	}
	lines := []string{cardEmoji[b.Kind] + " <b>" + esc(cut(sub.title, captionTitle)) + "</b>", "",
		esc(s.t(loc, "reports.bot.postAsk", nil)), strings.Join(names, "\n")}
	if pv.Cards > 0 {
		lines = append(lines, "", esc(s.I18n.T(loc, "reports.bot.replaces", map[string]any{"N": pv.Cards}, pv.Cards)))
	}
	lines = append(lines, "", "<i>"+esc(s.t(loc, "reports.bot.openLevel", nil))+"</i>")
	m := OutMessage{HTML: true, Text: strings.Join(lines, "\n"), Keyboard: [][]LinkButton{
		{{Text: s.t(loc, "reports.bot.postOk", nil), Data: ReportButton("a", b.Kind, b.ID, "ok")},
			{Text: s.t(loc, "reports.bot.postPin", nil), Data: ReportButton("a", b.Kind, b.ID, "pin")}},
		{{Text: s.t(loc, "reports.bot.cancel", nil), Data: ReportButton("x", b.Kind, b.ID)}}}}
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return ButtonReply{}, err
	}
	if _, err := ms.Send(ctx, Destination{ChatID: chatID}, m); err != nil {
		return ButtonReply{}, err
	}
	return ButtonReply{Keep: true}, nil
}

// botPost posts the card from the confirm step and says how it went there; a busy renderer keeps the step, so the
// person can press again in a minute.
func (s *ReportCards) botPost(ctx context.Context, u User, loc string, b reportPress) (ButtonReply, error) {
	res, err := s.Post(ctx, b.Kind, b.ID, nil, b.Value == "pin", u, Actor{UserID: &u.ID, Via: ViaTelegram})
	switch {
	case errors.Is(err, ErrReportBusy):
		return ButtonReply{Keep: true, Toast: s.t(loc, "report.busy", nil)}, nil
	case err != nil:
		k := refusalKey(err)
		if k == "" {
			return ButtonReply{}, err
		}
		return ButtonReply{Text: esc(s.t(loc, k, nil)), HTML: true, Keyboard: [][]LinkButton{}}, nil
	}
	text := s.I18n.T(loc, "reports.bot.posted", map[string]any{"N": res.Chats}, res.Chats)
	if res.Replaced > 0 {
		text += "\n" + s.I18n.T(loc, "reports.bot.replaced", map[string]any{"N": res.Replaced}, res.Replaced)
	}
	return ButtonReply{Text: esc(text), HTML: true, Keyboard: [][]LinkButton{}, Toast: s.t(loc, "reports.bot.postedToast", nil)}, nil
}

// OnStart answers start=home (the community reports' cards): a one-time login link to the cabinet's My home, sent
// at once (a login link never waits in the outbox). Someone the bot does not know gets the usual /start.
func (s *ReportCards) OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error) {
	if payload != homeStart || s.I18n == nil {
		return false, nil
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	loc := s.userLoc(ctx, u)
	m := OutMessage{Text: s.t(loc, "reports.bot.homeNoLink", nil)}
	if s.LoginLink != nil {
		link, err := s.LoginLink(ctx, u.ID, "/my")
		switch {
		case errors.Is(err, ErrRateLimited):
			m = OutMessage{Text: s.t(loc, "notify.projects.start.tooMany", nil)}
		case err != nil:
			return false, err
		default:
			m = linkMessage(s.t(loc, "reports.bot.home", nil), s.t(loc, "reports.bot.homeButton", nil), link)
		}
	}
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return false, err
	}
	_, err = ms.Send(ctx, Destination{ChatID: chatID}, m)
	return err == nil, err
}
