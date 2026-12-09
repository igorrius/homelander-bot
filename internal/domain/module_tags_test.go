package domain_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const tagSource = `
export function on_event(e) {
  if (e.type !== "group.message") return;
  const t = {owner: "S{{entrance}} {{premise}} {{ status }}", registered: "{{premise}} a much too long resident tag"};
  try { homelander.kv.set("r", homelander.msg.tag_members(e.data.chat, e.data.message, t, {pick: "status"})); } catch (err) { homelander.kv.set("r", err.code); }
  try { homelander.msg.tag_members(e.data.chat, "1", t); } catch (err) { homelander.kv.set("other", err.code); }
}`

func TestRenderMemberTag(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"entrance": "3", "premise": "980а", "status": "Власник", "house": ""}
	for tpl, want := range map[string]string{
		"{{entrance}}с {{premise}} {{status}}": "3с 980а Власник",
		"{{house}} кв {{ premise }}":           "кв 980а",
		"{{unknown}} {{premise}":               "{{unknown}} {{premise}",
		"":                                     "",
	} {
		if got := domain.RenderMemberTag(tpl, vars); got != want {
			t.Errorf("%q = %q, want %q", tpl, got, want)
		}
	}
}

func TestModuleTagMembers(t *testing.T) {
	t.Parallel()
	e, rt, _, _ := messagesEnv(t)
	sts, err := e.r.Statuses.List(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]domain.ResidencyStatus{}
	for _, s := range sts {
		byCode[s.Code] = s
	}
	ent := domain.Entrance{HouseID: e.house.ID, Number: 3, Name: "Section 3"}
	if err := e.r.Entrances.Create(ctx, &ent); err != nil {
		t.Fatal(err)
	}
	flat := domain.Premise{HouseID: e.house.ID, EntranceID: &ent.ID, Number: "12a", Type: domain.PremiseApartment,
		SortKey: domain.PremiseSortKey("12a"), Origin: domain.OriginMigrated}
	if err := e.r.Premises.Create(ctx, &flat); err != nil {
		t.Fatal(err)
	}
	owner := e.mkUser("+380500000011", func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Owner" })
	e.link(owner, "601")
	// An owner who also lives elsewhere as a resident gets the owner's tag (pick "status").
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: owner.ID, PremiseID: e.apt(e.house, 2), StatusID: byCode["registered"].ID}))
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: owner.ID, PremiseID: flat.ID, StatusID: byCode["owner"].ID}))
	resident := e.mkUser("+380500000012")
	e.link(resident, "602")
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: resident.ID, PremiseID: e.apt(e.house, 4), StatusID: byCode["registered"].ID}))

	m := manifest("tags", []string{"group.message"}, []string{"tags.*"}, nil)
	install(t, rt, m, tagSource)
	say := func(id, from, tag string) {
		t.Helper()
		rt.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: "-100", MessageID: id, Kind: "text", Text: "hi",
			FromExternalID: from, FromName: "TG " + from, FromTag: tag, At: e.clock.t})
		drain(t, rt)
	}
	say("40", "601", "")
	if got := kv(t, e, "tags", "r"); got != `"forbidden"` {
		t.Errorf("without messages.tag = %s", got)
	}

	m.Version = "1.0.1"
	m.Messages.Tag = true
	install(t, rt, m, tagSource)
	// Shadow mode tags nobody: the admins are told who would get which tag.
	say("41", "601", "")
	if got := kv(t, e, "tags", "r"); got != `{"shadow":true,"tagged":1}` {
		t.Errorf("shadow = %s\nlog:\n%s", got, logs(t, rt, "tags"))
	}
	if got := kv(t, e, "tags", "other"); got != `"invalid"` {
		t.Errorf("another message = %s", got)
	}
	items := outbox(t, e, domain.ModuleOrigin("tags"))
	if len(items) != 1 || items[0].Msg.TagMember != "" || !strings.Contains(items[0].Msg.Text, "S3 12a Owner") ||
		!strings.Contains(items[0].Msg.Text, "Olena Owner") {
		t.Fatalf("shadow outbox = %+v", items)
	}

	if _, err := rt.SetShadow(ctx, "tags", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	clear := func() {
		t.Helper()
		for _, it := range outbox(t, e, domain.ModuleOrigin("tags")) {
			it.State = domain.OutboxSent
			e.must(e.r.Outbox.Update(ctx, &it))
		}
	}
	clear()
	// A member with a tag keeps it.
	say("42", "601", "Neighbour")
	if got := kv(t, e, "tags", "r"); got != `{"shadow":false,"tagged":0}` {
		t.Errorf("tagged member = %s", got)
	}
	say("43", "601", "")
	if got := kv(t, e, "tags", "r"); got != `{"shadow":false,"tagged":1}` {
		t.Errorf("tag = %s\nlog:\n%s", got, logs(t, rt, "tags"))
	}
	var rows []domain.OutboxItem
	for _, it := range outbox(t, e, domain.ModuleOrigin("tags")) {
		if it.State == domain.OutboxPending {
			rows = append(rows, it)
		}
	}
	if len(rows) != 1 || rows[0].Msg.TagMember != "601" || rows[0].Msg.Tag != "S3 12a Owner" || rows[0].To != (domain.Destination{ChatID: "-100"}) {
		t.Fatalf("outbox = %+v", rows)
	}
	clear()

	// A template that gives more than Telegram takes, and someone not registered: nothing, the log says why.
	say("44", "602", "")
	say("45", "699", "")
	if got := kv(t, e, "tags", "r"); got != `{"shadow":false,"tagged":0}` {
		t.Errorf("unknown = %s", got)
	}
	l := logs(t, rt, "tags")
	if !strings.Contains(l, "characters long") || !strings.Contains(l, "not a registered resident") || strings.Contains(l, "Olena") {
		t.Errorf("log:\n%s", l)
	}

	// A join notice tags the people who joined, not who added them; bots never.
	rt.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: "-100", MessageID: "46", Kind: "member_joined",
		FromExternalID: "602", Joined: []domain.GroupMember{{ExternalID: "601"}, {ExternalID: "700", Bot: true}}, At: e.clock.t})
	drain(t, rt)
	if got := kv(t, e, "tags", "r"); got != `{"shadow":false,"tagged":1}` {
		t.Errorf("join = %s", got)
	}
}

