package domain

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Report cards in chats (reports design §8): the PNG card of a report's open level goes to the chats of the
// report's labels with a short caption and one button, in the community's language. The module records the card
// message per report and chat; posting the report again replaces the card in place (a media edit), or posts a new
// one where the messenger refuses the edit.

// ReportDrawer draws report files (internal/report.Renderer). A busy or slow renderer gives an error wrapping
// ErrReportBusy.
type ReportDrawer interface {
	PDF(ctx context.Context, w io.Writer, rep Report) error
	PNG(ctx context.Context, w io.Writer, rep Report) error
}

// ReportCard is the card message of a report in one chat or topic.
type ReportCard struct {
	ID        int64
	Origin    string // ReportCardOrigin
	Messenger string
	To        Destination
	MessageID string
	PostedAt  time.Time
}

// ReportCardRepo stores the report cards the bot posted.
type ReportCardRepo interface {
	// Card returns the card of a report in one place; ErrNotFound when there is none.
	Card(ctx context.Context, origin, messenger string, to Destination) (ReportCard, error)
	// Cards returns the cards of a report, by id.
	Cards(ctx context.Context, origin string) ([]ReportCard, error)
	// SaveCard records the card of a report in a place, replacing the one recorded there.
	SaveCard(ctx context.Context, c *ReportCard) error
}

// ReportCardOrigin is the outbox and pin origin of a report's cards: "report:<kind>:<id>", id 0 for the community
// reports (register, coverage).
func ReportCardOrigin(kind ReportKind, id int64) string {
	return "report:" + string(kind) + ":" + strconv.FormatInt(id, 10)
}

func parseReportCardOrigin(origin string) (ReportKind, int64, bool) {
	rest, ok := strings.CutPrefix(origin, "report:")
	kind, raw, ok2 := strings.Cut(rest, ":")
	id, err := strconv.ParseInt(raw, 10, 64)
	return ReportKind(kind), id, ok && ok2 && err == nil && cardKind(ReportKind(kind))
}

// ReportPermission is the permission the reports of a kind need in the panel and the bot (roles spec §5.3): poll
// reports polls.results.view, general meetings meetings.manage, questionnaire reports questionnaires.manage, project reports projects.manage, the
// ownership register property.manage and the community's coverage report reports.view. ok is false for a kind
// that has none.
func ReportPermission(kind ReportKind) (p Permission, ok bool) {
	p, ok = reportPerms[kind]
	return p, ok
}

var reportPerms = map[ReportKind]Permission{
	ReportPoll:          PermPollsResultsView,
	ReportQuestionnaire: PermQuestionnairesManage,
	ReportProject:       PermProjectsManage,
	ReportRegister:      PermPropertyManage,
	ReportCoverage:      PermReportsView,
	ReportMeeting:       PermMeetingsManage,
}

// canReport reports whether u holds the permission of the reports of kind.
func canReport(u User, kind ReportKind) bool {
	p, ok := ReportPermission(kind)
	return ok && u.Can(p)
}

// cardKind says whether a report of the kind can go to chats.
func cardKind(k ReportKind) bool {
	return k == ReportPoll || k == ReportProject || k == ReportQuestionnaire || k == ReportRegister || k == ReportCoverage
}

// ReportCards posts report cards to chats and answers the bot's report buttons.
type ReportCards struct {
	R         Repos
	Now       Clock
	I18n      Translator
	Notifier  *Notifier
	Draw      ReportDrawer
	Polls     *PollService
	Projects  *ProjectService
	Community *CommunityReportService
	// Questionnaires builds the questionnaires' cards (nil: none).
	Questionnaires *QuestionnaireService
	// Messengers send the bot's private answers (the PDF, the confirm step) at once.
	Messengers    Messengers
	DefaultLocale func(ctx context.Context) string
	// BotURL is the bot's address for the cards' buttons ("" or not https: no button).
	BotURL func() string
	// LoginLink mints a one-time login link to a cabinet path (start=home); nil answers without one.
	LoginLink func(ctx context.Context, userID int64, next string) (string, error)
}

func (s *ReportCards) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

func (s *ReportCards) t(loc, key string, data map[string]any) string { return s.I18n.T(loc, key, data, nil) }

// cardSubject is the report a posting is about and the labels whose chats get it.
type cardSubject struct {
	kind   ReportKind
	id     int64
	labels []int64
	title  string
	poll   Poll
	proj   Project
	quest  Questionnaire
}

