package domain

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"
)

// "Community life" on the admin Overview: how the registration, the chats, the cars and the requests go. Counts only;
// the one list with people (who writes in the chats without being registered) is UnregisteredWriters.

const (
	// lifeDays is how many days the daily charts cover, today included.
	lifeDays = 30
	// lifeWeek is the "this week" of the headline numbers: the last 7 days, today included.
	lifeWeek = 7
	// lifeWeeks is how many weeks the chart of filed requests covers.
	lifeWeeks = 6
	// lifeRows caps the lists of entrances and topics; the topics beyond it are summed.
	lifeRows = 8
	// telegramServiceAccount writes a linked channel's posts in its discussion group; it is nobody.
	telegramServiceAccount = "777000"
)

// ChatActivity is how many messages one chat (or one of its topics) had in a day.
type ChatActivity struct {
	Day      string // YYYY-MM-DD
	ChatID   int64
	Chat     string
	Topic    string // the topic's title, "" outside topics
	Messages int
}

// CommunityLifeRepo stores the daily counts of chat messages and reads the numbers of the Overview's cards.
type CommunityLifeRepo interface {
	// CountMessage adds one message to a chat's (and topic's) day.
	CountMessage(ctx context.Context, day string, chatID int64, threadID string) error
	// ChatActivity returns the counts of the accepted chats from a day on, oldest first.
	ChatActivity(ctx context.Context, sinceDay string) ([]ChatActivity, error)
	// ChatActivitySince returns the first counted day of the accepted chats, "" when nothing was counted yet.
	ChatActivitySince(ctx context.Context) (string, error)
	// Writers counts the accounts seen writing in the accepted chats since a time.
	Writers(ctx context.Context, since time.Time) (int, error)
	// UnregisteredWriters returns those of them no user has linked, one row per chat, most recent first.
	UnregisteredWriters(ctx context.Context, since time.Time) ([]SeenMember, error)
	// FirstResidents returns, per premise with counted residents, when the first of them was registered there.
	FirstResidents(ctx context.Context) (map[int64]time.Time, error)
	CarsAdded(ctx context.Context) ([]time.Time, error)
	RequestsFiled(ctx context.Context, since time.Time) ([]time.Time, error)
	// UnassignedRequests counts the open requests nobody works on.
	UnassignedRequests(ctx context.Context) (int, error)
}

// ChatActivitySink counts the messages people write in the accepted chats. It keeps numbers only.
type ChatActivitySink struct {
	R        Repos
	Location *time.Location // nil = the process's (TZ)
	Log      *slog.Logger
}

// OnGroupEvent counts one group message; bots' messages, commands and joins are not counted.
func (k *ChatActivitySink) OnGroupEvent(ctx context.Context, e GroupEvent) {
	if e.FromBot || e.Kind == "member_joined" || e.Kind == "member_left" || strings.HasPrefix(e.Text, "/") {
		return
	}
	chat, err := k.R.Chats.GetByExternal(ctx, e.Messenger, e.ChatID)
	if err == nil && chat.State == ChatAccepted {
		err = k.R.Life.CountMessage(ctx, Day(e.At.In(zoneOr(k.Location))), chat.ID, e.ThreadID)
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		k.Log.Error("chat activity", "chat", e.ChatID, "err", err)
	}
}

func zoneOr(l *time.Location) *time.Location {
	if l != nil {
		return l
	}
	return time.Local
}

// DayCount is a day (or the first day of a week) with a number.
type DayCount struct {
	Day string `json:"day"` // YYYY-MM-DD
	N   int    `json:"n"`
}

// NamedCount is a number with its name.
type NamedCount struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

// LifeSection is an entrance (or a house) with how many of its apartments have residents.
type LifeSection struct {
	Name string `json:"name"`
	Done int    `json:"done"`
	Of   int    `json:"of"`
}

