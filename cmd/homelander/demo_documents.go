package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
)

// demoDocument is one paper of the demo's Documents module; pdf lines are ASCII (the built-in font).
type demoDocument struct {
	section, title, date, visibility string
	file, heading                    string
	scan                             bool
	url                              string
}

var demoDocumentTexts = map[string][]demoDocument{
	"uk": {
		{section: "Статутні документи", title: "Статут громади", date: "2024-03-12", visibility: "public", file: "statut.pdf", heading: "Charter"},
		{section: "Статутні документи", title: "Про житлово-комунальні послуги: закон", visibility: "public", url: "https://zakon.rada.gov.ua/laws/show/2189-19"},
		{section: "Кошториси та звіти", title: "Кошторис на 2027 рік", date: "2026-12-20", visibility: "residents", file: "koshtorys-2027.pdf", heading: "Budget 2027"},
		{section: "Кошториси та звіти", title: "Фінансовий звіт за 2025 рік", date: "2026-02-15", visibility: "residents", file: "zvit-2025.pdf", heading: "Report 2025"},
		{section: "Договори", title: "Договір на обслуговування ліфтів", date: "2026-09-01", visibility: "admins", file: "lifty.pdf", heading: "Lift maintenance contract"},
		{section: "Договори", title: "Схема паркінгу", date: "2026-06-05", visibility: "residents", file: "parking.png", scan: true},
	},
	"en": {
		{section: "Founding papers", title: "The community's charter", date: "2024-03-12", visibility: "public", file: "charter.pdf", heading: "Charter"},
		{section: "Founding papers", title: "Model rules for shared buildings", visibility: "public", url: "https://example.org/model-rules"},
		{section: "Budgets and reports", title: "Budget for 2027", date: "2026-12-20", visibility: "residents", file: "budget-2027.pdf", heading: "Budget 2027"},
		{section: "Budgets and reports", title: "Financial report for 2025", date: "2026-02-15", visibility: "residents", file: "report-2025.pdf", heading: "Report 2025"},
		{section: "Contracts", title: "Lift maintenance contract", date: "2026-09-01", visibility: "admins", file: "lifts.pdf", heading: "Lift maintenance contract"},
		{section: "Contracts", title: "Parking plan", date: "2026-06-05", visibility: "residents", file: "parking.png", scan: true},
	},
}

// documents turns the Documents module on with made-up papers for everyone, for residents and for admins.
func (s *seeder) documents(cookie string) {
	s.call("PUT", "/api/v1/admin/modules/documents", cookie, map[string]any{"enabled": true}, nil)
	for i, d := range demoDocumentTexts[s.t.lang] {
		in := map[string]any{"title": d.title, "section": d.section, "date": d.date, "visibility": d.visibility}
		if d.url != "" {
			in["url"] = d.url
		} else {
			data := demoPDF(d.heading, "1. Sample text", "2. Sample text")
			if d.scan {
				data = demoScan(i)
			}
			in["fileId"] = s.documentFile(cookie, d.file, data)
		}
		s.call("POST", "/api/v1/admin/documents", cookie, in, nil)
	}
	if s.err != nil {
		s.err = fmt.Errorf("documents: %w", s.err)
	}
}

func (s *seeder) documentFile(cookie, name string, data []byte) int64 {
	var out struct {
		FileID int64 `json:"fileId"`
	}
	s.sendFile("/api/v1/admin/documents/files", cookie, name, data, &out)
	return out.FileID
}

// sendFile posts a file as the multipart field "file" and reads the answer into out.
func (s *seeder) sendFile(path, cookie, name string, data []byte, out any) {
	if s.err != nil {
		return
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, s.base+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.Header.Set("Cookie", cookie)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		s.err = err
		return
	}
	defer func() { _ = r.Body.Close() }()
	if err := json.NewDecoder(r.Body).Decode(out); err != nil || r.StatusCode != http.StatusCreated {
		s.err = errors.Join(fmt.Errorf("upload %s = %d", name, r.StatusCode), err)
	}
}
