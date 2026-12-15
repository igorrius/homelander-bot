package domain

import (
	"context"
	"html"
	"strconv"
	"strings"
)

// The requests module's private messages: the dispatchers hear of a new request, an assignee of their assignment,
// the team of a resident's comment, and the resident (with the "me too" followers) of public changes.

func (s *RequestService) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

func (s *RequestService) userLoc(ctx context.Context, u User) string {
	if s.I18n == nil {
		return "uk"
	}
	return s.I18n.Pick(u.Locale, s.locale(ctx))
}

func (s *RequestService) t(loc, key string, data map[string]any) string {
	return s.I18n.T(loc, "notify.requests."+key, data, nil)
}

func requestOrigin(id int64) string { return "requests:" + strconv.FormatInt(id, 10) }

// link is the request's page for the person: the panel for the team, the cabinet otherwise.
func (s *RequestService) link(id int64, team bool) string {
	if s.PublicURL == "" {
		return ""
	}
	base := strings.TrimRight(s.PublicURL, "/")
	if team {
		return base + "/admin/requests/" + strconv.FormatInt(id, 10)
	}
	return base + "/my/requests/" + strconv.FormatInt(id, 10)
}

// message writes one notice: a title line, an optional quoted text and the link.
func (s *RequestService) message(loc, key string, r Request, text string, team bool, extra ...string) OutMessage {
	data := map[string]any{"Number": r.Number, "Title": html.EscapeString(r.Title)}
	for i := 0; i+1 < len(extra); i += 2 {
		data[extra[i]] = html.EscapeString(extra[i+1])
	}
	var b strings.Builder
	b.WriteString(s.t(loc, key, data))
	if text != "" {
		if len([]rune(text)) > 800 {
			text = string([]rune(text)[:800]) + "…"
		}
		b.WriteString("\n\n<blockquote>" + html.EscapeString(text) + "</blockquote>")
	}
	if l := s.link(r.ID, team); l != "" {
		b.WriteString("\n\n<a href=\"" + html.EscapeString(l) + "\">" + s.t(loc, "open", nil) + "</a>")
	}
	return OutMessage{Text: b.String(), HTML: true}
}

func (s *RequestService) send(ctx context.Context, userID int64, build func(loc string) OutMessage, r Request) {
	if s.Notifier == nil || s.I18n == nil {
		return
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil || u.Status != StatusActive {
		return
	}
	_, _ = s.Notifier.SendToUser(ctx, u.ID, build(s.userLoc(ctx, u)), requestOrigin(r.ID))
}

// dispatchers are the active people who hold requests.dispatch.
func (s *RequestService) dispatchers(ctx context.Context) []User {
	active := StatusActive
	us, _, err := s.R.Users.List(ctx, UserFilter{Permission: PermRequestsDispatch, Status: &active, Limit: 200})
	if err != nil {
		return nil
	}
	return us
}

// teamOf lists the active holders of a category's team roles who may work its requests.
func (s *RequestService) teamOf(ctx context.Context, cat RequestCategory) []User {
	active := StatusActive
	us, _, err := s.R.Users.List(ctx, UserFilter{Permission: PermRequestsWork, Status: &active, Limit: 500})
	if err != nil {
		return nil
	}
	out := []User{}
	for _, u := range us {
		if onTeam(u, cat) && s.mayWork(u, cat) {
			out = append(out, u)
		}
	}
	return out
}

// takeKeyboard is the "Take it" button under a team's message about a new request.
func (s *RequestService) takeKeyboard(loc string, id int64) [][]LinkButton {
	return [][]LinkButton{{{Text: s.t(loc, "bot.take", nil), Data: RequestButtonPrefix + "t:" + strconv.FormatInt(id, 10)}}}
}

// notifyNew tells of a new request (never the one who filed it), by its category's distribution: the dispatchers,
// and/or the category's team with "Take it"; and the category's label, if it has one.
func (s *RequestService) notifyNew(ctx context.Context, r Request) {
	cat, _ := s.R.Requests.Category(ctx, r.CategoryID)
	ug, _ := s.R.Requests.Urgency(ctx, r.UrgencyID)
	build := func(take bool) func(loc string) OutMessage {
		return func(loc string) OutMessage {
			m := s.message(loc, "new", r, "", true, "Category", cat.Name, "Urgency", ug.Name)
			if take {
				m.Keyboard = s.takeKeyboard(loc, r.ID)
			}
			return m
		}
	}
	told := map[int64]bool{}
	if r.AuthorUserID != nil {
		told[*r.AuthorUserID] = true
	}
	if cat.TeamTakes() {
		for _, u := range s.teamOf(ctx, cat) {
			if !told[u.ID] {
				told[u.ID] = true
				s.send(ctx, u.ID, build(true), r)
			}
		}
	}
	if cat.Distribution != RequestDistTeam {
		for _, d := range s.dispatchers(ctx) {
			if !told[d.ID] {
				told[d.ID] = true
				s.send(ctx, d.ID, build(false), r)
			}
		}
	}
	if cat.NotifyLabelID != nil && s.Notifier != nil && s.I18n != nil {
		_, _ = s.Notifier.SendToLabels(ctx, []int64{*cat.NotifyLabelID}, build(cat.TeamTakes())(s.locale(ctx)), requestOrigin(r.ID))
	}
}

// notifyAssignee tells a person a request was assigned to them.
func (s *RequestService) notifyAssignee(ctx context.Context, r Request, userID int64) {
	s.send(ctx, userID, func(loc string) OutMessage { return s.message(loc, "assigned", r, "", true) }, r)
}

// notifyTeam tells the assignees (or, with none, the dispatchers) of a resident's comment.
func (s *RequestService) notifyTeam(ctx context.Context, r Request, key, text string, by int64) {
	ids := r.Assignees
	if len(ids) == 0 {
		for _, d := range s.dispatchers(ctx) {
			ids = append(ids, d.ID)
		}
	}
	for _, id := range ids {
		if id != by {
			s.send(ctx, id, func(loc string) OutMessage { return s.message(loc, key, r, text, true) }, r)
		}
	}
}

// notifyResident tells the author, the person filed for and the followers of a public change: a comment, or the
// state the request is now in (with the public texts that came with it, such as the outcome). The people of its
// duplicates hear it too, on their own request.
func (s *RequestService) notifyResident(ctx context.Context, r Request, kind, text string, by int64) {
	proc, _ := processByKey(r.Process)
	node, _ := proc.Node(r.State)
	seen := map[int64]bool{}
	tell := func(about Request, ids []int64) {
		for _, id := range ids {
			// The author who is also on the team (an admin filing for themself) still gets the cabinet link.
			s.send(ctx, id, func(loc string) OutMessage {
				var m OutMessage
				if kind == "comment" {
					m = s.message(loc, "comment", about, text, false)
				} else {
					m = s.message(loc, "state", about, text, false, "State", nodeName(node, true, loc))
				}
				// An open request can be answered from the bot; a duplicate's people answer on their own request.
				if node.Kind != NodeFinal {
					m.Keyboard = s.replyKeyboard(loc, about.ID)
				}
				return m
			}, about)
		}
	}
	tell(r, s.residentsOf(ctx, r, by, seen))
	if r.Duplicates == 0 {
		return
	}
	dups, _, err := s.R.Requests.List(ctx, RequestQuery{DuplicateOf: r.ID, Limit: 1000})
	if err != nil {
		return
	}
	for _, d := range dups {
		tell(d, s.residentsOf(ctx, d, by, seen))
	}
}
