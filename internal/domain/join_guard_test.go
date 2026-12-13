package domain_test

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

type fakeQueries struct {
	forms, answers []string
	formErr        error
}

func (f *fakeQueries) ShowJoinForm(_ ctxT, query, url string) error {
	f.forms = append(f.forms, query+" "+url)
	return f.formErr
}

func (f *fakeQueries) AnswerJoinQuery(_ ctxT, query, result string) error {
	f.answers = append(f.answers, query+" "+result)
	return nil
}

func TestJoinGuard(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000091", admin)
	modules := &domain.ModuleService{R: e.r, Now: e.clock.Now, Defs: []domain.ModuleDef{domain.JoinGuardDef()}}
	chats := &domain.ChatService{R: e.r, Now: e.clock.Now, Modules: modules}
	ch := domain.Chat{Messenger: "telegram", ExternalID: "-100", Kind: "supergroup", Title: "House", State: domain.ChatAccepted, BotStatus: "administrator"}
	e.must(e.r.Chats.Create(ctx, &ch))
	known := e.mkUser("+380500000092", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(known, "92")
	q := &fakeQueries{}
	var fallback func()
	stopped := 0
	g := &domain.JoinGuard{R: e.r, Modules: modules, Queries: q, PublicURL: "https://house.example.org/", Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		After: func(d time.Duration, f func()) func() bool {
			if d != domain.JoinFormWait {
				t.Errorf("wait = %v", d)
			}
			fallback = f
			return func() bool { stopped++; return true }
		}}
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	e.must(err)
	g.I18n = tr
	g.Notifier = &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr}
	g.DefaultLocale = func(ctxT) string { return "en" }

	// The form is off: everyone is queued.
	if g.OnJoinQuery(ctx, "telegram", "-100", "777", "q1") || len(q.answers) != 1 || q.answers[0] != "q1 queue" {
		t.Fatalf("form off: answers %v", q.answers)
	}
	// The form belongs to the join requests module, off by default.
	if err := chats.SetJoinForm(ctx, ch.ID, true, actor(boss)); !errors.Is(err, domain.ErrModuleOff) {
		t.Fatalf("form with the module off = %v", err)
	}
	if _, err := modules.SetEnabled(ctx, domain.JoinGuardCode, true, actor(boss)); err != nil {
		t.Fatal(err)
	}
	e.must(chats.SetJoinForm(ctx, ch.ID, true, actor(boss)))
	if got, _ := e.r.Chats.Get(ctx, ch.ID); !got.JoinForm {
		t.Fatal("join form not stored")
	}
	// Someone the community knows is queued, whatever their state; so is anyone in a chat we do not know.
	if g.OnJoinQuery(ctx, "telegram", "-100", "92", "q2") || g.OnJoinQuery(ctx, "telegram", "-999", "777", "q3") || len(q.forms) != 0 {
		t.Fatalf("known/unknown chat got the form: %v", q.forms)
	}
	// A stranger gets the form; the request is queued once they apply.
	if !g.OnJoinQuery(ctx, "telegram", "-100", "777", "q4") || len(q.forms) != 1 || q.forms[0] != "q4 https://house.example.org/register" {
		t.Fatalf("stranger: forms %v", q.forms)
	}
	// They are told how long they have to send it.
	if told := outbox(t, e, domain.JoinFormOrigin); len(told) != 1 || told[0].To.ChatID != "777" ||
		!strings.Contains(told[0].Msg.Text, "within 1 hour.") || !strings.Contains(told[0].Msg.Text, "House") {
		t.Fatalf("deadline message = %+v", told)
	}
	n := len(q.answers)
	g.Applied(ctx, "q4")
	if len(q.answers) != n+1 || q.answers[n] != "q4 queue" || stopped != 1 {
		t.Fatalf("applied: answers %v, stopped %d", q.answers, stopped)
	}
	// An erased person is a stranger again, though their account is kept a day for the modules (#394).
	erasedAt := e.clock.Now()
	erased := e.mkUser("+380500000093", func(u *domain.User) {
		u.Status, u.Phone, u.ErasedAt = domain.StatusDisabled, "#93", &erasedAt
	})
	e.link(erased, "93")
	if !g.OnJoinQuery(ctx, "telegram", "-100", "93", "q4e") || q.forms[len(q.forms)-1] != "q4e https://house.example.org/register" {
		t.Fatalf("erased: forms %v", q.forms)
	}
	g.Applied(ctx, "q4e")
	// Or after the wait, when they don't.
	g.OnJoinQuery(ctx, "telegram", "-100", "778", "q5")
	fallback()
	if q.answers[len(q.answers)-1] != "q5 queue" {
		t.Errorf("fallback: %v", q.answers)
	}
	n = len(q.answers)
	fallback() // a second firing settles nothing
	if len(q.answers) != n {
		t.Errorf("fallback twice: %v", q.answers)
	}
	// Telegram refusing the form: queued at once.
	q.formErr = errors.New("Bad Request: QUERY_ID_INVALID")
	if g.OnJoinQuery(ctx, "telegram", "-100", "779", "q6") || q.answers[len(q.answers)-1] != "q6 queue" {
		t.Errorf("form refused: %v", q.answers)
	}
	// No https address: no Mini App.
	q.formErr = nil
	g.PublicURL = "http://localhost:8080"
	forms := len(q.forms)
	if g.OnJoinQuery(ctx, "telegram", "-100", "780", "q7") || len(q.forms) != forms {
		t.Error("form over http")
	}
	// The module turned off: the switch stays, but nobody gets the form, and it can still be turned off.
	g.PublicURL = "https://house.example.org/"
	if _, err := modules.SetEnabled(ctx, domain.JoinGuardCode, false, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if g.OnJoinQuery(ctx, "telegram", "-100", "781", "q8") || len(q.forms) != forms || q.answers[len(q.answers)-1] != "q8 queue" {
		t.Errorf("module off: forms %v, answers %v", q.forms, q.answers)
	}
	e.must(chats.SetJoinForm(ctx, ch.ID, false, actor(boss)))
	if err := chats.SetJoinForm(ctx, ch.ID, true, actor(boss)); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("form on with the module off again = %v", err)
	}
	if _, err := modules.SetEnabled(ctx, domain.JoinGuardCode, true, actor(boss)); err != nil {
		t.Fatal(err)
	}
	// The switch is audited, and refused for a channel.
	if c := len(auditOf(t, e, domain.ActChatJoinFormOn)); c != 1 {
		t.Errorf("audit = %d", c)
	}
	chn := domain.Chat{Messenger: "telegram", ExternalID: "-200", Kind: domain.ChatKindChannel, Title: "News", State: domain.ChatAccepted, BotStatus: "administrator"}
	e.must(e.r.Chats.Create(ctx, &chn))
	if err := chats.SetJoinForm(ctx, chn.ID, true, actor(boss)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("channel = %v", err)
	}
}

func auditOf(t *testing.T, e *env, action string) []domain.AuditEntry {
	t.Helper()
	list, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{action}, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	return list
}
