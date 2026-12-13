package domain_test

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

func summaryOf(t *testing.T, s []domain.QQuestionSummary, id string) domain.QQuestionSummary {
	t.Helper()
	for _, x := range s {
		if x.ID == id {
			return x
		}
	}
	t.Fatalf("no summary for %s", id)
	return domain.QQuestionSummary{}
}

func TestQuestionnaireResults(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	q.qs.Store = docstore.New(t.TempDir())
	a := q.resident("+380501000001", q.house, 5, q.owner)
	b := q.resident("+380501000002", q.house, 6, q.owner)
	q.resident("+380501000003", q.house, 7, q.owner) // never answers
	x := q.publish(func(in *domain.QuestionnaireInput) { in.Schema = ptr(photoForm()); in.HouseIDs = ptr([]int64{q.house.ID}) })
	photo, err := q.qs.Upload(ctx, x.ID, a.ID, q.unit(q.house, 5), "photos", domain.UploadFile{Name: "window.png", Data: pngBytes})
	q.must(err)
	_, err = q.qs.Respond(ctx, x.ID, a.ID, domain.ResponseInput{Unit: q.unit(q.house, 5), Submit: true, Via: "cabinet",
		Answers: map[string]domain.QAnswer{"phone": {Text: "+380501234567"}, "windows": {Choices: []string{"yes"}},
			"covered": {Choices: []string{"no"}}, "count": {Number: ptr(2.0)}, "rooms": {Choices: []string{"kitchen", "other"}, Other: "Hall"},
			"rate": {Number: ptr(4.0)}, "comment": {Text: "=cmd"}, "photos": {Files: []string{photo.StoredName}}}})
	q.must(err)
	// Windows not damaged: the windows page is skipped, so it is not counted as unanswered.
	_, err = q.qs.Respond(ctx, x.ID, b.ID, domain.ResponseInput{Unit: q.unit(q.house, 6), Submit: true,
		Answers: map[string]domain.QAnswer{"phone": {Text: "+380501234568"}, "windows": {Choices: []string{"no"}}, "rate": {Number: ptr(2.0)}}})
	q.must(err)

	res, err := q.qs.Results(ctx, x.ID)
	q.must(err)
	if res.Audience != 3 || res.Submitted != 2 || res.Drafts != 0 || len(res.Rows) != 3 {
		t.Fatalf("results = %d/%d/%d, %d rows", res.Audience, res.Submitted, res.Drafts, len(res.Rows))
	}
	if res.Rows[0].Number != "5" || res.Rows[2].State != domain.QRNone || len(res.Rows[0].Files) != 1 {
		t.Fatalf("rows = %+v", res.Rows)
	}
	win := summaryOf(t, res.Summary, "windows")
	if win.Shown != 2 || win.Answered != 2 || win.Options[0].Count != 1 || win.Options[1].Count != 1 {
		t.Fatalf("windows = %+v", win)
	}
	if c := summaryOf(t, res.Summary, "covered"); c.Shown != 1 || c.Answered != 1 {
		t.Fatalf("covered counted where it was hidden: %+v", c)
	}
	if r := summaryOf(t, res.Summary, "rate"); r.Avg == nil || *r.Avg != 3 || *r.Min != 2 || *r.Max != 4 {
		t.Fatalf("rate = %+v", r)
	}
	if r := summaryOf(t, res.Summary, "rooms"); r.Options[2].ID != "other" || r.Options[2].Count != 1 || r.OtherTexts[0] != "Hall" {
		t.Fatalf("rooms = %+v", r)
	}

	// CSV: a column per question, answers in words, cells guarded against formulas.
	var buf bytes.Buffer
	q.must(q.qs.Export(ctx, x.ID, domain.QExportCSV, "en", time.UTC, &buf, q.admin, q.a))
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(buf.String(), "\ufeff"))).ReadAll()
	q.must(err)
	head := strings.Join(recs[0], "|")
	if !strings.HasPrefix(head, "Building|Premise|Type|Entrance|Floor|Person|State") || !strings.Contains(head, "Contact phone") ||
		strings.Contains(head, "|premise|") || len(recs) != 4 {
		t.Fatalf("csv head = %s (%d rows)", head, len(recs))
	}
	row := strings.Join(recs[1], "|")
	for _, want := range []string{"|Sent|", "|'+380501234567|", "|Yes|", "|Kitchen; Other: Hall|", "|'=cmd|", "|window.png"} {
		if !strings.Contains(row, want) {
			t.Fatalf("row lacks %q: %s", want, row)
		}
	}
	if !strings.Contains(strings.Join(recs[3], "|"), "No answer") {
		t.Fatalf("unanswered row = %v", recs[3])
	}
	if q.auditCount(domain.ActQuestionnaireExported) != 1 {
		t.Fatal("export not audited")
	}

	// XLSX opens as a zip with the sheet.
	buf.Reset()
	q.must(q.qs.Export(ctx, x.ID, domain.QExportXLSX, "uk", time.UTC, &buf, q.admin, q.a))
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	q.must(err)
	var sheet string
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			sheet = string(b)
		}
	}
	if !strings.Contains(sheet, "Будинок") || !strings.Contains(sheet, "Kitchen; Інше: Hall") {
		t.Fatalf("sheet = %.400s", sheet)
	}

	// The photos as a zip, a folder per premise.
	buf.Reset()
	q.must(q.qs.Export(ctx, x.ID, domain.QExportFiles, "en", time.UTC, &buf, q.admin, q.a))
	zr, err = zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	q.must(err)
	if len(zr.File) != 1 || !strings.HasSuffix(zr.File[0].Name, "apartment 5/1-window.png") {
		t.Fatalf("zip = %v", zr.File[0].Name)
	}
}

func TestQuestionnaireSummaryForResidents(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	a := q.resident("+380501000001", q.house, 5, q.owner)
	x := q.publish(func(in *domain.QuestionnaireInput) { in.ResultsVisible = ptr(true) })
	_, err := q.qs.Respond(ctx, x.ID, a.ID, domain.ResponseInput{Unit: q.unit(q.house, 5), Submit: true,
		Answers: map[string]domain.QAnswer{"phone": {Text: "+380501234567"}, "windows": {Choices: []string{"no"}}, "comment": {Text: "Call me"}}})
	q.must(err)
	if _, err := q.qs.Summary(ctx, x.ID, a.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("results shown while it runs: %v", err)
	}
	q.must(q.qs.Close(ctx, x.ID, q.a))
	s, err := q.qs.Summary(ctx, x.ID, a.ID)
	q.must(err)
	for _, x := range s {
		if x.ID == "phone" || x.ID == "comment" || len(x.Texts) > 0 || len(x.OtherTexts) > 0 {
			t.Fatalf("a resident sees others' texts or contacts: %+v", x)
		}
	}
	if w := summaryOf(t, s, "windows"); w.Answered != 1 {
		t.Fatalf("windows = %+v", w)
	}
	stranger := q.resident("+380501000009", q.houseB, 1, q.owner)
	if _, err := q.qs.Summary(ctx, x.ID, stranger.ID); err != nil {
		// The form is for every house, so another house's resident is in the audience too.
		t.Fatalf("stranger: %v", err)
	}
}