// LifeRegistration is how the apartments fill with registered residents.
type LifeRegistration struct {
	// Apartments: the premises counted are the apartments (false: every premise, in a community without any).
	Apartments bool `json:"apartments"`
	Premises   int  `json:"premises"`
	Covered    int  `json:"covered"`
	Week       int  `json:"week"` // premises that got their first resident in the last 7 days
	// Days are the premises with residents at the end of each day, of those that have them today.
	Days []DayCount `json:"days"`
	// Sections are the entrances (or houses) with the smallest share first, at most 8; empty with fewer than two.
	Sections      []LifeSection `json:"sections"`
	SectionsTotal int           `json:"sectionsTotal"`
}

// LifeChats is how much people write in the chats the bot serves.
type LifeChats struct {
	Week int `json:"week"` // messages of the last 7 days
	// Days start at the first counted day when it is less than 30 days ago.
	Days []DayCount `json:"days"`
	// Topics are the last 7 days' messages by forum topic or chat, most first; Other sums those left out.
	Topics []NamedCount `json:"topics"`
	Other  int          `json:"other"`
	// Writers (people who wrote in the last 7 days) and Unregistered (accounts nobody registered that wrote in the
	// last 30) come from the penalties module's list; null while it is off.
	Writers      *int `json:"writers"`
	Unregistered *int `json:"unregistered"`
}

// LifeVehicles is the register of cars and the last 30 days' calls to their owners.
type LifeVehicles struct {
	Cars     int        `json:"cars"`
	Owners   int        `json:"owners"`
	Days     []DayCount `json:"days"` // cars registered by the end of each day, of those there are today
	Calls    int        `json:"calls"`
	Answered int        `json:"answered"`
	Declined int        `json:"declined"`
	Expired  int        `json:"expired"`
}

// LifeRequests is how the requests go.
type LifeRequests struct {
	Open       int `json:"open"`
	Unassigned int `json:"unassigned"`
	// Overdue counts the open requests past a deadline.
	Overdue int `json:"overdue"`
	// Weeks are the requests filed in each of the last 6 periods of 7 days, by its first day.
	Weeks []DayCount `json:"weeks"`
	// MedianCloseHours is the median time to close, over the requests closed in the last 90 days; null without any.
	MedianCloseHours *float64 `json:"medianCloseHours"`
}

// CommunityLife is the cards; a card is nil when its module is off, it has nothing to show or it was not asked for.
type CommunityLife struct {
	Registration *LifeRegistration `json:"registration"`
	Chats        *LifeChats        `json:"chats"`
	Vehicles     *LifeVehicles     `json:"vehicles"`
	Requests     *LifeRequests     `json:"requests"`
}

// LifeParts are the cards to build.
type LifeParts struct{ Registration, Chats, Vehicles, Requests bool }

// CommunityLifeService builds the cards.
type CommunityLifeService struct {
	R       Repos
	Now     Clock
	Modules *ModuleService
	Reports *CommunityReportService
	// Vehicles and Requests may be nil: their cards are left out.
	Vehicles *VehicleService
	Requests *RequestService
	Location *time.Location // nil = the process's (TZ)
}

// midnight is the start of today in the community's zone.
func (s *CommunityLifeService) midnight() time.Time {
	n := s.Now().In(zoneOr(s.Location))
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location())
}

// growth is how many of times had come by the end of each of the last lifeDays days, and how many came in the last
// lifeWeek days.
func (s *CommunityLifeService) growth(times []time.Time) (days []DayCount, week int) {
	today := s.midnight()
	for i := lifeDays - 1; i >= 0; i-- {
		d := DayCount{Day: Day(today.AddDate(0, 0, -i))}
		end := today.AddDate(0, 0, 1-i)
		for _, t := range times {
			if t.Before(end) {
				d.N++
			}
		}
		days = append(days, d)
	}
	return days, days[lifeDays-1].N - days[lifeDays-1-lifeWeek].N
}

