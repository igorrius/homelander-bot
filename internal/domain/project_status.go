package domain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The status message (§9): the Project team or an admin posts it to the chats and topics of the project's Announce
// to labels; the module records the copies and edits them as the numbers change, batched; Done or Cancelled gives
// them their final state and unpins them; posting again replaces the previous message.

// ErrProjectDraft says the project is not published yet: nothing about it goes to residents.
var ErrProjectDraft = fmt.Errorf("project_draft: %w", ErrConflict)

const (
	statusEditGap = 30 * time.Second // at most one edit of a project's chat copies this often
	statusBar     = 10               // cells of a progress bar
)

// StatusPost is a project's current status posting.
type StatusPost struct {
	ProjectID int64
	PostedAt  time.Time
	PostedBy  *int64
	Pin       bool
	// FirstOutboxID is the posting's first outbox row: copies of an earlier posting have smaller ids.
	FirstOutboxID int64
	EditedAt      *time.Time // the last edit of the copies (the posting time at first)
	FinalAt       *time.Time // the copies got their final state; nothing is edited after that
}

// ProjectMessageState is where a chat copy of a status message stands.
type ProjectMessageState string

// Chat copy states.
const (
	MessageLive     ProjectMessageState = "live"
	MessageReplaced ProjectMessageState = "replaced"
	MessageFinal    ProjectMessageState = "final"
)

// ProjectMessage is one chat copy of a status message, with what it shows now (its text and buttons, as
// statusKey writes them).
type ProjectMessage struct {
	ID        int64
	ProjectID int64
	Messenger string
	To        Destination
	MessageID string
	OutboxID  int64
	Text      string
	State     ProjectMessageState
	CreatedAt time.Time
	EditedAt  *time.Time
}

// ProjectOrigin is the outbox and pin origin of a project's status message.
func ProjectOrigin(id int64) string { return ProjectTarget(id) }

func projectOfOrigin(origin string) (int64, bool) {
	raw, ok := strings.CutPrefix(origin, "project:")
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, ok && err == nil
}

// statusKey is what a copy shows, to compare it with what it should show: the text and the buttons.
func statusKey(m OutMessage) string {
	var b strings.Builder
	b.WriteString(m.Text)
	for _, row := range m.Keyboard {
		for _, k := range row {
			b.WriteString("\x1f" + k.Text + "\x1e" + k.URL + "\x1e" + k.Data)
		}
	}
	return b.String()
}

// bar draws pct (0–100, capped) in cells.
func bar(pct int) string {
	filled := min(max(pct, 0), 100) * statusBar / 100
	return strings.Repeat("▓", filled) + strings.Repeat("░", statusBar-filled)
}

func moneyPercent(part, whole int64) int {
	if whole <= 0 {
		return 0
	}
	return int(part * 100 / whole)
}

func (s *ProjectService) botURL() string {
	if s.BotURL == nil {
		return ""
	}
	return s.BotURL()
}

// DeepLink is the bot link of a project's buttons ("" without an https bot address).
func (s *ProjectService) DeepLink(id int64) string {
	u := s.botURL()
	if !strings.HasPrefix(u, "https://") {
		return ""
	}
	return u + "?start=project_" + strconv.FormatInt(id, 10)
}

// statusWord is a status as the message shows it; the final ones with a sign.
func (s *ProjectService) statusWord(loc string, st ProjectStatus) string {
	w := s.t(loc, "notify.projects.status.state."+string(st), nil)
	switch st {
	case ProjectDone:
		return "✅ " + w
	case ProjectCancelled:
		return "✖️ " + w
	}
	return w
}

// stagesTarget is the project's target: the sum of its stages' targets (the hidden stage's for a project without
// stages); nil when no stage has one. The status message, the cabinet and the report all use it.
func stagesTarget(stages []ProjectStage) *int64 {
	var target *int64
	for _, st := range stages {
		if st.Target != nil {
			t := *st.Target
			if target != nil {
				t += *target
			}
			target = &t
		}
	}
	return target
}

