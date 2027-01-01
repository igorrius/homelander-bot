package domain_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/locales"
)

// An invented tag in the form Animal ID prints them.
const animalLink = "https://animal-id.net/s/A40417/7"

type petEnv struct {
	*env
	svc     *domain.PetService
	auth    *domain.AuthService
	msgr    *fakeMessenger
	a, b, c domain.User // flats 1 to 3: a has a dog, b a cat and a dog, c nothing; channels 100, 200, 300
	lara    domain.Pet
}

func newPetEnv(t *testing.T) *petEnv {
	t.Helper()
	e := newEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	e.must(err)
	p := &petEnv{env: e, msgr: &fakeMessenger{}}
	mods := &domain.ModuleService{R: e.r, Now: e.clock.Now}
	secret := []byte("0123456789abcdef0123456789abcdef")
	limits := ratelimit.New(e.clock.Now)
	p.svc = &domain.PetService{R: e.r, Now: e.clock.Now, Modules: mods, I18n: tr, DefaultLocale: func(context.Context) string { return "en" },
		Files:    &domain.FileService{R: e.r, Now: e.clock.Now, Store: docstore.New(t.TempDir()), Secret: secret},
		Notifier: &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr}, Messengers: domain.Messengers{"telegram": p.msgr},
		Limits: limits, PublicURL: "https://example.org/", Secret: secret}
	if p.svc.Def().DefaultEnabled {
		t.Fatal("a built-in module is off by default")
	}
	mods.Defs = []domain.ModuleDef{on(p.svc.Def())}
	p.auth = &domain.AuthService{R: e.r, Now: e.clock.Now, Limits: limits, Secret: secret, Region: "UA", Messenger: p.msgr, I18n: tr,
		CodeTTL: 5 * time.Minute, MaxAttempts: 5, Pets: p.svc, Deliver: func(f func()) { f() }}
	for i, u := range []*domain.User{&p.a, &p.b, &p.c} {
		names := [][2]string{{"Olena", "Koval"}, {"Petro", "Marchuk"}, {"Ivan", "Bondar"}}[i]
		*u = e.mkResident("+38050000000"+itoa(int64(i+1)), e.apt(e.house, i+1), func(u *domain.User) {
			u.FirstName, u.LastName, u.Locale = names[0], names[1], "en"
		})
		e.link(*u, itoa(int64(i+1))+"00")
	}
	p.lara = p.add(p.a, domain.PetInput{Kind: "dog", About: "Lara, a red dachshund", Tag: animalLink})
	p.add(p.b, domain.PetInput{Kind: "cat", About: "Murko"})
	p.add(p.b, domain.PetInput{Kind: "dog", About: "Rex"})
	return p
}

func (p *petEnv) add(u domain.User, in domain.PetInput) domain.Pet {
	p.t.Helper()
	out, err := p.svc.Add(ctx, u.ID, in, actor(u))
	p.must(err)
	return out
}

func (p *petEnv) photo(u domain.User) int64 {
	p.t.Helper()
	var b bytes.Buffer
	p.must(png.Encode(&b, image.NewGray(image.Rect(0, 0, 8, 8))))
	f, err := p.svc.UploadPhoto(ctx, u.ID, domain.UploadFile{Name: "dog.png", Data: b.Bytes()})
	p.must(err)
	return f.ID
}

func (p *petEnv) found(u domain.User, in domain.FoundInput) domain.PetCall {
	p.t.Helper()
	c, err := p.svc.Found(ctx, u.ID, in, actor(u))
	p.must(err)
	return c
}

func (p *petEnv) answer(u domain.User, c domain.PetCall, a string) error {
	_, err := p.svc.Answer(ctx, u.ID, c.ID, a, actor(u))
	return err
}

// texts are the messages the outbox holds for an origin, edits left out.
func (p *petEnv) texts(origin string) []string {
	p.t.Helper()
	items, err := p.r.Outbox.ListByOrigin(ctx, origin)
	p.must(err)
	var out []string
	for _, it := range items {
		if it.Msg.Edit == "" {
			out = append(out, it.Msg.Text)
		}
	}
	return out
}