// Get builds the asked cards, with the entrances named in lang.
func (s *CommunityLifeService) Get(ctx context.Context, lang string, parts LifeParts) (CommunityLife, error) {
	var (
		out CommunityLife
		err error
	)
	on := func(asked bool, code string) bool {
		if !asked || err != nil {
			return false
		}
		var is bool
		is, err = s.Modules.Enabled(ctx, code)
		return is && err == nil
	}
	if parts.Registration {
		out.Registration, err = s.registration(ctx, lang)
	}
	if parts.Chats && err == nil {
		out.Chats, err = s.chats(ctx)
	}
	if on(parts.Vehicles && s.Vehicles != nil, VehiclesCode) {
		out.Vehicles, err = s.vehicles(ctx)
	}
	if on(parts.Requests && s.Requests != nil, RequestsCode) {
		out.Requests, err = s.requests(ctx)
	}
	if err != nil {
		return CommunityLife{}, err
	}
	return out, nil
}

func (s *CommunityLifeService) registration(ctx context.Context, lang string) (*LifeRegistration, error) {
	f, err := s.Reports.facts(ctx)
	if err != nil {
		return nil, err
	}
	scope, apartments := f.coverageScope()
	if len(scope) == 0 {
		return nil, nil
	}
	first, err := s.R.Life.FirstResidents(ctx)
	if err != nil {
		return nil, err
	}
	out := &LifeRegistration{Apartments: apartments, Premises: len(scope), Sections: []LifeSection{}}
	covered := func(p Premise) bool { return p.Residents > 0 }
	var times []time.Time
	for _, p := range scope {
		if covered(p) {
			out.Covered++
			times = append(times, first[p.ID])
		}
	}
	out.Days, out.Week = s.growth(times)
	b := &communityReport{s: s.Reports, lang: lang, closed: true, f: f}
	var rep Report
	b.ranking(&rep, b.sections(scope, covered, nil), "report.coverage", nil)
	if rep.Ranking != nil && len(rep.Ranking.Rows) > 1 {
		rows := slices.Clone(rep.Ranking.Rows)
		slices.SortStableFunc(rows, func(a, b RankRow) int { return cmp.Compare(a.Done*b.Of, b.Done*a.Of) })
		out.SectionsTotal = len(rows)
		for _, r := range rows[:min(len(rows), lifeRows)] {
			out.Sections = append(out.Sections, LifeSection{Name: r.Section, Done: r.Done, Of: r.Of})
		}
	}
	return out, nil
}

func (s *CommunityLifeService) chats(ctx context.Context) (*LifeChats, error) {
	since, err := s.R.Life.ChatActivitySince(ctx)
	if err != nil || since == "" {
		return nil, err
	}
	today := s.midnight()
	from := max(since, Day(today.AddDate(0, 0, 1-lifeDays)))
	rows, err := s.R.Life.ChatActivity(ctx, from)
	if err != nil {
		return nil, err
	}
	out := &LifeChats{Days: []DayCount{}, Topics: []NamedCount{}}
	byDay := map[string]int{}
	weekFrom := Day(today.AddDate(0, 0, 1-lifeWeek))
	type place struct {
		chat  int64
		topic string
	}
	at := map[place]int{}
	for _, a := range rows {
		byDay[a.Day] += a.Messages
		if a.Day < weekFrom {
			continue
		}
		out.Week += a.Messages
		k, name := place{a.ChatID, a.Topic}, a.Topic
		if name == "" {
			name = a.Chat
		}
		i, ok := at[k]
		if !ok {
			i = len(out.Topics)
			at[k], out.Topics = i, append(out.Topics, NamedCount{Name: name})
		}
		out.Topics[i].N += a.Messages
	}
	for i := lifeDays - 1; i >= 0; i-- {
		if d := Day(today.AddDate(0, 0, -i)); d >= from {
			out.Days = append(out.Days, DayCount{Day: d, N: byDay[d]})
		}
	}
	slices.SortStableFunc(out.Topics, func(a, b NamedCount) int { return cmp.Compare(b.N, a.N) })
	if len(out.Topics) > lifeRows {
		for _, t := range out.Topics[lifeRows-1:] {
			out.Other += t.N
		}
		out.Topics = out.Topics[:lifeRows-1]
	}
	on, err := s.Modules.Enabled(ctx, PenaltiesCode)
	if err != nil || !on {
		return out, err
	}
	writers, err := s.R.Life.Writers(ctx, today.AddDate(0, 0, 1-lifeWeek))
	if err != nil {
		return nil, err
	}
	un, err := s.UnregisteredWriters(ctx)
	if err != nil {
		return nil, err
	}
	n := len(un)
	out.Writers, out.Unregistered = &writers, &n
	return out, nil
}