const retagSource = `
const t = {owner: "F{{premise}}", tenant: "T{{premise}}"};
export function on_event(e) {
  if (e.type === "group.message") {
    homelander.kv.set("chat", e.data.chat);
    homelander.kv.set("r", homelander.msg.tag_members(e.data.chat, e.data.message, t, {update: true}));
    return;
  }
  if (e.type === "bus:user.premises_changed") {
    homelander.kv.set("u", homelander.msg.tag_user(homelander.kv.get("chat"), e.data.payload.user, t, {update: true}));
  }
}`

// With update a module follows the person's premise: its own tag is replaced when an admin changes the premise,
// a tag someone else set never is, and a second premise keeps the first one's tag (#336).
func TestModuleTagFollowsPremise(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	e.users.Events = rt.OnCoreEvent
	sts, err := e.r.Statuses.List(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]domain.ResidencyStatus{}
	for _, s := range sts {
		byCode[s.Code] = s
	}
	adm := e.mkUser("+380500000099", admin)
	owner := e.mkUser("+380500000011")
	e.link(owner, "601")
	res, err := e.users.AddResidency(ctx, owner.ID, domain.Residency{PremiseID: e.apt(e.house, 4), StatusID: byCode["owner"].ID}, actor(adm))
	if err != nil {
		t.Fatal(err)
	}
	m := manifest("retag", []string{"group.message", "bus:user.premises_changed"}, []string{"retag.*"}, nil)
	m.Messages.Tag = true
	install(t, rt, m, retagSource)
	if _, err := rt.SetShadow(ctx, "retag", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	pending := func() []domain.OutMessage {
		t.Helper()
		var out []domain.OutMessage
		for _, it := range outbox(t, e, domain.ModuleOrigin("retag")) {
			if it.State == domain.OutboxPending {
				out = append(out, it.Msg)
				it.State = domain.OutboxSent
				e.must(e.r.Outbox.Update(ctx, &it))
			}
		}
		return out
	}
	say := func(id, tag string) {
		t.Helper()
		rt.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: ch.ExternalID, MessageID: id, Kind: "text", Text: "hi",
			FromExternalID: "601", FromName: "TG", FromTag: tag, At: e.clock.t})
		drain(t, rt)
	}
	say("1", "")
	if got := pending(); len(got) != 1 || got[0].Tag != "F4" || got[0].TagReplace != "" {
		t.Fatalf("first tag = %+v\nlog:\n%s", got, logs(t, rt, "retag"))
	}
	// The same tag, or one someone else set: nothing.
	say("2", "F4")
	say("3", "Chair")
	if got := pending(); len(got) != 0 {
		t.Fatalf("unchanged = %+v", got)
	}
	// The admin moves the person to flat 6: the module's tag follows, replacing only its own.
	res.PremiseID = e.apt(e.house, 6)
	e.must(e.users.UpdateResidency(ctx, res, actor(adm)))
	drain(t, rt)
	if got := pending(); len(got) != 1 || got[0].TagMember != "601" || got[0].Tag != "F6" || got[0].TagReplace != "F4" {
		t.Fatalf("after the move = %+v\nlog:\n%s", got, logs(t, rt, "retag"))
	}
	// A second premise, as a tenant: the first premise still gives the tag.
	_, err = e.users.AddResidency(ctx, owner.ID, domain.Residency{PremiseID: e.apt(e.house, 8), StatusID: byCode["tenant"].ID}, actor(adm))
	if err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if got := pending(); len(got) != 0 {
		t.Fatalf("second premise = %+v", got)
	}
	if got := kv(t, e, "retag", "u"); got != `{"shadow":false,"tagged":0}` {
		t.Errorf("second premise result = %s\nlog:\n%s", got, logs(t, rt, "retag"))
	}
	// The first premise goes: the tenancy gives the tag now.
	e.must(e.users.RemoveResidency(ctx, res.ID, actor(adm)))
	drain(t, rt)
	if got := pending(); len(got) != 1 || got[0].Tag != "T8" || got[0].TagReplace != "F6" {
		t.Fatalf("after removal = %+v", got)
	}
}