// subject checks that u may post the report and finds its labels: the poll's or the project's own, the picked
// ones for the community reports. The holders of a kind's permission (ReportPermission) post its reports; a
// project's card follows the project's access (projects.manage, or the Project tick).
func (s *ReportCards) subject(ctx context.Context, kind ReportKind, id int64, picked []int64, u User) (cardSubject, error) {
	sub := cardSubject{kind: kind, id: id}
	switch kind {
	case ReportPoll:
		if err := s.Polls.Modules.Require(ctx, PollsCode); err != nil {
			return sub, err
		}
		if !canReport(u, kind) {
			return sub, ErrForbidden
		}
		p, err := s.R.Polls.Get(ctx, id)
		if err != nil {
			return sub, err
		}
		switch p.State {
		case PollDraft:
			return sub, ErrNotFound
		case PollCancelled:
			return sub, ErrConflict
		}
		sub.poll, sub.labels, sub.title = p, p.LabelIDs, p.Question
	case ReportProject:
		p, acc, err := s.Projects.authorize(ctx, id, u, OpProjectView)
		if err != nil {
			return sub, err
		}
		if err := acc.CanPostReport(p); err != nil {
			return sub, err
		}
		sub.proj, sub.labels, sub.title = p, p.LabelIDs, p.Title
	case ReportQuestionnaire:
		if s.Questionnaires == nil {
			return sub, ErrNotFound
		}
		if !canReport(u, kind) {
			return sub, ErrForbidden
		}
		q, err := s.Questionnaires.Get(ctx, id)
		if err != nil {
			return sub, err
		}
		switch q.State {
		case QDraft:
			return sub, ErrNotFound
		case QCancelled:
			return sub, ErrConflict
		}
		sub.quest, sub.labels, sub.title = q, q.LabelIDs, q.Title
	case ReportRegister, ReportCoverage:
		if !canReport(u, kind) {
			return sub, ErrForbidden
		}
		if id != 0 {
			return sub, ErrNotFound
		}
		if kind == ReportRegister {
			on, err := s.Community.propertyOn(ctx)
			if err != nil {
				return sub, err
			}
			if !on {
				return sub, ErrModuleOff
			}
		}
		for _, l := range picked {
			if _, err := s.R.Labels.Get(ctx, l); errors.Is(err, ErrNotFound) {
				return sub, &ValidationError{Fields: map[string]string{"labelIds": "invalid"}}
			} else if err != nil {
				return sub, err
			}
			if !slices.Contains(sub.labels, l) {
				sub.labels = append(sub.labels, l)
			}
		}
	default:
		return sub, ErrNotFound
	}
	return sub, nil
}

// build is the subject's report at a level in loc.
func (s *ReportCards) build(ctx context.Context, sub cardSubject, level ReportLevel, loc string) (Report, error) {
	switch sub.kind {
	case ReportPoll:
		return s.Polls.Report(ctx, sub.poll, level, loc)
	case ReportProject:
		return s.Projects.BuildReport(ctx, sub.proj, level, loc)
	case ReportQuestionnaire:
		return s.Questionnaires.Report(ctx, sub.quest, level, loc)
	}
	return s.Community.Build(ctx, sub.kind, level, loc)
}

// CardPreview is what the Post to chats dialog shows before posting.
type CardPreview struct {
	// Labels are the labels whose chats get the card.
	Labels []int64
	// Places are the chats, topics and people it reaches now.
	Places []ChatPlace
	// Cards is how many of them have the report's card already: it is replaced there.
	Cards int
}

// Preview says where the report's card would go now; picked are the labels chosen for a community report.
func (s *ReportCards) Preview(ctx context.Context, kind ReportKind, id int64, picked []int64, u User) (CardPreview, error) {
	sub, err := s.subject(ctx, kind, id, picked, u)
	if err != nil {
		return CardPreview{}, err
	}
	out := CardPreview{Labels: sub.labels, Places: []ChatPlace{}}
	if out.Labels == nil {
		out.Labels = []int64{}
	}
	if out.Places, err = s.Notifier.LabelPlaces(ctx, sub.labels); err != nil {
		return out, err
	}
	if out.Places == nil {
		out.Places = []ChatPlace{}
	}
	origin := ReportCardOrigin(kind, id)
	for _, p := range out.Places {
		if p.User != 0 {
			continue // a person gets a new message each time (queueCard)
		}
		if _, err := s.R.ReportCards.Card(ctx, origin, p.Messenger, p.To); err == nil {
			out.Cards++
		} else if !errors.Is(err, ErrNotFound) {
			return out, err
		}
	}
	return out, nil
}

// CardPosted is the outcome of a posting: how many chats get the card, and in how many it replaces an earlier one.
type CardPosted struct {
	Chats    int
	Replaced int
}