// UnregisteredWriter is an account that writes in the chats and that nobody registered.
type UnregisteredWriter struct {
	Name, Username string
	ChatIDs        []int64
	LastSeenAt     time.Time
}

// UnregisteredWriters lists who wrote in the accepted chats in the last 30 days without being registered, most
// recent first. The accounts come from the penalties module's list: ErrModuleOff while it is off.
func (s *CommunityLifeService) UnregisteredWriters(ctx context.Context) ([]UnregisteredWriter, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return nil, err
	}
	seen, err := s.R.Life.UnregisteredWriters(ctx, s.midnight().AddDate(0, 0, 1-lifeDays))
	if err != nil {
		return nil, err
	}
	out := []UnregisteredWriter{}
	at := map[string]int{}
	for _, m := range seen {
		if m.ExternalUserID == telegramServiceAccount {
			continue
		}
		k := m.Messenger + ":" + m.ExternalUserID
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k], out = i, append(out, UnregisteredWriter{Name: m.Name, Username: m.Username, LastSeenAt: m.LastSeenAt})
		}
		out[i].ChatIDs = append(out[i].ChatIDs, m.ChatID)
	}
	return out, nil
}

func (s *CommunityLifeService) vehicles(ctx context.Context) (*LifeVehicles, error) {
	st, err := s.Vehicles.Stats(ctx, lifeDays)
	if err != nil || (st.Cars == 0 && st.Calls == 0) {
		return nil, err
	}
	added, err := s.R.Life.CarsAdded(ctx)
	if err != nil {
		return nil, err
	}
	out := &LifeVehicles{Cars: st.Cars, Owners: st.Owners, Calls: st.Calls, Answered: st.Answered}
	out.Days, _ = s.growth(added)
	for _, d := range st.Days {
		out.Declined += d.Declined
		out.Expired += d.Expired
	}
	return out, nil
}

func (s *CommunityLifeService) requests(ctx context.Context) (*LifeRequests, error) {
	st, err := s.Requests.Stats(ctx)
	if err != nil || st.Open+st.Closed == 0 {
		return nil, err
	}
	out := &LifeRequests{Open: st.Open, Overdue: st.Overdue}
	if st.MedianCloseHours > 0 {
		out.MedianCloseHours = &st.MedianCloseHours
	}
	if out.Unassigned, err = s.R.Life.UnassignedRequests(ctx); err != nil {
		return nil, err
	}
	start := s.midnight().AddDate(0, 0, 1-lifeWeeks*7)
	filed, err := s.R.Life.RequestsFiled(ctx, start)
	if err != nil {
		return nil, err
	}
	for i := range lifeWeeks {
		from, to := start.AddDate(0, 0, i*7), start.AddDate(0, 0, (i+1)*7)
		w := DayCount{Day: Day(from)}
		for _, t := range filed {
			if !t.Before(from) && t.Before(to) {
				w.N++
			}
		}
		out.Weeks = append(out.Weeks, w)
	}
	return out, nil
}
