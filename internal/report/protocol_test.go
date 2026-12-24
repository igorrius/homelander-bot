package report_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

func protocolDoc() domain.ProtocolDoc {
	p := domain.ProtocolDoc{Lang: "uk", MeetingProtocol: domain.MeetingProtocol{Number: "3", Date: "2026-12-31", Chair: "Приклад Олена Петрівна"},
		Organisation: "ОСББ «Зразкове»", Title: "Загальні збори 2026", HeldOn: "2026-11-15", HeldAt: "11:00", Place: "Хол першої секції",
		SurveyFrom: "2026-11-16", SurveyTo: "2026-12-30", Surveyor: "Зразок Іван Іванович", CourseText: pagemd.Blocks("Слухали **голову** правління."),
		Answers:  domain.MeetingAnswers{For: "За", Against: "Проти", Abstain: "Утримався"},
		Facts:    []domain.ProtocolFact{{Name: "Разом узяли участь", Value: "співвласників 120, площа 7 000 м² (60%)"}},
		Attached: []string{"Листки опитування: 120."}, Made: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)}
	for i := 1; i <= 11; i++ {
		q := domain.ProtocolQuestion{Number: i, Title: fmt.Sprintf("Про питання номер %d", i), Resolution: pagemd.Blocks("Затвердити."),
			Rows: []domain.ProtocolRow{{Name: "Разом", Cells: []string{"6 000 м² (51%)", "1 000 м² (8%)", "0 м² (0%)"}, Total: true}},
			Rule: "Рішення прийнято, якщо за нього понад 50% площі.", Verdict: "Рішення прийнято."}
		if i == 10 {
			q.Withdrawn, q.Rows, q.Rule, q.Verdict = true, nil, "", "Питання знято з голосування."
		}
		p.Questions = append(p.Questions, q)
	}
	return p
}

func protocolText(t *testing.T, p domain.ProtocolDoc) (string, int) {
	t.Helper()
	pages, err := renderer(t).ProtocolTexts(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, x := range pages {
		all = append(all, x...)
	}
	return strings.Join(all, "\n"), len(pages)
}

func TestProtocol(t *testing.T) {
	p := protocolDoc()
	s, n := protocolText(t, p)
	for _, w := range []string{"ПРОТОКОЛ № 3", "Приклад Олена Петрівна", "Утримався", "6 000 м² (51%)", "Питання знято з голосування.", "Зразок Іван Іванович",
		fmt.Sprintf("Сторінка %d з %d", n, n), "IV. Додатки"} {
		if !strings.Contains(s, w) {
			t.Errorf("no %q", w)
		}
	}
	if strings.Contains(s, "meeting.protocol") || strings.Contains(s, "Проєкт: голосування") {
		t.Errorf("untranslated or marked as a draft:\n%s", s)
	}
	p.Draft = true
	if s, _ := protocolText(t, p); !strings.Contains(s, "Проєкт: голосування ще триває") {
		t.Error("a running voting's protocol is not marked")
	}
}

func TestProtocolVotes(t *testing.T) {
	p := protocolDoc()
	for i := range 120 {
		p.Votes = append(p.Votes, domain.ProtocolVote{Premise: fmt.Sprintf("кв. %d", i+1), Area: "60", Voter: fmt.Sprintf("Співвласник Номер %d", i+1),
			How: "листок, 20.11.2026", Answers: map[int]string{1: domain.AnswerFor, 11: domain.AnswerAgainst}})
	}
	s, n := protocolText(t, p)
	// Ten questions were voted on: two tables, each with every row.
	if got := strings.Count(s, "Співвласник Номер 120"); got != 2 {
		t.Errorf("the last voter is in %d tables", got)
	}
	if n < 6 || !strings.Contains(s, "−") || !strings.Contains(s, "+ За, − Проти, ○ Утримався") {
		t.Errorf("%d pages", n)
	}
}