// Post sends the open-level card of a report to the chats of its labels (picked for a community report), pinned
// without sound when pin is set, replacing the report's earlier card in every chat that has one.
func (s *ReportCards) Post(ctx context.Context, kind ReportKind, id int64, picked []int64, pin bool, u User, a Actor) (CardPosted, error) {
	if s.Notifier == nil || s.Draw == nil || s.I18n == nil {
		return CardPosted{}, ErrTryLater
	}
	sub, err := s.subject(ctx, kind, id, picked, u)
	if err != nil {
		return CardPosted{}, err
	}
	if len(sub.labels) == 0 {
		return CardPosted{}, &ValidationError{Fields: map[string]string{"labelIds": "required"}}
	}
	places, err := s.Notifier.LabelPlaces(ctx, sub.labels)
	if err != nil {
		return CardPosted{}, err
	}
	if len(places) == 0 {
		return CardPosted{}, &ValidationError{Fields: map[string]string{"labelIds": "no_chats"}}
	}
	loc := s.locale(ctx)
	rep, err := s.build(ctx, sub, ReportOpen, loc)
	if err != nil {
		return CardPosted{}, err
	}
	// Drawing is the slow part: outside the transaction.
	var png bytes.Buffer
	if err := s.Draw.PNG(ctx, &png, rep); err != nil {
		return CardPosted{}, err
	}
	msg := s.CardMessage(rep, loc, id)
	msg.Pin = pin
	out := CardPosted{Chats: len(places)}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		out.Replaced = 0
		f := OutboxFile{Data: png.Bytes(), ContentType: "image/png", CreatedAt: s.Now()}
		if err := s.R.Outbox.AddFile(ctx, &f); err != nil {
			return err
		}
		msg.ImageFileID = f.ID
		origin := ReportCardOrigin(kind, id)
		rows, err := s.R.Outbox.ListByOrigin(ctx, origin)
		if err != nil {
			return err
		}
		var oldFiles []int64
		for _, p := range places {
			replaced, err := s.queueCard(ctx, origin, p, msg, rows, &oldFiles)
			if err != nil {
				return err
			}
			if replaced {
				out.Replaced++
			}
		}
		for _, id := range oldFiles {
			if _, err := s.R.Outbox.DropFileIfUnused(ctx, id); err != nil {
				return err
			}
		}
		return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: ActReportPosted,
			Target: s.auditTarget(kind, id), IP: a.IP, Details: a.AuditDetails(map[string]any{"kind": string(kind), "id": id,
				"chats": out.Chats, "pin": pin, "replaced": out.Replaced, "labelIds": sub.labels})})
	})
	return out, err
}

func (s *ReportCards) auditTarget(kind ReportKind, id int64) string {
	switch kind {
	case ReportPoll:
		return PollTarget(id)
	case ReportProject:
		return ProjectTarget(id)
	case ReportQuestionnaire:
		return QuestionnaireTarget(id)
	}
	return "premises"
}

// queueCard queues the card for one place: it updates a row of the report still waiting there (an earlier posting
// not sent yet), edits the card recorded there, or sends a new one. It reports whether an earlier card is replaced.
func (s *ReportCards) queueCard(ctx context.Context, origin string, p ChatPlace, msg OutMessage, rows []OutboxItem, oldFiles *[]int64) (bool, error) {
	if p.User != 0 {
		msg.Pin = false // a card is pinned in chats, not in a person's chat with the bot
	}
	waiting := false
	for _, r := range rows {
		if r.State != OutboxPending || r.Msg.Unpin != "" || r.Messenger != p.Messenger || r.To != p.To {
			continue
		}
		m := msg
		m.Edit, m.Resend, m.Pin = r.Msg.Edit, r.Msg.Resend, msg.Pin || r.Msg.Pin
		if err := s.R.Outbox.ReplaceMsg(ctx, r.ID, m); errors.Is(err, ErrNotFound) {
			continue // sent meanwhile
		} else if err != nil {
			return false, err
		}
		if r.Msg.ImageFileID != 0 {
			*oldFiles = append(*oldFiles, r.Msg.ImageFileID)
		}
		waiting = true
	}
	if waiting {
		return true, nil
	}
	m := msg
	if p.User != 0 {
		// A person gets each posting as a new message: an edit of a card sent earlier would sit unseen up the chat.
		_, err := s.Notifier.QueueAt(ctx, p, m, origin)
		return false, err
	}
	c, err := s.R.ReportCards.Card(ctx, origin, p.Messenger, p.To)
	switch {
	case err == nil:
		m.Edit, m.Resend = c.MessageID, true
	case !errors.Is(err, ErrNotFound):
		return false, err
	}
	_, err = s.Notifier.QueueAt(ctx, p, m, origin)
	return m.Edit != "", err
}