func (p *petEnv) lastText() string {
	p.msgr.mu.Lock()
	defer p.msgr.mu.Unlock()
	return p.msgr.sends[len(p.msgr.sends)-1].Msg.Text
}

func TestPetRegister(t *testing.T) {
	p := newPetEnv(t)
	if p.lara.Tag != "A40417" {
		t.Fatalf("an Animal ID link is kept as its printed code: %q", p.lara.Tag)
	}
	for _, x := range []struct {
		in          domain.PetInput
		field, want string
	}{
		{domain.PetInput{Kind: "fish", About: "x"}, "kind", "invalid"},
		{domain.PetInput{Kind: "dog", About: "  "}, "about", "required"},
		{domain.PetInput{Kind: "dog", About: strings.Repeat("я", 81)}, "about", "too_long"},
		{domain.PetInput{Kind: "dog", About: "x", Tag: "abc"}, "tag", "invalid"},
		{domain.PetInput{Kind: "dog", About: "x", Tag: "https://example.org/my/pets"}, "tag", "invalid"},
		{domain.PetInput{Kind: "dog", About: "x", PhotoID: 99}, "photo", "invalid"},
	} {
		if _, err := p.svc.Add(ctx, p.a.ID, x.in, actor(p.a)); !field(err, x.field, x.want) {
			t.Errorf("%+v = %v, want %s %s", x.in, err, x.field, x.want)
		}
	}
	// Another person's upload can't become one's photo; one's own can, once.
	theirs := p.photo(p.b)
	if _, err := p.svc.Add(ctx, p.a.ID, domain.PetInput{Kind: "dog", About: "x", PhotoID: theirs}, actor(p.a)); !field(err, "photo", "invalid") {
		t.Fatalf("another's photo = %v", err)
	}
	first, second := p.photo(p.a), p.photo(p.a)
	in := domain.PetInput{Kind: "dog", About: "Lara", Tag: p.lara.Tag, PhotoID: first}
	upd, err := p.svc.Update(ctx, p.a.ID, p.lara.ID, in, actor(p.a))
	if err != nil || upd.PhotoID == nil || *upd.PhotoID != first {
		t.Fatalf("photo = %+v, %v", upd, err)
	}
	in.PhotoID = second
	_, err = p.svc.Update(ctx, p.a.ID, p.lara.ID, in, actor(p.a))
	p.must(err)
	if _, err := p.svc.Files.Live(ctx, domain.FileOwnerPets, first); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the replaced photo stays: %v", err)
	}
	if err := p.svc.Remove(ctx, p.b.ID, p.lara.ID, actor(p.b)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another's pet = %v", err)
	}
	// Withdrawing the consent deletes the pets and their photos.
	p.must(p.svc.Def().Purposes[0].OnWithdraw(ctx, p.a.ID, ""))
	if mine, err := p.svc.Mine(ctx, p.a.ID); err != nil || len(mine) != 0 {
		t.Fatalf("after withdrawal = %v, %v", mine, err)
	}
	if _, err := p.svc.Files.Live(ctx, domain.FileOwnerPets, second); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the photo stays after withdrawal: %v", err)
	}
	rows, total, err := p.svc.List(ctx, domain.PetQuery{Q: "marchuk"})
	if err != nil || total != 2 || rows[0].About != "Rex" {
		t.Fatalf("list = %+v, %d, %v", rows, total, err)
	}
	st, err := p.svc.Stats(ctx, 30)
	if err != nil || st.Pets != 2 || st.Owners != 1 || st.Kinds["cat"] != 1 || st.Tags != 0 {
		t.Fatalf("stats = %+v, %v", st, err)
	}
}

