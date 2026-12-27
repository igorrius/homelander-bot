package domain_test

import (
	"context"
	"io"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// queued returns the bot menu queue: user id → chat id.
func (e *env) queued() map[int64]string {
	e.t.Helper()
	rows, err := e.db.Query(`SELECT user_id, chat_id FROM bot_menu_queue`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var chat string
		if err := rows.Scan(&id, &chat); err != nil {
			e.t.Fatal(err)
		}
		out[id] = chat
	}
	return out
}

// queueRow returns a user's queue row: not before, attempts; ok false when there is none.
func (e *env) queueRow(userID int64) (string, int, bool) {
	e.t.Helper()
	var at string
	var n int
	err := e.db.QueryRow(`SELECT not_before, attempts FROM bot_menu_queue WHERE user_id = ?`, userID).Scan(&at, &n)
	if err != nil {
		return "", 0, false
	}
	return at, n, true
}

func (e *env) clearQueue() {
	e.t.Helper()
	if _, err := e.db.Exec(`DELETE FROM bot_menu_queue`); err != nil {
		e.t.Fatal(err)
	}
}

// fakeMenus records the menu calls the worker makes.
type fakeMenus struct {
	mu      sync.Mutex
	set     []string // chat ids
	setFor  []domain.User
	deleted []string
	err     error
}

func (f *fakeMenus) SetChatMenu(_ context.Context, chatID string, u domain.User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.set, f.setFor = append(f.set, chatID), append(f.setFor, u)
	return f.err
}

func (f *fakeMenus) DeleteChatMenu(_ context.Context, chatID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, chatID)
	return f.err
}

func (f *fakeMenus) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.set) + len(f.deleted)
}