// Sent records the card message the outbox sent in a chat (a new card, or one sent anew when the edit was
// refused), so the next posting edits it.
func (s *ReportCards) Sent(ctx context.Context, it OutboxItem, sent SentMessage) error {
	if _, _, ok := parseReportCardOrigin(it.Origin); !ok || it.Msg.Edit != "" || it.Msg.Unpin != "" || it.LabelID == nil ||
		sent.ID == "" || (it.Msg.ImageFileID == 0 && it.Msg.ImageAssetID == 0) {
		return nil
	}
	return s.R.ReportCards.SaveCard(ctx, &ReportCard{Origin: it.Origin, Messenger: it.Messenger, To: it.To, MessageID: sent.ID,
		PostedAt: s.Now()})
}

// botLink is the bot's deep link with a start payload; "" without an https bot address.
func (s *ReportCards) botLink(payload string) string {
	if s.BotURL == nil {
		return ""
	}
	u := strings.TrimRight(s.BotURL(), "/")
	if !strings.HasPrefix(u, "https://") {
		return ""
	}
	return u + "?start=" + payload
}

// cardEmoji marks a card's kind in its caption.
var cardEmoji = map[ReportKind]string{ReportPoll: "📊", ReportProject: "🏗", ReportQuestionnaire: "📝", ReportRegister: "📋", ReportCoverage: "🏠"}

// captionTitle is the longest a title runs in a caption (Telegram allows 1024 characters in all).
const captionTitle = 200

// CardMessage is the chat message of a report's card without its picture: the caption (the title and one line)
// and the button, in loc.
func (s *ReportCards) CardMessage(rep Report, loc string, id int64) OutMessage {
	line := s.lead(rep, loc)
	if l := s.leader(rep, loc); l != "" {
		if line != "" {
			line += " · "
		}
		line += s.t(loc, "reports.card.leading", map[string]any{"Section": l})
	}
	text := cardEmoji[rep.Kind] + " " + cut(rep.Title, captionTitle)
	if line != "" {
		text += "\n" + line
	}
	m := OutMessage{Text: text, Keyboard: [][]LinkButton{}}
	var link, key string
	switch rep.Kind {
	case ReportPoll:
		link, key = s.botLink("poll_"+strconv.FormatInt(id, 10)), "reports.card.button.poll"
	case ReportProject:
		link, key = s.botLink("project_"+strconv.FormatInt(id, 10)), "reports.card.button.project"
	case ReportQuestionnaire:
		link, key = s.botLink("q_"+strconv.FormatInt(id, 10)), "reports.card.button.questionnaire"
	default:
		link, key = s.botLink(homeStart), "reports.card.button.home"
	}
	if link != "" {
		m.Keyboard = [][]LinkButton{{{Text: s.t(loc, key, nil), URL: link}}}
	}
	return m
}

// lead is the caption's line of numbers: the poll's turnout, the first headline number with an "of" (collected of
// the target, premises contributed, apartments with residents, ownership verified), or the subtitle (a progress
// report says its progress there).
func (s *ReportCards) lead(rep Report, loc string) string {
	for _, k := range rep.KPIs {
		if k.Of == nil || k.Of.V <= 0 {
			continue
		}
		pct := SharePercent(float64(k.Value.V), float64(k.Of.V))
		switch {
		case rep.Kind == ReportPoll:
			return s.t(loc, "reports.card.turnout", map[string]any{"Percent": pct, "N": k.Value.V, "Of": k.Of.V})
		case k.Value.Unit == UnitMoney:
			return s.t(loc, "reports.card.money", map[string]any{"Label": k.Label, "Percent": pct})
		}
		return s.t(loc, "reports.card.count", map[string]any{"Label": k.Label, "Percent": pct, "N": k.Value.V, "Of": k.Of.V})
	}
	return rep.Subtitle
}

// leader is the section ahead in the report's ranking: only one clearly ahead (not tied), never the folded "Other".
func (s *ReportCards) leader(rep Report, loc string) string {
	if rep.Ranking == nil || len(rep.Ranking.Rows) < 2 {
		return ""
	}
	a, b := rep.Ranking.Rows[0], rep.Ranking.Rows[1]
	if a.Done == 0 || int64(a.Done)*int64(max(b.Of, 1)) <= int64(b.Done)*int64(max(a.Of, 1)) {
		return ""
	}
	for _, k := range []string{"report.poll.otherSections", "report.project.otherSections", "report.community.otherSections"} {
		if a.Section == s.t(loc, k, nil) {
			return ""
		}
	}
	return a.Section
}