func TestPetFoundByTag(t *testing.T) {
	p := newPetEnv(t)
	// Scanned, typed, typed with a look-alike, typed in Cyrillic: the same tag.
	for _, code := range []string{"http://www.animal-id.net/s/a40417/7", " a40417", "AA0417", "А4О417"} {
		c := p.found(p.c, domain.FoundInput{Code: code, Note: "by the gate"})
		if c.Via != domain.PetViaTag || len(c.Targets) != 1 || c.Targets[0].UserID != p.a.ID {
			t.Fatalf("%q = %+v", code, c)
		}
	}
	for code, want := range map[string]string{"B40417": "not_registered", "x": "invalid", "https://tags.example.com/p/1": "not_registered"} {
		if _, err := p.svc.Found(ctx, p.c.ID, domain.FoundInput{Code: code}, actor(p.c)); !field(err, "code", want) {
			t.Errorf("%q = %v, want %s", code, err, want)
		}
	}
	if _, err := p.svc.Found(ctx, p.a.ID, domain.FoundInput{Code: "A40417"}, actor(p.a)); !field(err, "code", domain.PetOwn) {
		t.Fatalf("own pet = %v", err)
	}
	c := p.found(p.c, domain.FoundInput{Code: "A40417", Note: "by the gate"})
	got := p.texts("pcall:" + itoa(c.ID))
	if len(got) != 1 || !strings.Contains(got[0], "Lara") || !strings.Contains(got[0], "by the gate") || !strings.Contains(got[0], "Ivan Bondar") {
		t.Fatalf("owner's message = %q", got)
	}
	// The finder learns nothing about the owner until the owner sends their number.
	p.must(p.answer(p.a, c, domain.AnswerComing))
	told := p.texts("pcallr:" + itoa(c.ID))
	if len(told) != 1 || strings.Contains(told[0], "Koval") || strings.Contains(told[0], p.a.Phone) {
		t.Fatalf("finder told = %q", told)
	}
	mine, err := p.svc.MyCalls(ctx, p.c.ID)
	if err != nil || mine.Made[0].AnsweredBy != nil {
		t.Fatalf("finder sees = %+v, %v", mine.Made[0], err)
	}
	p.must(p.answer(p.a, c, domain.AnswerPhone))
	if told = p.texts("pcallr:" + itoa(c.ID)); len(told) != 2 || !strings.Contains(told[1], p.a.Phone) {
		t.Fatalf("finder told = %q", told)
	}
	if err := p.answer(p.a, c, domain.AnswerCant); !errors.Is(err, domain.ErrCallClosed) {
		t.Fatalf("answered again = %v", err)
	}
	// Five calls a day, and that was the fifth.
	if _, err := p.svc.Found(ctx, p.c.ID, domain.FoundInput{Code: "A40417"}, actor(p.c)); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("sixth call = %v", err)
	}
}

