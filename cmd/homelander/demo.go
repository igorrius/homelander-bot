package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

// The demo runs the whole service on a throwaway database filled with a made-up community, with
// an offline Telegram instead of the real one. It is for screenshots and for trying the panel;
// every name, phone and address in it is invented. Never point it at real data.

const demoBotID = 1 // offlineTelegram's own user id

// runDemo seeds the demo community, prints one JSON line with the address and the session cookies
// of an admin and a resident, and serves until ctx ends.
func runDemo(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", "127.0.0.1:8090", "listen address")
	lang := fs.String("lang", "uk", "language of the demo content: uk or en")
	dir := fs.String("dir", "", "data folder (default: a new temporary folder, removed on exit)")
	// A public-looking address keeps the screenshots free of the "works only on this computer"
	// warning; the demo itself is still served on addr.
	publicURL := fs.String("public-url", "https://homes.example.org", "PUBLIC_URL the demo pretends to have")
	// Everything the offline Telegram is asked to send or edit, as JSON with the photos and documents beside it.
	dump := fs.String("telegram-dump", "", "folder to write what the bot would send to Telegram (for walkthroughs)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	text, ok := demoTexts[*lang]
	if !ok {
		return fmt.Errorf("demo: --lang must be uk or en")
	}
	if *dir == "" {
		d, err := os.MkdirTemp("", "homelander-demo-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(d) }()
		*dir = d
	}
	port := (*addr)[strings.LastIndex(*addr, ":")+1:]
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	env := map[string]string{
		"APP_SECRET": hex.EncodeToString(secret), "PUBLIC_URL": *publicURL,
		"TELEGRAM_BOT_TOKEN": demoBotToken, "HTTP_ADDR": *addr, "DATABASE_PATH": *dir + "/homelander.db",
		"BOOTSTRAP_ADMIN_PHONE": demoAdminPhone, "DEFAULT_LOCALE": *lang, "UPDATE_CHECK_DISABLED": "true",
		"LOG_LEVEL": "error",
	}
	tg := &offlineTelegram{username: "homelander_demo_bot", botAdmin: true, dumpDir: *dump}
	if *dump != "" {
		if err := os.MkdirAll(*dump, 0o750); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runWith(ctx, func(k string) string { return env[k] }, stderr, func(string) (telegram.API, error) { return tg, nil })
	}()

	base := "http://localhost:" + port
	if err := waitHealthy(ctx, base, done); err != nil {
		return err
	}
	s := &seeder{base: base, tg: tg, t: text}
	out, err := s.run()
	if err == nil {
		err = markMigrated(ctx, *dir+"/homelander.db", s.migrated)
	}
	if err == nil {
		err = demoHistory(ctx, *dir+"/homelander.db")
	}
	if err != nil {
		cancel()
		return errors.Join(fmt.Errorf("demo: %w", err), <-done)
	}
	line, _ := json.Marshal(out)
	if _, err := fmt.Fprintln(stdout, string(line)); err != nil {
		return err
	}
	return <-done
}

// markMigrated makes the premises of a house look as the upgrade from apartment ranges leaves them
// (origin "migrated", not hand-made): the API can only add premises by hand. Demo database only.
func markMigrated(ctx context.Context, path string, house int64) error {
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	_, err = db.ExecContext(ctx, `UPDATE premises SET origin = 'migrated' WHERE house_id = ?`, house)
	return err
}

// demoHistory gives the charts of the Overview a month to show: messages in the chats by day, and people and cars
// that came one by one instead of all at once. Demo database only.
func demoHistory(ctx context.Context, path string) error {
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	for _, q := range []string{
		`WITH RECURSIVE d(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM d WHERE n < 40),
			place(chat_id, thread_id) AS (
				SELECT t.chat_id, t.external_id FROM chat_topics t JOIN chats c ON c.id = t.chat_id WHERE c.state = 'accepted'
				UNION SELECT id, '' FROM chats WHERE state = 'accepted' AND id NOT IN (SELECT chat_id FROM chat_topics)),
			ranked AS (SELECT *, row_number() OVER (ORDER BY chat_id, thread_id) AS k FROM place)
			INSERT INTO chat_activity (day, chat_id, thread_id, messages)
			SELECT date('now', '-' || n || ' days'), chat_id, thread_id, 2 + (n * 7 + k * 5) % 11 + 12 / k FROM d, ranked WHERE true
			ON CONFLICT DO NOTHING`,
		`UPDATE residencies SET created_at = strftime('%Y-%m-%dT%H:%M:%S.000000000Z', created_at, '-' || (id * 5 % 34) || ' days')`,
		`UPDATE vehicles SET created_at = strftime('%Y-%m-%dT%H:%M:%S.000000000Z', created_at, '-' || (id * 8 % 27) || ' days')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("demo history: %w", err)
		}
	}
	return nil
}

// demoStartBudget is how long the demo waits for the service: a fresh database runs every migration first, which
// takes a few seconds under the race detector and more on a busy CI runner.
const demoStartBudget = time.Minute

func waitHealthy(ctx context.Context, base string, done <-chan error) error {
	for deadline := time.Now().Add(demoStartBudget); time.Now().Before(deadline); {
		select {
		case err := <-done:
			return fmt.Errorf("demo: the service stopped: %w", err)
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if r, err := http.Get(base + "/healthz"); err == nil {
			_ = r.Body.Close()
			if r.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	return errors.New("demo: the service did not start")
}

// demoOutput is what the screenshot script needs.
type demoOutput struct {
	URL      string     `json:"url"`
	Admin    demoCookie `json:"admin"`
	Resident demoCookie `json:"resident"`
	// ModuleProposal is the demo agent's proposal to install the weather module; AgentConsent is the
	// consent screen of a second agent connection, waiting for the admin.
	ModuleProposal int64  `json:"moduleProposal"`
	AgentConsent   string `json:"agentConsent"`
}

type demoCookie struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// seeder drives the HTTP API like the admin panel would. The first error stops every later call.
type seeder struct {
	base string
	tg   *offlineTelegram
	t    demoText
	err  error
	msg  int64
	// migrated is the house left as the upgrade from apartment ranges leaves it.
	migrated int64
	// agreed are the "<cookie> <purpose>" consents already given.
	agreed map[string]bool
}

// agree gives the person's consent to a purpose, as the cabinet asks them to before the first use.
func (s *seeder) agree(cookie, purpose string) {
	if s.agreed == nil {
		s.agreed = map[string]bool{}
	}
	if s.err != nil || s.agreed[cookie+" "+purpose] {
		return
	}
	var c struct {
		Given      bool  `json:"given"`
		DocumentID int64 `json:"documentId"`
	}
	s.call("GET", "/api/v1/me/consents/"+purpose, cookie, nil, &c)
	if !c.Given {
		s.call("POST", "/api/v1/me/consents", cookie, map[string]any{"purpose": purpose, "documentId": c.DocumentID}, nil)
	}
	s.agreed[cookie+" "+purpose] = true
}

// upload posts a file as the multipart field "file".
func (s *seeder) upload(path, cookie, name string, data []byte) {
	if s.err != nil {
		return
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", s.base+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.Header.Set("Cookie", cookie)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		s.err = err
		return
	}
	defer func() { _ = r.Body.Close() }()
	if r.StatusCode >= 300 {
		b, _ := io.ReadAll(r.Body)
		s.err = fmt.Errorf("POST %s = %d %s", path, r.StatusCode, b)
	}
}

func (s *seeder) call(method, path, cookie string, body, out any) {
	if s.err != nil {
		return
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, s.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "homelander")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		s.err = err
		return
	}
	defer func() { _ = r.Body.Close() }()
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode >= 300 {
		s.err = fmt.Errorf("%s %s = %d %s", method, path, r.StatusCode, b)
		return
	}
	if out != nil && len(b) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			s.err = fmt.Errorf("%s %s: %w", method, path, err)
		}
	}
}

// login signs a linked person in with the code the bot sends them.
func (s *seeder) login(phone string, chat int64) demoCookie {
	if s.err != nil {
		return demoCookie{}
	}
	s.call("POST", "/api/v1/auth/code", "", map[string]string{"phone": phone}, nil)
	code, ok := s.tg.await(chat, regexp.MustCompile(`\b\d{6}\b`), 10*time.Second)
	if !ok {
		s.err = fmt.Errorf("no login code for %s", phone)
		return demoCookie{}
	}
	body, _ := json.Marshal(map[string]string{"phone": phone, "code": code})
	req, _ := http.NewRequest("POST", s.base+"/api/v1/auth/verify", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "homelander")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		s.err = err
		return demoCookie{}
	}
	_ = r.Body.Close()
	for _, c := range r.Cookies() {
		return demoCookie{c.Name, c.Value}
	}
	s.err = fmt.Errorf("no session cookie for %s", phone)
	return demoCookie{}
}

// share makes a Telegram user share their own phone with the bot.
func (s *seeder) share(id int64, first, phone string) {
	s.msg++
	s.tg.push(&gotgbot.Message{MessageId: s.msg, Chat: gotgbot.Chat{Id: id, Type: "private"},
		From:    &gotgbot.User{Id: id, FirstName: first, LanguageCode: s.t.lang},
		Contact: &gotgbot.Contact{PhoneNumber: strings.TrimPrefix(phone, "+"), UserId: id, FirstName: first}})
}

// say posts a message in a group or a forum topic.
func (s *seeder) say(chat gotgbot.Chat, topic int64, from demoPerson, text string) {
	s.msg++
	m := &gotgbot.Message{MessageId: s.msg, Chat: chat, From: &gotgbot.User{Id: from.tg, FirstName: from.first, LastName: from.last}, Text: text}
	if topic != 0 {
		m.MessageThreadId, m.IsTopicMessage = topic, true
	}
	s.tg.push(m)
}

const demoAdminPhone = "+380500000001"

func (s *seeder) run() (demoOutput, error) {
	t := s.t
	admin := demoPerson{tg: 42, first: t.adminFirst, last: t.adminLast, phone: demoAdminPhone}

	// The first admin activates in the bot and signs in.
	s.share(admin.tg, admin.first, admin.phone)
	if _, ok := s.tg.await(admin.tg, regexp.MustCompile(`/admin`), 10*time.Second); !ok {
		return demoOutput{}, errors.New("the bootstrap admin was not created")
	}
	ac := s.login(admin.phone, admin.tg)
	cookie := ac.Name + "=" + ac.Value
	var me struct{ ID int64 }
	s.call("GET", "/api/v1/me", cookie, nil, &me)
	s.call("PATCH", fmt.Sprintf("/api/v1/admin/users/%d", me.ID), cookie, map[string]any{"firstName": admin.first, "lastName": admin.last}, nil)
	// The demo shows every built-in module; most of them start off in a new community.
	for _, code := range []string{"polls", "property", "projects", "guestpasses"} {
		s.call("PUT", "/api/v1/admin/modules/"+code, cookie, map[string]any{"enabled": true}, nil)
	}

	// Houses and their housing stock; owner and tenant exist from the start.
	houses, premise := s.stock(cookie)
	var statuses []struct {
		ID   int64  `json:"id"`
		Code string `json:"code"`
	}
	s.call("GET", "/api/v1/admin/statuses", cookie, nil, &statuses)
	status := map[string]int64{}
	for _, st := range statuses {
		status[st.Code] = st.ID
	}

	// Chats: the community forum and the admins' journal, both added by the admin.
	forum := gotgbot.Chat{Id: -1001000000101, Type: "supergroup", Title: t.forumTitle, IsForum: true}
	journal := gotgbot.Chat{Id: -1001000000102, Type: "supergroup", Title: t.journalTitle}
	adminUser := gotgbot.User{Id: admin.tg, FirstName: admin.first}
	botAdmin := gotgbot.ChatMemberAdministrator{User: gotgbot.User{Id: demoBotID, IsBot: true, FirstName: "Bot"},
		CanRestrictMembers: true, CanDeleteMessages: true, CanPinMessages: true, CanManageTopics: true}
	for _, c := range []gotgbot.Chat{forum, journal} {
		s.tg.pushUpdate(gotgbot.Update{MyChatMember: &gotgbot.ChatMemberUpdated{Chat: c, From: adminUser, Date: time.Now().Unix(),
			OldChatMember: gotgbot.ChatMemberLeft{User: botAdmin.User}, NewChatMember: botAdmin}})
	}
	// The forum's topics show up from messages in them.
	topics := []int64{11, 12, 13}
	for i, name := range t.topics {
		s.msg++
		s.tg.push(&gotgbot.Message{MessageId: s.msg, Chat: forum, From: &adminUser, MessageThreadId: topics[i], IsTopicMessage: true,
			Text: t.topicHello[i], ReplyToMessage: &gotgbot.Message{MessageId: topics[i], Chat: forum,
				ForumTopicCreated: &gotgbot.ForumTopicCreated{Name: name}}})
	}
	type chatJSON struct {
		ID         int64  `json:"id"`
		ExternalID string `json:"externalId"`
		Title      string `json:"title"`
		Topics     []struct {
			ID    int64  `json:"id"`
			Title string `json:"title"`
		} `json:"topics"`
	}
	var chats []chatJSON
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && s.err == nil; time.Sleep(50 * time.Millisecond) {
		s.call("GET", "/api/v1/admin/chats", cookie, nil, &chats)
		if len(chats) == 2 {
			for _, c := range chats {
				if c.Title == forum.Title && len(c.Topics) == len(topics) {
					deadline = time.Time{}
				}
			}
		}
	}
	byTitle := map[string]chatJSON{}
	for _, c := range chats {
		byTitle[c.Title] = c
	}
	forumID, journalID := byTitle[forum.Title].ID, byTitle[journal.Title].ID
	if forumID == 0 || journalID == 0 || len(byTitle[forum.Title].Topics) != len(topics) {
		return demoOutput{}, fmt.Errorf("chats did not show up: %+v (%w)", chats, s.err)
	}
	var newsTopic int64
	for _, tp := range byTitle[forum.Title].Topics {
		if tp.Title == t.topics[0] {
			newsTopic = tp.ID
		}
	}
	for _, title := range []string{forum.Title, journal.Title} {
		s.call("POST", fmt.Sprintf("/api/v1/admin/chats/%d/unmute", byTitle[title].ID), cookie, nil, nil)
	}

	// Labels: where the news, the application notices and the backups go.
	label := map[string]int64{}
	for _, l := range t.labels {
		var out struct{ ID int64 }
		s.call("POST", "/api/v1/admin/labels", cookie, map[string]string{"name": l.name, "description": l.description}, &out)
		label[l.name] = out.ID
	}
	s.call("PUT", fmt.Sprintf("/api/v1/admin/topics/%d/labels", newsTopic), cookie, map[string]any{"labelIds": []int64{label["residents"]}}, nil)
	s.call("PUT", fmt.Sprintf("/api/v1/admin/chats/%d/labels", journalID), cookie, map[string]any{"labelIds": []int64{label["journal"], label["backups"]}}, nil)
	s.call("PUT", "/api/v1/admin/settings/notifications", cookie, map[string]any{"routes": map[string]any{
		"applications": map[string]any{"to": "labels", "labelIds": []any{label["journal"]}}}}, nil)

	// Residents: invited by the admin with their premises and activated without Telegram, then linked in the bot by
	// sharing their phone.
	var people []demoPerson
	for i, p := range t.residents {
		p.tg = int64(1001 + i)
		p.phone = fmt.Sprintf("+3805000001%02d", i+1)
		st := status["owner"]
		if i%4 == 3 {
			st = status["tenant"]
		}
		home := demoHomes[i%len(demoHomes)]
		premises := []map[string]any{{"premiseId": premise(houses[home.house], home.number), "statusId": st}}
		// A few have a second premise that does not vote by default: a storage room, a parking place.
		if extra, ok := demoExtras[i]; ok {
			premises = append(premises, map[string]any{"premiseId": premise(houses[extra.house], t.prefix(extra.number)), "statusId": st})
		}
		var created struct {
			Invitation struct{ ID int64 } `json:"invitation"`
		}
		s.call("POST", "/api/v1/admin/invitations", cookie, map[string]any{"phone": p.phone, "firstName": p.first, "lastName": p.last,
			"premises": premises}, &created)
		s.call("POST", fmt.Sprintf("/api/v1/admin/invitations/%d/activate", created.Invitation.ID), cookie, nil, nil)
		s.share(p.tg, p.first, p.phone)
		people = append(people, p)
	}
	for _, p := range people {
		if _, ok := s.tg.await(p.tg, regexp.MustCompile(`.`), 10*time.Second); !ok && s.err == nil {
			s.err = fmt.Errorf("%s was not activated", p.first)
		}
	}
	// Applications that wait for a decision: people who started in the bot and filled in the form.
	var opts struct {
		Statuses []struct {
			ID int64 `json:"id"`
		} `json:"statuses"`
	}
	s.call("GET", "/api/v1/register/options", "", nil, &opts)
	for i, p := range t.applicants {
		p.tg = int64(2001 + i)
		p.phone = fmt.Sprintf("+3805000002%02d", i+1)
		s.share(p.tg, p.first, p.phone)
		// The bot's button opens the form as a Telegram Mini App (https) or is a
		// link with a token (http); the Mini App proves the account with signed launch data.
		link, ok := s.tg.await(p.tg, regexp.MustCompile(`/register(#t=[A-Za-z0-9_-]+)?$`), 10*time.Second)
		if !ok {
			if s.err == nil {
				s.err = fmt.Errorf("no registration link for %s", p.first)
			}
			break
		}
		proof := map[string]any{"initData": telegram.SignInitData(demoBotToken, p.tg, time.Now())}
		if _, tok, found := strings.Cut(link, "#t="); found {
			proof = map[string]any{"token": tok}
		}
		s.call("POST", "/api/v1/register", "", mergeMaps(proof, map[string]any{"firstName": p.first, "lastName": p.last,
			"premiseId": premise(houses[demoApplicants[i%len(demoApplicants)].house], demoApplicants[i%len(demoApplicants)].number),
			"statusId":  opts.Statuses[i%len(opts.Statuses)].ID, "consent": true, "ageConfirmed": true, "locale": t.lang}), nil)
	}

	// Neighbours talk in the forum, so the bot has seen them there.
	for i, line := range t.chatter {
		p := people[i%len(people)]
		s.say(forum, topics[1+i%2], p, line)
	}

	// Pages: the chat rules (cited by penalties) and the contacts for residents.
	rules := s.page(cookie, "rules", "public", t.rulesTitle, t.rulesBody, t.rulesNote)
	s.page(cookie, "contacts", "residents", t.contactsTitle, t.contactsBody, t.contactsNote)
	s.call("PUT", "/api/v1/admin/simple-pages/settings", cookie, map[string]any{"defaultRulesPageId": rules, "rulesOverrides": []any{}}, nil)

	// The feed: published posts reach the news topic; one draft waits. The
	// first (the hot water) is important: pinned for three more days.
	s.call("PUT", "/api/v1/admin/feed/settings", cookie, map[string]any{"defaultLabelIds": []int64{label["residents"]}}, nil)
	for i, body := range t.posts {
		var p struct{ ID int64 }
		post := map[string]any{"body": body}
		if i == 0 {
			post["important"] = true
			post["relevantUntil"] = time.Now().Add(72 * time.Hour).Truncate(time.Hour).UTC().Format(time.RFC3339)
		}
		s.call("POST", "/api/v1/admin/feed/posts", cookie, post, &p)
		if i < len(t.posts)-1 {
			s.call("POST", fmt.Sprintf("/api/v1/admin/feed/posts/%d/publish", p.ID), cookie, map[string]any{"labelIds": []int64{label["residents"]}}, nil)
		}
	}

	// Data shown on the home page and to residents.
	s.call("POST", "/api/v1/admin/data", cookie, map[string]any{"key": "house.office", "kind": "value", "valueType": "localized_text",
		"description": t.officeDescription, "visibility": "public", "value": t.office}, nil)
	s.call("POST", "/api/v1/admin/data", cookie, map[string]any{"key": "house.emergency", "kind": "table", "description": t.emergencyDescription,
		"visibility": "public", "columns": []map[string]string{{"name": "service", "label": t.serviceColumn, "type": "text"},
			{"name": "phone", "label": t.phoneColumn, "type": "phone"}}}, nil)
	var rows []map[string]any
	for i, r := range t.emergency {
		rows = append(rows, map[string]any{"position": i, "cells": map[string]string{"service": r[0], "phone": r[1]}})
	}
	s.call("PUT", "/api/v1/admin/data/house.emergency/rows", cookie, map[string]any{"rows": rows}, nil)
	s.call("PUT", "/api/v1/admin/site", cookie, map[string]any{
		"communityName": map[string]string{"uk": demoTexts["uk"].community, "en": demoTexts["en"].community},
		"welcomeText":   map[string]string{"uk": demoTexts["uk"].welcome, "en": demoTexts["en"].welcome},
		"defaultLocale": t.lang,
		"homeItems": []map[string]any{{"key": "house.office", "title": map[string]string{"uk": "Офіс", "en": "Office"}},
			{"key": "house.emergency", "title": map[string]string{"uk": "Аварійні служби", "en": "Emergency services"}}},
	}, nil)

	// Penalties: on, with a few given from the panel citing the rules.
	s.call("PUT", "/api/v1/admin/modules/penalties", cookie, map[string]any{"enabled": true}, nil)
	resident := people[0]
	give := func(p demoPerson, kind, duration, anchor, note string) {
		in := map[string]any{"kind": kind, "messenger": "telegram", "externalId": fmt.Sprint(p.tg), "name": p.first + " " + p.last,
			"chatIds": []int64{forumID}, "duration": duration, "note": note}
		if anchor != "" {
			in["rule"] = map[string]any{"pageId": rules, "edition": 1, "anchor": anchor}
		}
		s.call("POST", "/api/v1/admin/penalties", cookie, in, nil)
	}
	give(people[3], "mute", "1d", "2.1", t.notes[0])
	give(people[5], "no_media", "7d", "2.2", t.notes[1])
	give(people[6], "warning", "", "1.2", t.notes[2])
	give(resident, "warning", "", "2.3", t.notes[3])

	rc := s.login(resident.phone, resident.tg)
	// The resident agreed to the account rules when registering, so the cabinet asks nothing.
	s.agree(rc.Name+"="+rc.Value, "users.account")
	var mine struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}
	s.call("GET", "/api/v1/me/penalties", rc.Name+"="+rc.Value, nil, &mine)
	if len(mine.Items) > 0 {
		s.call("POST", fmt.Sprintf("/api/v1/me/penalties/%d/appeal", mine.Items[0].ID), rc.Name+"="+rc.Value, map[string]string{"text": t.appeal}, nil)
	}
	s.polls(cookie, people, status["owner"], label["residents"])
	s.property(cookie, houses, premise, people)
	s.cabinetSubmissions(cookie, rc, houses, premise, people)
	s.projects(cookie, rc, houses, premise, people, label["residents"])
	neighbour := s.vehicles(cookie, rc, people)
	s.pets(cookie, rc, neighbour)
	s.doorbell(cookie, houses)
	s.requests(cookie, rc, neighbour, houses, people)
	s.meetings(cookie, label["residents"])
	s.documents(cookie)
	if s.err != nil {
		return demoOutput{}, s.err
	}
	// The demo's AI agent builds the weather module and proposes it to the admins.
	s.call("PATCH", fmt.Sprintf("/api/v1/admin/users/%d", me.ID), cookie, map[string]any{"isMcp": true}, nil)
	proposal, consent := s.agent(cookie, fmt.Sprintf("chat:%d", forumID))
	if s.err != nil {
		return demoOutput{}, s.err
	}
	return demoOutput{URL: s.base, Admin: ac, Resident: rc, ModuleProposal: proposal, AgentConsent: consent}, nil
}

// polls makes a finished poll with results and an open owners' poll a few
// owners voted in; the demo resident (people[0], an owner) has not voted yet.
func (s *seeder) polls(cookie string, people []demoPerson, owner, residents int64) {
	t := s.t
	var all []struct {
		ID int64 `json:"id"`
	}
	s.call("GET", "/api/v1/admin/statuses", cookie, nil, &all)
	statuses := make([]int64, 0, len(all))
	for _, st := range all {
		statuses = append(statuses, st.ID)
	}
	create := func(in map[string]any) int64 {
		var p struct {
			ID int64 `json:"id"`
		}
		s.call("POST", "/api/v1/admin/polls", cookie, in, &p)
		s.call("POST", fmt.Sprintf("/api/v1/admin/polls/%d/publish", p.ID), cookie, nil, nil)
		return p.ID
	}
	// People vote with the buttons of the ballot the bot sent them, as in Telegram.
	answer := map[string][2]string{"uk": {"За", "Проти"}, "en": {"For", "Against"}}[t.lang]
	vote := func(id int64, who []int, answers []int) {
		for i, n := range who {
			p := people[n]
			from := gotgbot.User{Id: p.tg, FirstName: p.first, LanguageCode: t.lang}
			if !s.tg.pressPoll(p.tg, id, answer[answers[i%len(answers)]], from, 10*time.Second) && s.err == nil {
				s.err = fmt.Errorf("no ballot of poll %d for %s", id, p.first)
			}
		}
		// Wait until the bot counted them.
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && s.err == nil; time.Sleep(50 * time.Millisecond) {
			var p struct {
				Result struct {
					Cast int `json:"cast"`
				} `json:"result"`
			}
			s.call("GET", fmt.Sprintf("/api/v1/admin/polls/%d", id), cookie, nil, &p)
			if p.Result.Cast >= len(who) {
				return
			}
		}
	}
	ends := func(d time.Duration) string { return time.Now().Add(d).Truncate(time.Hour).UTC().Format(time.RFC3339) }
	done := create(map[string]any{"question": t.pollDone, "statusIds": statuses, "labelIds": []int64{residents}, "endsAt": ends(48 * time.Hour),
		"ruleOption": 0, "rulePercent": 50, "ruleBase": "cast", "openVote": true})
	vote(done, []int{1, 2, 3, 4, 5, 6, 7}, []int{0, 0, 1})
	s.call("POST", fmt.Sprintf("/api/v1/admin/polls/%d/close", done), cookie, nil, nil)
	open := create(map[string]any{"question": t.pollOpen, "description": t.pollOpenDescription, "statusIds": []int64{owner},
		"labelIds": []int64{residents}, "endsAt": ends(5 * 24 * time.Hour)})
	vote(open, []int{1, 2, 4, 5}, []int{0, 1, 0})

	// An advanced poll (a questionnaire) next to the simple ones; it waits for the demo resident's answers.
	sv := demoSurveys[t.lang]
	var q struct {
		ID int64 `json:"id"`
	}
	s.call("POST", "/api/v1/admin/questionnaires", cookie, map[string]any{"title": sv[0], "description": sv[1], "audience": "premise",
		"statusIds": statuses, "labelIds": []int64{residents}, "resultsVisible": true, "allowEdit": true, "endsAt": ends(7 * 24 * time.Hour),
		"schema": map[string]any{"pages": []any{map[string]any{"id": "p1", "questions": []any{
			map[string]any{"id": "premise", "type": "premise"},
			map[string]any{"id": "rating", "type": "scale", "title": sv[2], "required": true},
			map[string]any{"id": "day", "type": "single", "title": sv[3], "options": []any{
				map[string]any{"id": "sat", "text": sv[4]}, map[string]any{"id": "sun", "text": sv[5]}}},
		}}}}}, &q)
	s.call("POST", fmt.Sprintf("/api/v1/admin/questionnaires/%d/publish", q.ID), cookie, nil, nil)
}

// demoSurveys is the demo's advanced poll by language: title, introduction, a scale question and a choice question
// with its two options.
var demoSurveys = map[string][6]string{
	"uk": {"Чистота в під'їздах", "Кілька питань про прибирання: відповідь від кожної квартири.",
		"Як ви оцінюєте прибирання під'їзду?", "Коли зручніше прибирати двір разом?", "У суботу зранку", "У неділю вдень"},
	"en": {"Clean entrances", "A few questions about the cleaning: one answer per apartment.",
		"How do you rate the cleaning of your entrance?", "When is a joint yard clean-up best?", "Saturday morning", "Sunday afternoon"},
}

// page creates a simple page and publishes its first edition; it returns the page id.
func (s *seeder) page(cookie, slug, visibility, title, body, note string) int64 {
	var created struct {
		Page struct {
			ID int64 `json:"id"`
		} `json:"page"`
		DraftID int64 `json:"draftId"`
	}
	s.call("POST", "/api/v1/admin/simple-pages", cookie, map[string]any{"slug": slug, "visibility": visibility,
		"title": map[string]string{s.t.lang: title}}, &created)
	draft := fmt.Sprintf("/api/v1/admin/simple-pages/versions/%d", created.DraftID)
	var v struct {
		UpdatedAt string `json:"updatedAt"`
	}
	s.call("GET", draft, cookie, nil, &v)
	s.call("PATCH", draft, cookie, map[string]any{"body": map[string]string{s.t.lang: body}, "note": note, "updatedAt": v.UpdatedAt}, nil)
	s.call("POST", draft+"/publish", cookie, nil, nil)
	return created.Page.ID
}

type demoPerson struct {
	tg          int64
	first, last string
	phone       string
}

type demoHouse struct {
	name, address string
}

type demoLabel struct{ name, description string }

// demoHome is where a demo resident lives: a house (by its place in demoText.houses) and a number.
type demoHome struct {
	house  int
	number string
}

// Where the demo residents live, in turn; the first is the demo resident. They all vote in the
// demo's polls, so each has exactly one apartment. House 4 is the house with entrances (stock).
var demoHomes = []demoHome{{0, "17"}, {1, "58"}, {0, "23"}, {1, "77"}, {0, "31"}, {1, "96"}, {0, "38"}, {1, "120"},
	{1, "1000"}, {0, "40"}, {1, "64"}, {4, "12"}}

// demoApplicants are the flats people applied for.
var demoApplicants = []demoHome{{0, "20"}, {1, "51"}, {1, "101"}}

// demoExtras are second premises of some residents (by their index), of people who do not vote
// twice in the demo polls: prefixed numbers get the
// language's prefix ("П-", "P-"…).
var demoExtras = map[int]demoHome{0: {1, "S-4"}, 1: {0, "P-7"}, 8: {0, "C-2"}}

// demoText is everything the demo community says, in one language. All of it is invented.
type demoText struct {
	lang                                      string
	community, welcome                        string
	adminFirst, adminLast                     string
	houses                                    []demoHouse
	parking                                   demoHouse // a separate parking building
	entrances                                 demoHouse // a small five-storey house with four entrances
	prefixes                                  map[string]string
	shopNote, boilerNote, boilerNumber        string
	forumTitle, journalTitle                  string
	topics, topicHello                        []string
	labels                                    []demoLabel
	residents, applicants                     []demoPerson
	chatter                                   []string
	rulesTitle, rulesBody, rulesNote          string
	contactsTitle, contactsBody, contactsNote string
	posts                                     []string
	officeDescription                         string
	office                                    map[string]string
	emergencyDescription                      string
	serviceColumn, phoneColumn                string
	emergency                                 [][2]string
	notes                                     []string
	appeal                                    string
	pollOpen, pollOpenDescription, pollDone   string
	moduleNote                                string // the demo agent's note on its module proposal
}

func people(names ...string) []demoPerson {
	out := make([]demoPerson, 0, len(names))
	for _, n := range names {
		first, last, _ := strings.Cut(n, " ")
		out = append(out, demoPerson{first: first, last: last})
	}
	return out
}

var demoTexts = map[string]demoText{
	"uk": {
		lang:       "uk",
		community:  "Липовий квартал",
		welcome:    "Сайт мешканців чотирьох будинків Липового кварталу: новини, правила й контакти в одному місці.",
		adminFirst: "Ганна", adminLast: "Демченко",
		houses: []demoHouse{
			{"Будинок 1", "вул. Прикладна, 1"},
			{"Будинок 2", "вул. Прикладна, 3"},
			{"Будинок 3", "вул. Прикладна, 5"},
		},
		parking:   demoHouse{"Паркінг", "вул. Прикладна, 7"},
		entrances: demoHouse{"Будинок 4", "вул. Прикладна, 9"},
		prefixes:  map[string]string{"P": "П-", "C": "Н-", "S": "К-", "T": "Т-"},
		shopNote:  "Аптека, вхід з вулиці", boilerNote: "Котельня на весь квартал", boilerNumber: "Т-К1",
		forumTitle: "Липовий квартал · мешканці", journalTitle: "Адміністратори · журнал",
		topics:     []string{"Новини", "Двір і паркінг", "Барахолка"},
		topicHello: []string{"Тут будуть новини кварталу.", "Пишіть про двір і паркінг сюди.", "Віддам, продам, обміняю."},
		labels: []demoLabel{
			{"residents", "Новини для всіх мешканців"},
			{"journal", "Закритий журнал адміністраторів"},
			{"backups", "Зашифровані резервні копії"},
		},
		residents: people("Олена Коваленко", "Андрій Мельник", "Ірина Бондар", "Тарас Шевчук", "Марія Ткаченко", "Дмитро Кравець",
			"Наталія Олійник", "Сергій Поліщук", "Юлія Савченко", "Богдан Руденко", "Оксана Лисенко", "Віктор Гончар"),
		applicants: people("Катерина Мороз", "Павло Ковальчук", "Софія Литвин"),
		chatter: []string{"Хтось бачив, хто лишив машину біля шлагбаума?", "Віддам дитячий велосипед, 16 дюймів.",
			"Дякую всім, хто вийшов на прибирання!", "Коли полагодять ліхтар біля другого підʼїзду?"},
		rulesTitle: "Правила чату",
		rulesBody: "## 1. Загальне\n1. Чат — для мешканців Липового кварталу.\n2. Пишіть по темі: двір, будинок, сусідські справи.\n" +
			"3. Не публікуйте чужі телефони й адреси.\n\n## 2. Повага\n1. Без образ, погроз і переходу на особистості.\n" +
			"2. Без реклами й розсилок.\n3. Медіа — лише за темою чату.\n\n## 3. Модерація\n1. Адміністратори можуть видати попередження, " +
			"обмеження або бан.\n2. Покарання можна оскаржити кнопкою в повідомленні від бота.\n",
		rulesNote:     "Перша редакція",
		contactsTitle: "Контакти",
		contactsBody: "## Керівна компанія\nПн–Пт, 9:00–18:00, офіс у будинку 2.\n\n## Аварійні служби\n" +
			"Телефони — на головній сторінці сайту.\n",
		contactsNote: "Перша редакція",
		posts: []string{
			"3 грудня з 10:00 до 16:00 не буде гарячої води в будинках 1 і 2: планові роботи на тепловому пункті.",
			"У суботу об 11:00 — толока у дворі. Рукавички й мішки будуть, приходьте з дітьми!",
			"Нові коди домофона роздамо в чаті кожного підʼїзду до кінця тижня.",
			"Загальні збори співвласників — 14 грудня о 18:00 у холі будинку 2. Порядок денний — згодом.",
		},
		officeDescription:    "Години роботи офісу керівної компанії",
		office:               map[string]string{"uk": "Офіс у будинку 2: пн–пт, 9:00–18:00", "en": "Office in house 2: Mon–Fri, 9:00–18:00"},
		emergencyDescription: "Аварійні телефони для всіх мешканців",
		serviceColumn:        "Служба", phoneColumn: "Телефон",
		emergency:           [][2]string{{"Диспетчер", "+380000000101"}, {"Ліфти", "+380000000102"}, {"Сантехнік", "+380000000103"}},
		notes:               []string{"Образи в темі про паркінг", "Реклама в Барахолці", "Нагадування про правила", "Фото не за темою"},
		pollOpen:            "Ставимо дві камери на вʼїзді у двір?",
		pollOpenDescription: "Камери дивляться на шлагбаум і паркінг. Кошторис — 18 000 грн на всі квартири, збір після рішення.",
		pollDone:            "Купуємо запасний акумулятор для ліфтів?",
		appeal:              "Це було фото зламаного ліхтаря, щоб показати, де саме він висить. Прошу зняти попередження.",
		moduleNote:          "Модуль погоди для будинку, як ми домовилися: щоранку о 7:30 прогноз у чат громади, а напередодні морозу, сильного вітру, зливи чи спеки — попередження. Тест пройшов: на 7:30 він надіслав би прогноз, а про завтрашній мороз до −6 °C і пориви до 64 км/год попередив би одразу.",
	},
	"en": {
		lang:       "en",
		community:  "Linden Quarter",
		welcome:    "The residents' site of the four Linden Quarter houses: news, rules and contacts in one place.",
		adminFirst: "Anna", adminLast: "Dempsey",
		houses: []demoHouse{
			{"House 1", "1 Example Street"},
			{"House 2", "3 Example Street"},
			{"House 3", "5 Example Street"},
		},
		parking:   demoHouse{"Parking", "7 Example Street"},
		entrances: demoHouse{"House 4", "9 Example Street"},
		prefixes:  map[string]string{"P": "P-", "C": "C-", "S": "S-", "T": "T-"},
		shopNote:  "Pharmacy, entrance from the street", boilerNote: "Boiler room of the whole quarter", boilerNumber: "T-B1",
		forumTitle: "Linden Quarter · residents", journalTitle: "Admins · journal",
		topics:     []string{"News", "Yard and parking", "Marketplace"},
		topicHello: []string{"Quarter news go here.", "Write about the yard and parking here.", "Give away, sell, swap."},
		labels: []demoLabel{
			{"residents", "News for every resident"},
			{"journal", "The admins' private journal"},
			{"backups", "Encrypted backups"},
		},
		residents: people("Emma Collins", "Liam Parker", "Olivia Hayes", "Noah Turner", "Ava Mitchell", "Ethan Brooks",
			"Sophia Reed", "Mason Gray", "Isabella Ward", "Lucas Bennett", "Mia Foster", "James Cole"),
		applicants: people("Grace Hill", "Henry Lane", "Chloe Price"),
		chatter: []string{"Has anyone seen who left a car by the barrier?", "Giving away a kid's bike, 16 inch.",
			"Thanks to everyone who came to the clean-up!", "When will the lamp by entrance 2 be fixed?"},
		rulesTitle: "Chat rules",
		rulesBody: "## 1. General\n1. The chat is for Linden Quarter residents.\n2. Stay on topic: the yard, the houses, neighbours' matters.\n" +
			"3. Don't post other people's phones or addresses.\n\n## 2. Respect\n1. No insults, threats or personal attacks.\n" +
			"2. No ads or mass messages.\n3. Media only on the chat's topic.\n\n## 3. Moderation\n1. Admins may give a warning, " +
			"a restriction or a ban.\n2. A penalty can be appealed with the button in the bot's message.\n",
		rulesNote:     "First edition",
		contactsTitle: "Contacts",
		contactsBody:  "## Management company\nMon–Fri, 9:00–18:00, office in house 2.\n\n## Emergency services\nPhones are on the site's home page.\n",
		contactsNote:  "First edition",
		posts: []string{
			"No hot water in houses 1 and 2 on 3 December, 10:00–16:00: planned works at the heating station.",
			"Yard clean-up this Saturday at 11:00. Gloves and bags provided, bring the kids!",
			"New intercom codes will be shared in each entrance's chat by the end of the week.",
			"General meeting of co-owners on 14 December at 18:00 in the hall of house 2. Agenda to follow.",
		},
		officeDescription:    "Opening hours of the management company's office",
		office:               map[string]string{"uk": "Офіс у будинку 2: пн–пт, 9:00–18:00", "en": "Office in house 2: Mon–Fri, 9:00–18:00"},
		emergencyDescription: "Emergency phones for every resident",
		serviceColumn:        "Service", phoneColumn: "Phone",
		emergency:           [][2]string{{"Dispatcher", "+380000000101"}, {"Lifts", "+380000000102"}, {"Plumber", "+380000000103"}},
		notes:               []string{"Insults in the parking topic", "Ads in the Marketplace", "A reminder of the rules", "Off-topic photos"},
		pollOpen:            "Do we put up two cameras at the yard entrance?",
		pollOpenDescription: "The cameras watch the barrier and the parking. The estimate is 18,000 UAH for all apartments, collected after the decision.",
		pollDone:            "Do we buy a spare battery for the lifts?",
		appeal:              "It was a photo of the broken lamp, to show where exactly it hangs. Please lift the warning.",
		moduleNote:          "The weather module for the building, as we agreed: the forecast every morning at 7:30 in the community chat, and a warning the day before frost, strong wind, heavy rain or heat. The test passed: at 7:30 it would post the forecast, and it would warn right away about tomorrow's frost down to −6 °C and gusts up to 64 km/h.",
	},
}

// prefix turns a demo number like "P-7" into the language's ("П-7"); plain numbers stay.
func (t demoText) prefix(number string) string {
	if p, rest, ok := strings.Cut(number, "-"); ok {
		return t.prefixes[p] + rest
	}
	return number
}

// stock makes the houses and their premises: two sections set up with floor rules (parking and
// storage below ground, commercial floors, an apartment added later on a technical floor, a shop
// among the flats), a third house just after the upgrade (numbers without floors, no rules yet),
// a parking building, the quarter's boiler room, and a small five-storey house with four entrances
// numbered through (one flat on floor 1 of entrance 2). It returns the house ids (houses first,
// then the parking building, then the house with entrances) and a lookup of premise ids by house
// and number.
func (s *seeder) stock(cookie string) ([]int64, func(house int64, number string) int64) {
	t := s.t
	var houses []int64
	for i, h := range append(slices.Clone(t.houses), t.parking) {
		in := map[string]any{"name": h.name, "address": h.address, "sortOrder": i}
		if h == t.parking {
			in["kind"] = "other"
		}
		var out struct{ ID int64 }
		s.call("POST", "/api/v1/admin/houses", cookie, in, &out)
		houses = append(houses, out.ID)
	}
	var withEntrances struct{ ID int64 }
	s.call("POST", "/api/v1/admin/houses", cookie, map[string]any{"name": t.entrances.name, "address": t.entrances.address,
		"sortOrder": len(houses)}, &withEntrances)
	houses = append(houses, withEntrances.ID)
	rule := func(from, to, per int, typ, prefix string, start int) map[string]any {
		return map[string]any{"floorFrom": from, "floorTo": to, "perFloor": per, "type": typ, "prefix": t.prefix(prefix + "-"), "start": start}
	}
	apply := func(house int64, rules ...map[string]any) {
		s.call("POST", fmt.Sprintf("/api/v1/admin/houses/%d/premises/apply", house), cookie, map[string]any{"rules": rules}, nil)
	}
	apply(houses[0], rule(-1, -1, 12, "parking", "P", 1), rule(1, 2, 4, "nonresidential", "C", 1), rule(3, 9, 6, "apartment", "", 1))
	apply(houses[1], rule(-1, -1, 10, "storage", "S", 1), rule(1, 1, 3, "nonresidential", "C", 1), rule(2, 16, 6, "apartment", "", 43))
	apply(houses[3], rule(-2, -1, 20, "parking", "P", 1), rule(1, 1, 1, "technical", "T", 1))
	flats := rule(1, 5, 2, "apartment", "", 1)
	flats["entranceFrom"], flats["entranceTo"] = 1, 4
	flats["exceptions"] = []map[string]any{{"entrance": 2, "floor": 1, "count": 1}}
	apply(houses[4], flats)
	// House 3 right after the upgrade: its apartment range became numbers without floors.
	s.migrated = houses[2]
	for n := 133; n <= 180; n++ {
		s.call("POST", "/api/v1/admin/premises", cookie, map[string]any{"houseId": houses[2], "number": fmt.Sprint(n), "type": "apartment"}, nil)
	}
	s.call("POST", "/api/v1/admin/premises", cookie, map[string]any{"number": t.boilerNumber, "type": "technical", "floor": 1, "notes": t.boilerNote}, nil)
	// Exceptions in house 2: apartment 1000 on the technical floor, a pharmacy instead of flat 44.
	s.call("POST", "/api/v1/admin/premises", cookie, map[string]any{"houseId": houses[1], "number": "1000", "type": "apartment", "floor": 17}, nil)

	ids := map[int64]map[string]int64{}
	premise := func(house int64, number string) int64 {
		if ids[house] == nil {
			var v struct {
				Premises []struct {
					ID     int64  `json:"id"`
					Number string `json:"number"`
				} `json:"premises"`
			}
			s.call("GET", fmt.Sprintf("/api/v1/admin/stock/%d", house), cookie, nil, &v)
			ids[house] = map[string]int64{}
			for _, p := range v.Premises {
				ids[house][p.Number] = p.ID
			}
		}
		if id, ok := ids[house][number]; ok {
			return id
		}
		if s.err == nil {
			s.err = fmt.Errorf("demo: no premise %s in house %d", number, house)
		}
		return 0
	}
	s.call("PATCH", fmt.Sprintf("/api/v1/admin/premises/%d", premise(houses[1], "44")), cookie,
		map[string]any{"type": "nonresidential", "notes": t.shopNote}, nil)
	s.areas(cookie, houses)
	return houses, premise
}

// demoFlats are the total areas (hundredths of m²) and rooms of the flats on a floor, left to right.
var demoFlats = []struct {
	area  int64
	rooms int
}{{4120, 1}, {6350, 2}, {7890, 3}, {5230, 2}, {3860, 1}, {9140, 3}}

// demoArea is a made-up but plausible area for a premise (hundredths of m²): flats by their place on
// the floor, living area a bit over half of it; shops 60–140 m²; parking places 13,25 m².
func demoArea(p domain.Premise, i int) (total, living int64, rooms *int) {
	switch p.Type {
	case domain.PremiseApartment:
		f := demoFlats[i%len(demoFlats)]
		if p.Floor != nil && *p.Floor > 16 { // the apartment added later on the technical floor
			f.area, f.rooms = 11270, 4
		}
		return f.area, f.area * 56 / 100, &f.rooms
	case domain.PremiseNonresidential:
		return []int64{6480, 11830, 8720, 14160}[i%4], 0, nil
	case domain.PremiseParking:
		return 1325, 0, nil
	case domain.PremiseStorage:
		return 410 + int64(i%3)*90, 0, nil
	default:
		return 2450, 0, nil
	}
}

// areas fills in the areas of every house but the third (left as right after the upgrade) and of the
// community premises, through the CSV import as an admin would.
func (s *seeder) areas(cookie string, houses []int64) {
	names := map[int64]string{}
	for i, h := range append(slices.Clone(s.t.houses), s.t.parking, s.t.entrances) {
		names[houses[i]] = h.name
	}
	var all []domain.Premise
	for _, key := range []string{fmt.Sprint(houses[0]), fmt.Sprint(houses[1]), fmt.Sprint(houses[3]), fmt.Sprint(houses[4]), "common"} {
		var v struct {
			Premises []struct {
				HouseID *int64             `json:"houseId"`
				Floor   *int               `json:"floor"`
				Number  string             `json:"number"`
				Type    domain.PremiseType `json:"type"`
				Notes   string             `json:"notes"`
			} `json:"premises"`
		}
		s.call("GET", "/api/v1/admin/stock/"+key, cookie, nil, &v)
		onFloor := map[int]int{}
		for _, x := range v.Premises {
			p := domain.Premise{Floor: x.Floor, Number: x.Number, Type: x.Type, Notes: x.Notes}
			if x.HouseID != nil {
				p.HouseID = *x.HouseID
			}
			floor := 0
			if p.Floor != nil {
				floor = *p.Floor
			}
			total, living, rooms := demoArea(p, onFloor[floor])
			onFloor[floor]++
			p.AreaTotal, p.Rooms = &total, rooms
			if living > 0 {
				p.AreaLiving = &living
			}
			all = append(all, p)
		}
	}
	var csv bytes.Buffer
	if err := domain.WritePremiseCSV(&csv, "en", all, names); err != nil && s.err == nil {
		s.err = err
	}
	s.upload("/api/v1/admin/premises/import", cookie, "premises.csv", csv.Bytes())
}

// demoBotToken is the offline bot's token; the demo signs Mini App launch data with it.
const demoBotToken = "1:demo"

// mergeMaps returns a with b's keys added.
func mergeMaps(a, b map[string]any) map[string]any {
	for k, v := range b {
		a[k] = v
	}
	return a
}
