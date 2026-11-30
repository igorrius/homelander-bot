package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestSendDedupes(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg := p.published("rules", domain.VisPublic, "1. a")
	ch, topic := p.acceptedForum(superGroup, "9")
	residents, journal := p.mkLabel("residents"), p.mkLabel("journal")
	p.bind(residents, domain.LabelTarget{Type: domain.TargetTopic, ID: topic.ID})
	p.bind(journal, domain.LabelTarget{Type: domain.TargetTopic, ID: topic.ID}, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID})
	ids, err := p.pages.Send(ctx, pg.ID, []int64{residents.ID, journal.ID}, "  Правила чату  ", true, p.a)
	p.must(err)
	rows := p.pending()
	if len(ids) != 2 || len(rows) != 2 {
		t.Fatalf("ids %v rows %+v", ids, rows)
	}
	for _, r := range rows {
		if !strings.HasPrefix(r.Origin, "pages:1:") || r.Msg.Text != "Правила чату" || !r.Msg.Pin ||
			len(r.Msg.Buttons) != 1 || r.Msg.Buttons[0].URL != "https://home.example/p/rules" {
			t.Fatalf("row = %+v", r)
		}
	}
	sends, err := p.pages.Sends(ctx, pg.ID)
	p.must(err)
	if len(sends) != 1 || len(sends[0].Items) != 2 {
		t.Fatalf("sends = %+v", sends)
	}
	if p.auditCount(domain.ActPagesSent) != 1 {
		t.Fatal("no audit")
	}
}

func TestSendNeedsLive(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, _ := p.page("rules", domain.VisPublic, "1. a")
	l := p.mkLabel("residents")
	if _, err := p.pages.Send(ctx, pg.ID, []int64{l.ID}, "x", false, p.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("unpublished = %v", err)
	}
	pub := p.published("other", domain.VisPublic, "1. a")
	_, err := p.pages.Send(ctx, pub.ID, []int64{l.ID}, " ", false, p.a)
	fieldErr(t, err, "text", "required")
	_, err = p.pages.Send(ctx, pub.ID, []int64{l.ID}, strings.Repeat("я", 1001), false, p.a)
	fieldErr(t, err, "text", "too_long")
	_, err = p.pages.Send(ctx, pub.ID, []int64{999}, "x", false, p.a)
	fieldErr(t, err, "labelIds", "invalid")
	_, err = p.pages.Send(ctx, pub.ID, nil, "x", false, p.a)
	fieldErr(t, err, "labelIds", "required")
}

func TestSendHTTPPublicURLPutsLinkInText(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	p.pages.PublicURL = "http://localhost:8080"
	pg := p.published("rules", domain.VisPublic, "1. a")
	ch, _ := p.acceptedForum(superGroup, "9")
	l := p.mkLabel("residents")
	p.bind(l, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID})
	_, err := p.pages.Send(ctx, pg.ID, []int64{l.ID}, "Правила", false, p.a)
	p.must(err)
	rows := p.pending()
	if len(rows) != 1 || len(rows[0].Msg.Buttons) != 0 || rows[0].Msg.Text != "Правила\nhttp://localhost:8080/p/rules" {
		t.Fatalf("rows = %+v", rows)
	}
}