func TestPetFoundByPhoto(t *testing.T) {
	p := newPetEnv(t)
	if _, err := p.svc.Found(ctx, p.c.ID, domain.FoundInput{Kind: "dog"}, actor(p.c)); !field(err, "photo", "required") {
		t.Fatalf("no photo = %v", err)
	}
	label := domain.Label{Name: "Yard", CreatedAt: p.clock.Now()}
	p.must(p.r.Labels.Create(ctx, &label))
	set := domain.DefaultPetSettings
	set.AnnounceLabelID = label.ID
	_, err := p.svc.SaveSettings(ctx, set, actor(p.a))
	p.must(err)

	c := p.found(p.c, domain.FoundInput{Kind: "dog", PhotoID: p.photo(p.c), Note: "near entrance 3"})
	if len(c.Targets) != 2 {
		t.Fatalf("it reaches the owners of dogs: %+v", c.Targets)
	}
	for _, text := range p.texts("pcall:" + itoa(c.ID)) {
		if strings.Contains(text, "Bondar") || !strings.Contains(text, "entrance 3") {
			t.Fatalf("the finder is hidden until someone says it is theirs: %q", text)
		}
	}
	d := p.mkResident("+380500000009", p.apt(p.house, 9))
	seen := func(u domain.User) int {
		t.Helper()
		m, err := p.svc.MyCalls(ctx, u.ID)
		p.must(err)
		return len(m.Found) + len(m.Received)
	}
	if seen(d) != 0 || seen(p.a) != 1 {
		t.Fatal("only owners of dogs see it at first")
	}
	if err := p.answer(d, c, domain.AnswerComing); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a claim by someone who may not see it = %v", err)
	}
	// "Not mine" from everyone it reached does not end it.
	p.must(p.answer(p.a, c, domain.AnswerCant))
	p.must(p.answer(p.b, c, domain.AnswerCant))
	p.clock.Advance(16 * time.Minute)
	n, err := p.svc.RunCalls(ctx)
	p.must(err)
	told := p.texts("pcallr:" + itoa(c.ID))
	if n != 1 || len(told) != 1 || !strings.Contains(told[0], "chat") || seen(d) != 1 {
		t.Fatalf("after the wait: %d due, told %q, seen %d", n, told, seen(d))
	}
	if n, err = p.svc.RunCalls(ctx); err != nil || n != 0 {
		t.Fatalf("once only: %d, %v", n, err)
	}
	// Anyone may claim it now, and then sees who found it.
	p.must(p.answer(d, c, domain.AnswerComing))
	m, err := p.svc.MyCalls(ctx, d.ID)
	if err != nil || len(m.Received) != 1 || m.Received[0].Finder == nil || m.Received[0].Finder.Name != "Ivan Bondar" ||
		!slices.Equal(m.Received[0].Answers, []string{domain.AnswerPhone}) {
		t.Fatalf("claimed = %+v, %v", m.Received, err)
	}
	// The finder ends it.
	if err := p.svc.Close(ctx, p.a.ID, c.ID, actor(p.a)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("closed by another = %v", err)
	}
	p.must(p.svc.Close(ctx, p.c.ID, c.ID, actor(p.c)))
	if err := p.answer(d, c, domain.AnswerPhone); !errors.Is(err, domain.ErrCallClosed) {
		t.Fatalf("after the end = %v", err)
	}
	// The photo goes with the old call.
	p.clock.Advance(domain.CallKeep)
	_, err = p.svc.RunCalls(ctx)
	p.must(err)
	if _, err := p.svc.Files.Live(ctx, domain.FileOwnerPets, *c.PhotoID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the photo stays = %v", err)
	}
}

