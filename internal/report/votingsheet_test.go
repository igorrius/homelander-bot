package report_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

func votingSheet() domain.VotingSheet {
	long := strings.Repeat("Внески сплачуються на рахунок об'єднання не пізніше 20 числа поточного місяця, датою сплати вважається дата зарахування. ", 5)
	res := "Затвердити кошторис на 2027 рік та ввести в дію **з 01 січня 2027 року**.\n\n" +
		"- внесок на утримання будинку **15,00 грн**/м²;\n- внесок до ремонтного фонду **4,00 грн**/м².\n\n" + long
	v := domain.VotingSheet{Lang: "uk", Organisation: "ОСББ «Зразкове»", HeldOn: "2026-11-15", SurveyFrom: "2026-11-16",
		SurveyTo: "2026-12-30", Answers: domain.MeetingAnswers{For: "За", Against: "Проти"}, Fields: []string{"№ запису про право власності"},
		Made: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
	for i := 2; i <= 11; i++ {
		q := domain.SheetQuestion{Number: i, Title: "Про затвердження кошторису, переліку та розміру внесків", Resolution: pagemd.Blocks(res)}
		if i == 10 {
			q.Withdrawn = true
		}
		if i == 3 {
			q.Resolution, q.Files = pagemd.Blocks("Затвердити звіт."), []string{"Звіт 2026.pdf"}
		}
		v.Questions = append(v.Questions, q)
	}
	return v
}

func filled(v domain.VotingSheet) domain.VotingSheet {
	v.Voter = &domain.SheetVoter{Name: "Зразок Іван Іванович", RepName: "Приклад Олена", RepFrom: "2026-01-10", Weight: 3120,
		Premises: []domain.SheetPremise{{Label: "кв. 12", Number: "12", Area: 6240, Share: domain.Share{Num: 1, Den: 2},
			Fields: []domain.MeetingField{{Name: "№ запису про право власності", Value: "12345678"}}}}}
	return v
}

func TestVotingSheet(t *testing.T) {
	r := renderer(t)
	ctx := context.Background()
	blank := votingSheet()
	pages, err := r.SheetTexts(ctx, blank)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) < 3 {
		t.Fatalf("%d pages", len(pages))
	}
	all := ""
	for i, p := range pages {
		s := strings.Join(p, "\n")
		all += s + "\n"
		if !strings.Contains(s, "Сторінка "+strconv.Itoa(i+1)+" з "+strconv.Itoa(len(pages))) || !strings.Contains(s, "Приміщення № ___") {
			t.Errorf("page %d has no number or premise line:\n%s", i+1, s)
		}
	}
	for _, want := range []string{"ЛИСТОК ОПИТУВАННЯ", "ОСББ «Зразкове», 15.11.2026", "«за» або «проти»", "Питання знято з голосування",
		"Додатки: Звіт 2026.pdf", "№ запису про право власності:", "Опитування проводить:"} {
		if !strings.Contains(all, want) {
			t.Errorf("the sheet has no %q", want)
		}
	}
	if strings.Contains(all, "Чернетка") || strings.Contains(all, "${") {
		t.Error("a started voting's sheet is marked as a draft")
	}

	f := filled(votingSheet())
	f.Draft = true
	pages, err = r.SheetTexts(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range pages {
		if s := strings.Join(p, "\n"); !strings.Contains(s, "Приміщення: кв. 12") || !strings.Contains(s, "Чернетка, не для голосування") {
			t.Errorf("page %d of a filled draft:\n%s", i+1, s)
		}
	}
	first := strings.Join(pages[0], "\n")
	for _, want := range []string{"Зразок Іван Іванович", "62,4", "1/2", "31,2", "12345678", "Приклад Олена, довіреність від 10.01.2026"} {
		if !strings.Contains(first, want) {
			t.Errorf("the filled sheet has no %q:\n%s", want, first)
		}
	}

	b, err := r.SheetPDF(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := api.PageCount(ctx, bytes.NewReader(b), nil); err != nil || n != len(pages) {
		t.Errorf("PDF pages %d (%v), want %d", n, err, len(pages))
	}
	pics, err := r.SheetPreview(ctx, blank)
	if err != nil || len(pics) == 0 {
		t.Fatalf("preview: %d, %v", len(pics), err)
	}
	if dir := os.Getenv("SHEET_OUT"); dir != "" { // look at them: SHEET_OUT=/tmp/x go test -run TestVotingSheet
		_ = os.WriteFile(filepath.Join(dir, "filled.pdf"), b, 0o600)
		for i, p := range pics {
			_ = os.WriteFile(filepath.Join(dir, "blank"+strconv.Itoa(i+1)+".png"), p, 0o600)
		}
	}
}

// A sheet answered in the cabinet prints the answers and has nothing left to write by hand.
func TestVotingSheetElectronic(t *testing.T) {
	r := renderer(t)
	ctx := context.Background()
	v := filled(votingSheet())
	v.Voter.RepName = ""
	v.Given = map[int]string{}
	for _, q := range v.Questions {
		if !q.Withdrawn {
			v.Given[q.Number] = "Не підтримую"
		}
	}
	pages, err := r.SheetTexts(ctx, v)
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, p := range pages {
		all += strings.Join(p, "\n") + "\n"
	}
	if n := strings.Count(all, "підтримую"); n != 9 {
		t.Errorf("%d answers printed, want 9", n)
	}
	for _, no := range []string{"____", "від руки", "Представник"} {
		if strings.Contains(all, no) {
			t.Errorf("the electronic sheet has %q", no)
		}
	}
	if !strings.Contains(all, "Відповіді надано: 24.12.2026") || !strings.Contains(all, "одним електронним підписом") {
		t.Error("the electronic sheet does not say how it was made")
	}
	if dir := os.Getenv("SHEET_OUT"); dir != "" {
		b, err := r.SheetPDF(ctx, v)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dir, "electronic.pdf"), b, 0o600)
	}
}