func (e *env) menuWorker(m domain.ChatMenus) *domain.MenuWorker {
	return &domain.MenuWorker{R: e.r, Now: e.clock.Now, Menus: m, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestInMenuFor(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	mods := &domain.ModuleService{R: e.r, Now: e.clock.Now, Defs: []domain.ModuleDef{
		{Code: domain.PollsCode, DefaultEnabled: true}, {Code: domain.ProjectsCode, DefaultEnabled: true},
		{Code: domain.VehiclesCode, DefaultEnabled: true}}}
	polls := &domain.PollService{Modules: mods}
	projects := &domain.ProjectService{Modules: mods}
	vehicles := &domain.VehicleService{Modules: mods}
	health := &domain.HealthBot{}

	staff := func(perms ...domain.Permission) domain.User {
		return domain.User{ID: 1, Status: domain.StatusActive, Roles: []domain.RoleRef{{Key: "r"}}, Perms: domain.EffectivePerms(perms)}
	}
	resident := domain.User{ID: 2, Status: domain.StatusActive, HasResidency: true}
	nobody := domain.User{ID: 3, Status: domain.StatusActive}
	movedOut := domain.User{ID: 4, Status: domain.StatusDisabled, HasResidency: true}

	cases := []struct {
		name string
		h    domain.CommandHandler
		u    domain.User
		want bool
	}{
		{"polls: resident", polls, resident, true},
		{"polls: results viewer, not a resident", polls, staff(domain.PermPollsResultsView), false},
		{"polls: another role", polls, staff(domain.PermFeedPublish), false},
		{"polls: no residency, no role", polls, nobody, false},
		{"polls: closed account", polls, movedOut, false},
		{"projects: resident", projects, resident, true},
		{"projects: any role", projects, staff(domain.PermFeedPublish), true},
		{"projects: no residency, no role", projects, nobody, false},
		{"vehicles: resident", vehicles, resident, true},
		{"vehicles: manager", vehicles, staff(domain.PermVehiclesManage), true},
		{"vehicles: another role", vehicles, staff(domain.PermFeedPublish), false},
		{"vehicles: no residency, no role", vehicles, nobody, false},
		{"metrics: audit viewer", health, staff(domain.PermAuditView), true},
		{"metrics: resident", health, resident, false},
		{"privacy: with a notifier", &domain.PrivacyService{Notifier: &domain.Notifier{}}, nobody, true},
		{"privacy: without", &domain.PrivacyService{}, resident, false},
	}
	for _, c := range cases {
		if got := c.h.InMenuFor(ctx, c.u); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}

	// A module turned off takes its command out of everyone's menu.
	boss := e.mkUser("+380500000301", admin)
	for _, code := range []string{domain.PollsCode, domain.ProjectsCode, domain.VehiclesCode} {
		if _, err := mods.SetEnabled(ctx, code, false, actor(boss)); err != nil {
			t.Fatal(err)
		}
	}
	for _, h := range []domain.CommandHandler{polls, projects, vehicles} {
		if h.InMenuFor(ctx, resident) {
			t.Errorf("%T in the menu with its module off", h)
		}
	}
}

func TestMenuQueuedOnRightsChange(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000310", admin)
	by := actor(boss)
	helper := e.mkRole("helper", domain.PermFeedPublish)
	expect := func(step string, u domain.User, chat string) {
		t.Helper()
		if got := e.queued(); got[u.ID] != chat {
			t.Errorf("%s: queue %v, want %d → %q", step, got, u.ID, chat)
		}
		e.clearQueue()
	}

	ann := e.mkUser("+380500000311")
	e.link(ann, "311")
	e.must(e.roles.Assign(ctx, ann.ID, helper.ID, nil, by))
	expect("assign", ann, "311")
	e.must(e.roles.Unassign(ctx, ann.ID, helper.ID, by))
	expect("unassign", ann, "311")
	_, err := e.users.AddResidency(ctx, ann.ID, domain.Residency{PremiseID: e.apt(e.house, 1), StatusID: e.owner.ID}, by)
	e.must(err)
	expect("residency", ann, "311")

	ben := e.mkUser("+380500000312", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(ben, "312")
	e.must(e.users.Approve(ctx, ben.ID, by))
	expect("approve", ben, "312")

	e.must(e.users.Disable(ctx, ann.ID, by))
	expect("disable", ann, "311")

	cat := e.mkResident("+380500000313", e.apt(e.house, 2))
	e.link(cat, "313")
	e.must(e.users.MoveOut(ctx, cat.ID, domain.MoveOutInput{}, by))
	expect("move out", cat, "313")
	e.must(e.users.Erase(ctx, cat.ID, by))
	expect("erase", cat, "313")

	dan := e.mkUser("+380500000314")
	ch := e.link(dan, "314")
	e.must(e.users.UnlinkChannel(ctx, dan.ID, ch.ID, by))
	expect("unlink", dan, "314")

	// Locale changes the menu's language.
	eve := e.mkUser("+380500000315")
	e.link(eve, "315")
	_, err = e.users.Update(ctx, eve.ID, domain.UserPatch{Locale: ptr("en")}, by)
	e.must(err)
	expect("locale", eve, "315")

	// Someone without a messenger has no menu to refresh.
	fay := e.mkUser("+380500000316")
	e.must(e.roles.Assign(ctx, fay.ID, helper.ID, nil, by))
	if got := e.queued(); len(got) != 0 {
		t.Errorf("queued without a channel: %v", got)
	}

	// Permissions of a role change: every holder's menu.
	e.must(e.roles.Assign(ctx, eve.ID, helper.ID, nil, by))
	e.clearQueue()
	_, err = e.roles.Update(ctx, helper.ID, domain.RoleInput{Name: "Helper", Permissions: []domain.Permission{domain.PermAuditView}}, by)
	e.must(err)
	expect("role edited", eve, "315")
}

func TestMenuQueuedOnInvitationAccepted(t *testing.T) {
	t.Parallel()
	e := newInvEnv(t)
	// An active person already linked here gets a premise: no new link, the acceptance itself queues the menu.
	gus := e.mkUser("+380500000320")
	e.link(gus, "320")
	e.clearQueue()
	code := e.invite(domain.NewInvitation{Phone: "+380500000320",
		Premises: []domain.InvitationPremise{{PremiseID: e.apt(e.house, 4), StatusID: e.owner.ID}}})
	if e.open("320", code) {
		t.Fatal("a valid link was answered at once")
	}
	if got := e.share("320", "+380500000320"); got.Result != domain.InvitationAccepted {
		t.Fatalf("result %v", got.Result)
	}
	if got := e.queued(); got[gus.ID] != "320" {
		t.Errorf("queue %v", got)
	}
	// A new person linked by the invitation.
	e.clearQueue()
	code = e.invite(domain.NewInvitation{RoleIDs: []int64{e.helper.ID}})
	e.open("321", code)
	if got := e.share("321", "+380500000321"); got.Result != domain.Activated {
		t.Fatalf("result %v", got.Result)
	}
	if got := e.queued(); got[e.userByPhone("+380500000321").ID] != "chat-321" {
		t.Errorf("queue %v", got)
	}
}

func TestMenuWorkerDeletesForClosedAccounts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000330", admin)
	ann := e.mkResident("+380500000331", e.apt(e.house, 1))
	ch := e.link(ann, "77")
	menus := &fakeMenus{}
	w := e.menuWorker(menus)

	e.must(e.users.Disable(ctx, ann.ID, actor(boss)))
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.must(e.users.Erase(ctx, ann.ID, actor(boss)))
	e.must(e.r.Channels.Delete(ctx, ch.ID)) // the privacy sweep, once the grace is over
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(menus.set) != 0 || len(menus.deleted) != 2 || menus.deleted[0] != "77" || menus.deleted[1] != "77" {
		t.Fatalf("set %v, deleted %v", menus.set, menus.deleted)
	}
	if got := e.queued(); len(got) != 0 {
		t.Errorf("left in the queue: %v", got)
	}
}

func TestMenuWorkerSetsActiveMenus(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ann := e.mkResident("+380500000335", e.apt(e.house, 1), func(u *domain.User) { u.Locale = "en" })
	e.link(ann, "335")
	e.must(e.r.Menus.Enqueue(ctx, ann.ID))
	menus := &fakeMenus{}
	if n, err := e.menuWorker(menus).RunOnce(ctx); n != 1 || err != nil {
		t.Fatalf("round %d %v", n, err)
	}
	if len(menus.set) != 1 || menus.set[0] != "335" || menus.setFor[0].ID != ann.ID || !menus.setFor[0].Resident() || len(menus.deleted) != 0 {
		t.Fatalf("set %v for %+v, deleted %v", menus.set, menus.setFor, menus.deleted)
	}
	if got := e.queued(); len(got) != 0 {
		t.Errorf("left in the queue: %v", got)
	}
}

func TestMenuWorkerRateAndRetry(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for i := range 10 {
		u := e.mkUser("+3805000004" + strconv.Itoa(10+i))
		e.link(u, strconv.Itoa(400+i))
	}
	n, err := e.r.Menus.EnqueueAll(ctx)
	if err != nil || n != 10 {
		t.Fatalf("enqueued %d %v", n, err)
	}
	menus := &fakeMenus{}
	w := e.menuWorker(menus)
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if c := menus.calls(); c != domain.MenuPerSecond {
		t.Fatalf("one round made %d calls, want %d", c, domain.MenuPerSecond)
	}
	if got := e.queued(); len(got) != 10-domain.MenuPerSecond {
		t.Fatalf("left %d", len(got))
	}

	// Telegram asks to wait: the row comes back after 30 s, 1 min, 2 min ... (doubling, an hour at most), and goes after the last failure.
	e.clearQueue()
	one := e.mkUser("+380500000430")
	e.link(one, "430")
	e.must(e.r.Menus.Enqueue(ctx, one.ID))
	menus = &fakeMenus{err: &domain.SendError{Kind: domain.SendRetry, RetryAfter: 3 * time.Second}}
	w = e.menuWorker(menus)
	for attempt := 1; attempt < domain.MenuMaxAttempts; attempt++ {
		if _, err := w.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
		at, n, ok := e.queueRow(one.ID)
		wait := 30 * time.Second << (attempt - 1)
		want := e.clock.Now().Add(wait).UTC().Format("2006-01-02T15:04:05.000000000Z")
		if !ok || n != attempt || at != want {
			t.Fatalf("after failure %d: %q %d %v, want %q", attempt, at, n, ok, want)
		}
		e.clock.Advance(wait - time.Second)
		if c, _ := w.RunOnce(ctx); c != 0 {
			t.Fatalf("tried again before its time (failure %d)", attempt)
		}
		e.clock.Advance(time.Second)
	}
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := e.queueRow(one.ID); ok || menus.calls() != domain.MenuMaxAttempts {
		t.Fatalf("after %d failures: still queued %v, calls %d", domain.MenuMaxAttempts, ok, menus.calls())
	}

	// While Telegram asks to wait, nothing is sent at all.
	e.must(e.r.Menus.Enqueue(ctx, one.ID))
	if c, _ := w.RunOnce(ctx); c != 0 {
		t.Fatal("called Telegram while it asked to wait")
	}

	// A longer wait Telegram asks for is kept.
	e.clock.Advance(3 * time.Second)
	menus.err = &domain.SendError{Kind: domain.SendRetry, RetryAfter: time.Minute}
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if at, _, _ := e.queueRow(one.ID); at != e.clock.Now().Add(time.Minute).UTC().Format("2006-01-02T15:04:05.000000000Z") {
		t.Errorf("not before %q", at)
	}

	// A chat that is gone is done with.
	e.must(e.r.Menus.Enqueue(ctx, one.ID))
	menus.err = &domain.SendError{Kind: domain.SendChatGone}
	e.clock.Advance(2 * time.Minute)
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := e.queueRow(one.ID); ok {
		t.Error("a gone chat stays queued")
	}
}

func TestMenuWorkerStopsWithContext(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		e.menuWorker(&fakeMenus{}).Run(c)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestModuleToggleEnqueuesAll(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000340", admin)
	ann, ben := e.mkUser("+380500000341"), e.mkUser("+380500000342")
	e.link(ann, "341")
	e.link(ben, "342")
	e.mkUser("+380500000343") // no messenger
	mods := &domain.ModuleService{R: e.r, Now: e.clock.Now, Defs: []domain.ModuleDef{{Code: domain.PollsCode}, {Code: "feed"}}}

	if _, err := mods.SetEnabled(ctx, "feed", true, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); len(got) != 0 {
		t.Fatalf("a module without commands queued %v", got)
	}
	if _, err := mods.SetEnabled(ctx, domain.PollsCode, true, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); len(got) != 2 || got[ann.ID] != "341" || got[ben.ID] != "342" {
		t.Fatalf("queue %v", got)
	}
}

// A timeout reaches the worker as a retry without RetryAfter: no global pause, the row waits the 30 s floor.
func TestMenuWorkerTimeoutDoesNotPause(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	var ids []int64
	for i := range 3 {
		u := e.mkUser("+38050000050" + strconv.Itoa(i))
		e.link(u, strconv.Itoa(500+i))
		ids = append(ids, u.ID)
	}
	if _, err := e.r.Menus.EnqueueAll(ctx); err != nil {
		t.Fatal(err)
	}
	menus := &fakeMenus{err: &domain.SendError{Kind: domain.SendRetry, Err: context.DeadlineExceeded}}
	w := e.menuWorker(menus)
	if n, err := w.RunOnce(ctx); err != nil || n != 3 {
		t.Fatalf("round tried %d, %v: the worker paused", n, err)
	}
	want := e.clock.Now().Add(30 * time.Second).UTC().Format("2006-01-02T15:04:05.000000000Z")
	for _, id := range ids {
		if at, n, ok := e.queueRow(id); !ok || n != 1 || at != want {
			t.Errorf("user %d: %q %d %v, want %q", id, at, n, ok, want)
		}
	}
	e.clock.Advance(30 * time.Second)
	menus.err = nil
	if n, _ := w.RunOnce(ctx); n != 3 || len(e.queued()) != 0 {
		t.Errorf("after the floor: tried %d, queued %v", n, e.queued())
	}
}

// Applying a module.disable proposal goes through ModuleService.SetEnabled, so it queues everyone's menu.
func TestModuleDisableProposalEnqueuesAll(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000350", admin)
	ann := e.mkUser("+380500000351")
	e.link(ann, "351")
	mods := &domain.ModuleService{R: e.r, Now: e.clock.Now, Defs: []domain.ModuleDef{{Code: domain.PollsCode, DefaultEnabled: true}}}
	apply := domain.ModuleProposalKinds(mods, nil)[domain.ProposalModuleDisable].Apply
	if _, err := apply(ctx, []byte(`{"code":"`+domain.PollsCode+`"}`), actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); len(got) != 1 || got[ann.ID] != "351" {
		t.Fatalf("queue %v", got)
	}
}

func TestMenuBackoff(t *testing.T) {
	t.Parallel()
	var total time.Duration
	for a := 0; a < domain.MenuMaxAttempts-1; a++ {
		total += domain.MenuBackoff(a)
	}
	if total < time.Hour {
		t.Errorf("a menu is kept for %v, want at least an hour", total)
	}
	if domain.MenuBackoff(0) != 30*time.Second || domain.MenuBackoff(1) != time.Minute || domain.MenuBackoff(30) != time.Hour {
		t.Errorf("backoff = %v %v %v", domain.MenuBackoff(0), domain.MenuBackoff(1), domain.MenuBackoff(30))
	}
}