func TestPetCodeFromOutside(t *testing.T) {
	p := newPetEnv(t)
	pet, err := p.svc.CreateQR(ctx, p.a.ID, p.lara.ID, false, actor(p.a))
	p.must(err)
	link, phone, err := p.svc.QRBotLink(ctx, "https://t.me/bot", pet.QRCode)
	if err != nil || link != "https://t.me/bot?start=pet_"+pet.QRCode || phone != "" {
		t.Fatalf("page = %q, %q, %v", link, phone, err)
	}
	_, err = p.svc.Update(ctx, p.a.ID, p.lara.ID, domain.PetInput{Kind: "dog", About: "Lara", ShowPhone: true}, actor(p.a))
	p.must(err)
	if _, phone, _ = p.svc.QRBotLink(ctx, "https://t.me/bot", pet.QRCode); phone != p.a.Phone {
		t.Fatalf("the owner chose to show the phone: %q", phone)
	}
	start := func(ext string) string {
		t.Helper()
		done, err := p.svc.OnStart(ctx, "telegram", ext, "chat"+ext, domain.PetQRStartPrefix+pet.QRCode)
		if err != nil || !done {
			t.Fatalf("start = %v, %v", done, err)
		}
		return p.lastText()
	}
	// No phone, no call, whatever they write.
	start("900")
	if done, err := p.svc.OnText(ctx, "telegram", "900", "by the shop"); done || err != nil {
		t.Fatalf("text before the phone = %v, %v", done, err)
	}
	act, err := p.auth.ActivateChannel(ctx, "telegram", "900", "chat900", "", "Taras", outsiderPhone)
	if err != nil || act.Result != domain.OutsiderKnown || act.Then == nil {
		t.Fatalf("share = %+v, %v", act, err)
	}
	if done, err := p.svc.OnLocation(ctx, "telegram", "900", 50.45, 30.52); !done || err != nil {
		t.Fatalf("location = %v, %v", done, err)
	}
	calls, _, err := p.r.PetCalls.List(ctx, domain.PetCallQuery{Limit: 10})
	if err != nil || len(calls) != 1 || !calls[0].Outsider {
		t.Fatalf("calls = %+v, %v", calls, err)
	}
	c := calls[0]
	if got := p.texts("pcall:" + itoa(c.ID)); len(got) != 1 || !strings.Contains(got[0], outsiderPhone) || !strings.Contains(got[0], "50.450000,30.520000") {
		t.Fatalf("owner's message = %q", got)
	}
	// Spam closes the door for that person, and for that phone from another account.
	r, err := p.svc.OnButton(ctx, "telegram", "100", "1", "pet:a:"+itoa(c.ID)+":s")
	if err != nil || !r.Keep || r.Toast == "" {
		t.Fatalf("spam = %+v, %v", r, err)
	}
	start("901")
	_, err = p.auth.ActivateChannel(ctx, "telegram", "901", "chat901", "", "Taras", outsiderPhone)
	p.must(err)
	if r, err = p.svc.OnButton(ctx, "telegram", "901", "1", "pet:go"); err != nil || !strings.Contains(r.Text, "doesn't work") {
		t.Fatalf("blocked = %+v, %v", r, err)
	}
	// A resident who scans needs no phone; the owner is told the code works.
	start("300")
	if done, err := p.svc.OnText(ctx, "telegram", "300", "by the lift"); !done || err != nil {
		t.Fatalf("resident = %v, %v", done, err)
	}
	if text := start("100"); !strings.Contains(text, "your pet") {
		t.Fatalf("owner's own scan = %q", text)
	}
	// Turned off, the code is dead.
	set := domain.DefaultPetSettings
	set.QRCalls = false
	_, err = p.svc.SaveSettings(ctx, set, actor(p.a))
	p.must(err)
	if _, _, err := p.svc.QRBotLink(ctx, "https://t.me/bot", pet.QRCode); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("off = %v", err)
	}
}

func TestPetCallExpires(t *testing.T) {
	p := newPetEnv(t)
	c := p.found(p.c, domain.FoundInput{Code: "A40417"})
	p.clock.Advance(20 * time.Minute)
	_, err := p.svc.RunCalls(ctx)
	p.must(err)
	p.clock.Advance(24 * time.Hour)
	_, err = p.svc.RunCalls(ctx)
	p.must(err)
	if told := p.texts("pcallr:" + itoa(c.ID)); len(told) != 2 || !strings.Contains(told[1], "ended") {
		t.Fatalf("told = %q", told)
	}
	if err := p.answer(p.a, c, domain.AnswerComing); !errors.Is(err, domain.ErrCallClosed) {
		t.Fatalf("late answer = %v", err)
	}
}