// moneyLines are the collection's lines (§4.3: none while it is off), always the project's totals, as the cabinet's
// project page shows them (other sources included); open is the line of the stage collecting now ("" for a project
// without stages, whose totals are its collection), and collecting says whether "I contributed" is offered.
func (s *ProjectService) moneyLines(loc, currency string, d ProjectDetail) (lines []string, open string, collecting bool) {
	p := d.Project
	if !p.CollectionOn {
		return nil, "", false
	}
	money := func(v int64) string { return FormatMoney(loc, currency, v) }
	target := stagesTarget(d.Stages)
	collected := d.Money.Totals.Collected
	if target != nil && *target > 0 {
		pct := moneyPercent(collected, *target)
		lines = append(lines, s.t(loc, "notify.projects.status.collectedOf", map[string]any{"Collected": money(collected), "Target": money(*target)})+
			"  "+bar(pct)+" "+strconv.Itoa(pct)+"%")
	} else {
		lines = append(lines, s.t(loc, "notify.projects.status.collected", map[string]any{"Collected": money(collected)}))
	}
	if d.Counted > 0 {
		lines = append(lines, s.I18n.T(loc, "notify.projects.status.contributed", map[string]any{"N": d.Money.Totals.Contributed, "Count": d.Counted}, d.Counted))
	}
	st := d.Money.Open
	collecting = st != nil && p.Published() && !p.Status.Finished()
	if collecting && !st.Hidden {
		data := map[string]any{"Stage": esc(st.Title), "Collected": money(d.Money.Stages[st.ID].Collected)}
		key := "notify.projects.status.collectingFor"
		if st.Target != nil && *st.Target > 0 {
			key, data["Target"] = "notify.projects.status.collectingForOf", money(*st.Target)
		}
		open = s.t(loc, key, data)
	}
	return lines, open, collecting
}

