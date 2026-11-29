//go:build devserve

package httpapi_test

import (
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
)

// TestDevServe serves the API with seeded fake data on :8080 for looking at
// pages in a browser. Throwaway: go test -tags devserve -run TestDevServe -timeout 0 ./internal/httpapi/
func TestDevServe(t *testing.T) {
	e := newAPIEnv(t)
	e.now = time.Now().UTC().Truncate(time.Second)
	adm := e.mkUser("+380500000099", func(u *domain.User) { u.FirstName, u.LastName, u.IsAdmin = "Адмін", "Тестовий", true })
	tok := e.login(adm)
	a := domain.Actor{UserID: &adm.ID}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range []string{domain.PenaltiesCode, domain.PagesCode} {
		_, err := e.api.Modules.SetEnabled(ctx, code, true, a)
		must(err)
	}
	rights := domain.BotRights{Status: domain.BotAdministrator, CanSend: true, CanRestrict: true, CanDelete: true}
	for _, c := range []domain.ChatInfo{
		{Messenger: "telegram", ExternalID: "-1001000000111", Kind: domain.ChatKindSupergroup, Title: "Двір будинку 1"},
		{Messenger: "telegram", ExternalID: "-1001000000222", Kind: domain.ChatKindSupergroup, Title: "Паркінг"},
		{Messenger: "telegram", ExternalID: "-1001000000333", Kind: domain.ChatKindSupergroup, Title: "Барахолка сусідів"},
		{Messenger: "telegram", ExternalID: "-1000000000444", Kind: domain.ChatKindGroup, Title: "Старий чат під'їзду"},
	} {
		must(e.api.Chats.BotAdded(ctx, c, adm.Phone, rights))
	}
	yard, _ := e.r.Chats.GetByExternal(ctx, "telegram", "-1001000000111")
	parking, _ := e.r.Chats.GetByExternal(ctx, "telegram", "-1001000000222")
	page := func(slug, title, body string) domain.SimplePage {
		pg, d, err := e.api.SimplePages.CreatePage(ctx, domain.NewPageInput{Slug: slug, Visibility: domain.VisPublic, Title: domain.LocalizedText{"uk": title}}, a)
		must(err)
		b := domain.LocalizedText{"uk": body}
		d, err = e.api.SimplePages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: &b, UpdatedAt: &d.UpdatedAt}, a)
		must(err)
		_, err = e.api.SimplePages.Publish(ctx, d.ID, a)
		must(err)
		return pg
	}
	rules := page("rules", "Правила чату будинку", "## 1. Загальне\n1. Пишемо українською або англійською\n2. Без реклами\n## 2. Тиша\n1. Після 22:00 без голосових\n## 3. Повага\n1. Без образ і переходу на особистості\n2. Без погроз\n3. Не публікуємо чужих персональних даних")
	park := page("parking-rules", "Правила паркінгу", "## 1. Паркування\n1. Ставимо авто лише на своє місце\n2. Не перекриваємо виїзд")
	_, err := e.api.SimplePages.SaveSettings(ctx, domain.PagesSettings{DefaultRulesPageID: &rules.ID,
		RulesOverrides: []domain.RulesOverride{{ChatID: parking.ID, PageID: park.ID}}}, a)
	must(err)
	seen := func(ch domain.Chat, ext, name, user string) {
		must(e.r.Penalties.SeeMember(ctx, domain.SeenMember{ChatID: ch.ID, Messenger: "telegram", ExternalUserID: ext, Name: name, Username: user, LastSeenAt: e.now}))
	}
	seen(yard, "2000001", "Петро Вигаданий", "petro_v")
	seen(parking, "2000001", "Петро Вигаданий", "petro_v")
	seen(yard, "2000002", "Марія Тестова", "maria_t")
	res := e.mkUser("+380500000010", func(u *domain.User) { u.FirstName, u.LastName = "Олена", "Прикладна" })
	must(e.r.Channels.Create(ctx, &domain.Channel{UserID: res.ID, Type: "telegram", ExternalID: "2000003", ChatID: "2000003", Username: "olena_p"}))
	must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: res.ID, HouseID: e.house.ID, Apartment: 7, StatusID: e.owner.ID}))
	seen(yard, "2000003", "Олена П.", "olena_p")
	d := 24 * time.Hour
	issue := func(kind domain.PenaltyKind, ext, name string, dd *time.Duration, rule *domain.PageRef, chats ...int64) domain.Penalty {
		p, err := e.api.Penalties.Issue(ctx, domain.IssueRequest{Kind: kind, Messenger: "telegram", ExternalUserID: ext, Name: name,
			ChatIDs: chats, Duration: dd, Rule: rule, Note: "образи в чаті", Via: domain.ViaTelegram,
			Evidence: &domain.Evidence{Kind: "text", Text: "ви всі тут ...", At: e.now, ChatID: yard.ID, MessageID: "77"}}, a)
		must(err)
		return p
	}
	issue(domain.PenaltyMute, "2000001", "Петро Вигаданий", &d, &domain.PageRef{PageID: rules.ID, Edition: 1, Anchor: "3.1"}, yard.ID, parking.ID)
	issue(domain.PenaltyWarning, "2000002", "Марія Тестова", nil, &domain.PageRef{PageID: rules.ID, Edition: 1, Anchor: "2.1"}, yard.ID)
	issue(domain.PenaltyBan, "2000002", "Марія Тестова", &d, nil, yard.ID) // waits for the admin's answer
	for i := range 60 {
		w := issue(domain.PenaltyWarning, "2000003", "Олена П.", nil, nil, yard.ID)
		_ = i
		_ = w
	}
	os.Stdout.WriteString("DEVSERVE ready on :18080\n")
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie(httpapi.SessionCookie); err != nil {
			r.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
		}
		e.h.ServeHTTP(w, r)
	})
	t.Log(http.ListenAndServe("127.0.0.1:18080", h))
}