// TestPetCommand walks /pet in the bot: by a photo, by a code, and what it refuses.
func TestPetCommand(t *testing.T) {
	p := newPetEnv(t)
	var img bytes.Buffer
	p.must(png.Encode(&img, image.NewGray(image.Rect(0, 0, 8, 8))))
	files := &fileMessenger{fakeMessenger: p.msgr, files: map[string][]byte{"dog": img.Bytes(), "text": []byte("not a picture")}}
	p.svc.Messengers = domain.Messengers{"telegram": files}
	p.svc.LoginLink = func(_ context.Context, _ int64, path string) (string, error) {
		return "https://example.org" + path, nil
	}
	command := func(ext string) bool {
		t.Helper()
		done, err := p.svc.OnCommand(ctx, "telegram", ext, "chat"+ext)
		p.must(err)
		return done
	}
	text := func(ext, s string) string {
		t.Helper()
		if done, err := p.svc.OnText(ctx, "telegram", ext, s); err != nil || !done {
			t.Fatalf("text %q = %v, %v", s, done, err)
		}
		return p.lastText()
	}
	file := func(ext, id string) string {
		t.Helper()
		if done, err := p.svc.OnFile(ctx, "telegram", ext, domain.IncomingFile{ID: id, Photo: true}); err != nil || !done {
			t.Fatalf("file %q = %v, %v", id, done, err)
		}
		return p.lastText()
	}
	press := func(ext, data string) domain.ButtonReply {
		t.Helper()
		r, err := p.svc.OnButton(ctx, "telegram", ext, "1", data)
		p.must(err)
		return r
	}
	has := func(got, want string) {
		t.Helper()
		if !strings.Contains(got, want) {
			t.Fatalf("got %q, want %q in it", got, want)
		}
	}
	calls := func() []domain.PetCall {
		t.Helper()
		out, _, err := p.r.PetCalls.List(ctx, domain.PetCallQuery{Limit: 10})
		p.must(err)
		return out
	}

	if !p.svc.InMenuFor(ctx, p.c) || p.svc.InMenuFor(ctx, domain.User{}) {
		t.Fatal("the command is in the menu of residents only")
	}
	if command("999") {
		t.Fatal("a stranger gets the bot's help")
	}
	// Nothing waits for a photo before the command.
	if done, err := p.svc.OnFile(ctx, "telegram", "300", domain.IncomingFile{ID: "dog"}); done || err != nil {
		t.Fatalf("a photo out of nowhere = %v, %v", done, err)
	}

	// By a photo, with the place on the map. The rest of an album says nothing.
	command("300")
	has(p.lastText(), "Send its photo")
	has(file("300", "text"), "can't take this file")
	has(file("300", "gone"), "could not read")
	has(file("300", "dog"), "Who is in the photo")
	n := len(p.msgr.sends)
	file("300", "dog")
	if len(p.msgr.sends) != n {
		t.Fatal("an album's second photo was answered")
	}
	has(text("300", "a dog"), "Who is in the photo")
	has(press("300", "pet:k:dog").Text, "Where is the animal")
	if done, err := p.svc.OnLocation(ctx, "telegram", "300", 50.45, 30.52); !done || err != nil {
		t.Fatalf("location = %v, %v", done, err)
	}
	has(p.lastText(), "got the photo")
	got := calls()
	if len(got) != 1 || got[0].Via != domain.PetViaPhoto || got[0].PhotoID == nil || got[0].Lat == nil || len(got[0].Targets) != 2 {
		t.Fatalf("calls = %+v", got)
	}
	has(press("300", "pet:f").Text, "/pet") // the dialog is over

	// By the code on the tag: a refusal lets the finder type again or send a photo.
	command("300")
	has(text("300", "1"), "does not look like")
	has(text("300", "B11111"), "Nobody here has registered")
	has(text("300", "a40417"), "Where is the animal")
	has(text("300", strings.Repeat("x", 201)), "Too long")
	has(text("300", "by the lift"), "owner has got")
	if got = calls(); len(got) != 2 {
		t.Fatalf("calls = %+v", got)
	}
	command("100")
	has(text("100", "A40417"), "your own pet")

	// Nobody has a pet of the kind: said at once, and never "the owner still has the message".
	command("300")
	file("300", "dog")
	press("300", "pet:k:other")
	has(press("300", "pet:f").Text, "no one to send")
	id := calls()[0].ID
	p.clock.Advance(time.Hour)
	_, err := p.svc.RunCalls(ctx)
	p.must(err)
	if told := p.texts("pcallr:" + itoa(id)); len(told) != 0 {
		t.Fatalf("told = %q", told)
	}

	// The scanner is in the cabinet.
	command("300")
	if r := press("300", "pet:s"); len(r.Keyboard) != 1 || r.Keyboard[0][0].URL != "https://example.org/my/pets?found=1" {
		t.Fatalf("scanner = %+v", r)
	}
	if done, _ := p.svc.OnText(ctx, "telegram", "300", "A40417"); done {
		t.Fatal("the dialog goes on after the scanner was opened")
	}
	command("300")
	press("300", "pet:x")
	if done, _ := p.svc.OnText(ctx, "telegram", "300", "A40417"); done {
		t.Fatal("the dialog goes on after Cancel")
	}
}