// payLine names the ways to pay, by kind: the details are in the cabinet.
func (s *ProjectService) payLine(loc string, ways []PayWay) string {
	var kinds []string
	for _, w := range ways {
		k := s.t(loc, wayKey(w.Kind), nil)
		if !slices.Contains(kinds, k) {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 0 {
		return ""
	}
	return s.t(loc, "notify.projects.status.howToPay", map[string]any{"Ways": strings.Join(kinds, " · ")})
}

// StatusMessage is the project's chat message as it should look now, in the site's language: what §6 gives the
// public, money only while the collection is on, buttons to the bot. A Done or Cancelled project gets its final
// state: no ways to pay and no "I contributed".
func (s *ProjectService) StatusMessage(ctx context.Context, p Project) (OutMessage, error) {
	loc := s.locale(ctx)
	d, err := s.detail(ctx, p, ProjectAccess{})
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
	money, open, collecting := s.moneyLines(loc, set.Currency, d)
	body = append(body, money...)
	if p.ExpensesOn {
		body = append(body, s.t(loc, "notify.projects.status.spent", map[string]any{"Spent": FormatMoney(loc, set.Currency, d.SpentTotal)}))
	}
	if b, ok := d.Balance(); ok {
		body = append(body, s.t(loc, "notify.projects.status.balance", map[string]any{"Balance": FormatMoney(loc, set.Currency, b)}))
	}
	if open != "" {
		body = append(body, open)
	}
	if collecting {
		if l := s.payLine(loc, p.PayWays); l != "" {
			body = append(body, esc(l))
		}
	}
	if len(body) > 0 {
		lines = append(lines, "")
		lines = append(lines, body...)
	}
	m := OutMessage{HTML: true, Text: strings.Join(lines, "\n"), Keyboard: [][]LinkButton{}}
	if link := s.DeepLink(p.ID); link != "" {
		row := []LinkButton{}
		if collecting {
			row = append(row, LinkButton{Text: s.t(loc, "notify.projects.status.contribute", nil), URL: link})
		}
		row = append(row, LinkButton{Text: s.t(loc, "notify.projects.status.more", nil), URL: link})
		m.Keyboard = [][]LinkButton{row}
	}
	return m, nil
}

// stubMessage is what an older copy becomes: the title and a word on why, without buttons.
func (s *ProjectService) stubMessage(ctx context.Context, p Project, key string) OutMessage {
	loc := s.locale(ctx)
	return OutMessage{HTML: true, Text: "🏗 <b>" + esc(p.Title) + "</b>\n" + esc(s.t(loc, key, nil)), Keyboard: [][]LinkButton{}}
}

// retire turns every live copy of p into msg in state, without buttons, and unpins them.
func (s *ProjectService) retire(ctx context.Context, p Project, msg OutMessage, state ProjectMessageState) (int, error) {
	msgs, err := s.R.Projects.Messages(ctx, p.ID, MessageLive)
	if err != nil {
		return 0, err
	}
	now := s.Now()
	key := statusKey(msg)
	for _, m := range msgs {
		if m.Text != key {
			if err := s.Notifier.Edit(ctx, m.Messenger, m.To, m.MessageID, msg, ProjectOrigin(p.ID)); err != nil {
				return 0, err
			}
			m.Text, m.EditedAt = key, &now
		}
		m.State = state
		if err := s.R.Projects.UpdateMessage(ctx, m); err != nil {
			return 0, err
		}
	}
	if _, err := s.Notifier.Unpin(ctx, ProjectOrigin(p.ID)); err != nil {
		return 0, err
	}
	return len(msgs), nil
}

// StatusInfo is what the management page shows about the status message: how it looks now and the current
// posting (nil when it was never posted).
type StatusInfo struct {
	Message OutMessage
	Post    *StatusPost
	// Chats is how many chats and topics the current posting went to.
	Chats int
}

// Status returns the status message as it would be posted now and the current posting: the Project tick or an
// admin.
func (s *ProjectService) Status(ctx context.Context, id int64, u User) (StatusInfo, error) {
	p, _, err := s.authorize(ctx, id, u, OpProjectEdit)
	if err != nil {
		return StatusInfo{}, err
	}
	var out StatusInfo
	if out.Message, err = s.StatusMessage(ctx, p); err != nil {
		return out, err
	}
	sp, err := s.R.Projects.StatusPost(ctx, p.ID)
	if errors.Is(err, ErrNotFound) {
		return out, nil
	} else if err != nil {
		return out, err
	}
	out.Post = &sp
	// The posting's chat copies: its outbox rows while the outbox keeps them, else the copies recorded.
	rows, err := s.R.Outbox.ListByOrigin(ctx, ProjectOrigin(p.ID))
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		if r.ID >= sp.FirstOutboxID && r.LabelID != nil && r.Msg.Edit == "" && r.Msg.Unpin == "" {
			out.Chats++
		}
	}
	if out.Chats == 0 {
		msgs, err := s.R.Projects.Messages(ctx, p.ID, "")
		if err != nil {
			return out, err
		}
		for _, m := range msgs {
			if m.OutboxID >= sp.FirstOutboxID && m.State != MessageReplaced {
				out.Chats++
			}
		}
	}
	return out, nil
}

// PostStatus posts the status message to the chats of the project's Announce to labels, pinned without sound when
// pin is set, and replaces the previous one. The Project tick or an admin; a published project that is not finished.
func (s *ProjectService) PostStatus(ctx context.Context, id int64, pin bool, u User, a Actor) (int, error) {
	if s.Notifier == nil || s.I18n == nil {
		return 0, ErrTryLater
	}
	var chats int
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectEdit)
		if err != nil {
			return err
		}
		switch {
		case !p.Published():
			return ErrProjectDraft
		case p.Status.Finished():
			return ErrProjectFinished
		case len(p.LabelIDs) == 0:
			return &ValidationError{Fields: map[string]string{"labelIds": "required"}}
		}
		replaced, err := s.retire(ctx, p, s.stubMessage(ctx, p, "notify.projects.status.replaced"), MessageReplaced)
		if err != nil {
			return err
		}
		m, err := s.StatusMessage(ctx, p)
		if err != nil {
			return err
		}
		m.Pin = pin
		ids, err := s.Notifier.SendToLabels(ctx, p.LabelIDs, m, ProjectOrigin(p.ID))
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return &ValidationError{Fields: map[string]string{"labelIds": "no_chats"}}
		}
		chats = len(ids)
		now := s.Now()
		if err := s.R.Projects.SaveStatusPost(ctx, StatusPost{ProjectID: p.ID, PostedAt: now, PostedBy: a.UserID, Pin: pin,
			FirstOutboxID: slices.Min(ids), EditedAt: &now}); err != nil {
			return err
		}
		return s.audit(ctx, a, ActProjectStatusPosted, p.ID, map[string]any{"labelIds": p.LabelIDs, "chats": chats, "pin": pin,
			"replaced": replaced})
	})
	return chats, err
}

// StatusSent records a chat copy of a status message the outbox sent, so it can be edited later. A copy of an
// earlier posting (still queued when it was replaced) is replaced at once; one sent after the final state gets it.
func (s *ProjectService) StatusSent(ctx context.Context, it OutboxItem, sent SentMessage) error {
	id, ok := projectOfOrigin(it.Origin)
	if !ok || it.Msg.Edit != "" || it.Msg.Unpin != "" || it.LabelID == nil || sent.ID == "" {
		return nil
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		sp, err := s.R.Projects.StatusPost(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return nil // the project was deleted
		} else if err != nil {
			return err
		}
		p, err := s.R.Projects.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		m := ProjectMessage{ProjectID: id, Messenger: it.Messenger, To: it.To, MessageID: sent.ID, OutboxID: it.ID,
			Text: statusKey(it.Msg), State: MessageLive, CreatedAt: s.Now()}
		var want OutMessage
		switch {
		case it.ID < sp.FirstOutboxID:
			m.State, want = MessageReplaced, s.stubMessage(ctx, p, "notify.projects.status.replaced")
		case sp.FinalAt != nil:
			m.State = MessageFinal
			if want, err = s.StatusMessage(ctx, p); err != nil {
				return err
			}
		}
		if m.State != MessageLive && statusKey(want) != m.Text {
			if err := s.Notifier.Edit(ctx, m.Messenger, m.To, m.MessageID, want, it.Origin); err != nil {
				return err
			}
			t := s.Now()
			m.Text, m.EditedAt = statusKey(want), &t
		}
		return s.R.Projects.AddMessage(ctx, &m)
	})
}

// editStatus brings a posting's live copies up to date: their final state once the project is finished (then
// unpinned, and never edited again), otherwise the current numbers, at most every statusEditGap and only the copies
// whose text changed. It reports whether it queued anything.
func (s *ProjectService) editStatus(ctx context.Context, sp StatusPost) (bool, error) {
	p, err := s.R.Projects.Get(ctx, sp.ProjectID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	now := s.Now()
	if p.Status.Finished() {
		msg, err := s.StatusMessage(ctx, p)
		if err != nil {
			return false, err
		}
		if _, err := s.retire(ctx, p, msg, MessageFinal); err != nil {
			return false, err
		}
		sp.FinalAt, sp.EditedAt = &now, &now
		return true, s.R.Projects.SaveStatusPost(ctx, sp)
	}
	if sp.EditedAt != nil && now.Sub(*sp.EditedAt) < statusEditGap {
		return false, nil
	}
	msgs, err := s.R.Projects.Messages(ctx, p.ID, MessageLive)
	if err != nil || len(msgs) == 0 {
		return false, err
	}
	msg, err := s.StatusMessage(ctx, p)
	if err != nil {
		return false, err
	}
	key := statusKey(msg)
	edited := false
	for _, m := range msgs {
		if m.Text == key {
			continue
		}
		if err := s.Notifier.Edit(ctx, m.Messenger, m.To, m.MessageID, msg, ProjectOrigin(p.ID)); err != nil {
			return false, err
		}
		m.Text, m.EditedAt = key, &now
		if err := s.R.Projects.UpdateMessage(ctx, m); err != nil {
			return false, err
		}
		edited = true
	}
	if !edited {
		return false, nil
	}
	sp.EditedAt = &now
	return true, s.R.Projects.SaveStatusPost(ctx, sp)
}

// ProjectStatusTimer keeps the status messages in the chats up to date, batched.
type ProjectStatusTimer struct {
	S    *ProjectService
	Log  *slog.Logger
	Tick time.Duration
}

// NewProjectStatusTimer returns a timer that looks every 10 seconds (each project is edited at most every 30).
func NewProjectStatusTimer(s *ProjectService, log *slog.Logger) *ProjectStatusTimer {
	return &ProjectStatusTimer{S: s, Log: log, Tick: 10 * time.Second}
}

// Run works until ctx is done.
func (t *ProjectStatusTimer) Run(ctx context.Context) {
	tk := time.NewTicker(t.Tick)
	defer tk.Stop()
	for {
		if _, err := t.RunOnce(ctx); err != nil && ctx.Err() == nil {
			t.Log.Warn("project status round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}

// RunOnce edits what is due and returns how many projects it touched; nothing while the module is off (turning it
// on resumes: the copies are compared with the current text).
func (t *ProjectStatusTimer) RunOnce(ctx context.Context) (int, error) {
	s := t.S
	if s.Notifier == nil || s.I18n == nil {
		return 0, nil
	}
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil || !on {
		return 0, err
	}
	posts, err := s.R.Projects.LiveStatusPosts(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, sp := range posts {
		touched := false
		if err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			sp, err := s.R.Projects.StatusPost(ctx, sp.ProjectID) // fresh, inside the transaction
			if err != nil || sp.FinalAt != nil {
				return err
			}
			touched, err = s.editStatus(ctx, sp)
			return err
		}); err != nil {
			// One project that fails must not hold up the others.
			errs = append(errs, fmt.Errorf("project %d: %w", sp.ProjectID, err))
			continue
		}
		if touched {
			n++
		}
	}
	return n, errors.Join(errs...)
}
