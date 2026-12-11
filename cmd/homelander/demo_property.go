package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"strings"
)

// demoPropertyText is the property module's invented owners and words in one language.
type demoPropertyText struct {
	coOwner, organisation, abroad, abroadNotes, seller, heirA, heirB, newcomer, noDocs, rejected string
	oldRep, scope, billsScope, rejectReason, wrongUpload                                         string
	rejectScan                                                                                   string
}

var demoPropertyTexts = map[string]demoPropertyText{
	"uk": {
		coOwner: "Петро Коваленко", organisation: "ТОВ «Демо Маркет»", abroad: "Григорій Савчук",
		abroadNotes: "Живе за кордоном; зв'язок через e-mail sample@example.com", seller: "Світлана Гнатюк",
		heirA: "Юрій Лисенко", heirB: "Оксана Лисенко", newcomer: "Олександр Руденко", noDocs: "Василь Петренко", rejected: "Анна Кузьменко",
		oldRep: "Ігор Литвин", scope: "Голосування на загальних зборах", billsScope: "Отримання рахунків і листів",
		rejectReason: "У витягу інша частка: 1/2", wrongUpload: "Помилково завантажено паспорт",
		rejectScan: "На фото не видно номера приміщення: надішліть, будь ласка, повний витяг",
	},
	"en": {
		coOwner: "Peter Collins", organisation: "Demo Market LLC", abroad: "George Sample",
		abroadNotes: "Lives abroad; reach by e-mail sample@example.com", seller: "Susan Grant",
		heirA: "Robert Lane", heirB: "Alice Lane", newcomer: "Alex Rudd", noDocs: "Victor Peel", rejected: "Anna Kemp",
		oldRep: "Ian Little", scope: "Voting at general meetings", billsScope: "Receiving bills and letters",
		rejectReason: "The extract says a different share: 1/2", wrongUpload: "A passport uploaded by mistake",
		rejectScan: "The photo does not show the premise number: please send the whole extract",
	},
}

// demoPDF is a one-page PDF that says it is a made-up sample (ASCII only: the built-in font).
func demoPDF(title string, lines ...string) []byte {
	esc := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`)
	var text strings.Builder
	text.WriteString("BT /F1 20 Tf 60 760 Td (" + esc.Replace(title) + ") Tj ET\n")
	text.WriteString("BT /F1 12 Tf 60 730 Td (SAMPLE - made up for the Homelander demo, not a real document) Tj ET\n")
	for i, l := range lines {
		fmt.Fprintf(&text, "BT /F1 13 Tf 60 %d Td (%s) Tj ET\n", 690-i*24, esc.Replace(l))
	}
	text.WriteString("0.6 w 60 200 m 300 200 l S\nBT /F1 10 Tf 60 185 Td (Signature, stamp) Tj ET\n")
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", text.Len(), text.String()),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// demoScan is a PNG that looks like a photographed page: grey "lines of text" and a round stamp.
func demoScan(seed int) []byte {
	const w, h = 620, 860
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	paper := color.RGBA{250, 248, 242, 255}
	ink := color.RGBA{120, 120, 130, 255}
	stamp := color.RGBA{70, 90, 170, 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, paper)
		}
	}
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.Set(x, y, c)
			}
		}
	}
	fill(150, 60, 470, 78, ink) // the title
	for i := 0; i < 22; i++ {
		width := 420 + ((i*37 + seed*53) % 90)
		if i%6 == 5 {
			width = 200
		}
		fill(60, 130+i*28, 60+width, 140+i*28, ink)
	}
	for a := 0; a < 3600; a++ { // the stamp: a ring
		for r := 58; r < 64; r++ {
			rad := float64(a) / 10 * math.Pi / 180
			x := 470 + int(float64(r)*math.Cos(rad))
			y := 760 + int(float64(r)*math.Sin(rad))
			img.Set(x, y, stamp)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// uploadDocument posts a document of a premise with its kind and the records it backs; it returns its id.
func (s *seeder) uploadDocument(cookie string, premise int64, kind, name string, data []byte, ownerships, poas []int64) int64 {
	if s.err != nil {
		return 0
	}
	ids := func(xs []int64) string {
		parts := make([]string, len(xs))
		for i, x := range xs {
			parts[i] = fmt.Sprint(x)
		}
		return strings.Join(parts, ",")
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("kind", kind)
	_ = mw.WriteField("ownershipIds", ids(ownerships))
	_ = mw.WriteField("poaIds", ids(poas))
	// The admin confirms they may hand over the papers' people's data, as the panel asks them to.
	if att := s.attestation(cookie); att != 0 {
		_ = mw.WriteField("attestationDocumentId", fmt.Sprint(att))
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	path := fmt.Sprintf("/api/v1/admin/premises/%d/documents", premise)
	req, _ := http.NewRequest("POST", s.base+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.Header.Set("Cookie", cookie)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		s.err = err
		return 0
	}
	defer func() { _ = r.Body.Close() }()
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode >= 300 {
		s.err = fmt.Errorf("POST %s = %d %s", path, r.StatusCode, b)
		return 0
	}
	var out struct{ ID int64 }
	_ = json.Unmarshal(b, &out)
	return out.ID
}

// attestation returns the attestation text for property papers the admin confirms, 0 when the rules have none.
func (s *seeder) attestation(cookie string) int64 {
	req, _ := http.NewRequest("GET", s.base+"/api/v1/me/attestations/property.verification", nil)
	req.Header.Set("X-Requested-With", "homelander")
	req.Header.Set("Cookie", cookie)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	defer func() { _ = r.Body.Close() }()
	var out struct {
		DocumentID int64 `json:"documentId"`
	}
	if r.StatusCode != http.StatusOK || json.NewDecoder(r.Body).Decode(&out) != nil {
		return 0
	}
	return out.DocumentID
}

type demoRecord struct {
	ID      int64 `json:"id"`
	OwnerID int64 `json:"ownerId"`
}

// property records who owns some of the demo's premises (design §12): co-owners with 1/3 and 2/3, a shop
// owned by an organisation, an owner abroad (not a user) with a current and an expired power of attorney,
// a flat sold in 2023, two heirs whose verified shares add up to 1/2 only, a rejected record, a deleted
// document, and four records waiting in the queue. Every name and paper is invented.
func (s *seeder) property(cookie string, houses []int64, premise func(int64, string) int64, people []demoPerson) {
	t := demoPropertyTexts[s.t.lang]
	userID := func(p demoPerson) int64 {
		var page struct {
			Items []struct{ ID int64 } `json:"items"`
		}
		s.call("GET", "/api/v1/admin/users?q="+strings.TrimPrefix(p.phone, "+"), cookie, nil, &page)
		if len(page.Items) == 0 {
			return 0
		}
		return page.Items[0].ID
	}
	own := func(premiseID int64, owner any, num, den int, from string) demoRecord {
		in := map[string]any{"premiseId": premiseID, "shareNum": num, "shareDen": den, "validFrom": from}
		switch o := owner.(type) {
		case int64:
			in["ownerId"] = o
		case map[string]any:
			in["newOwner"] = o
		}
		var r demoRecord
		s.call("POST", "/api/v1/admin/property/ownerships", cookie, in, &r)
		return r
	}
	person := func(name string) map[string]any { return map[string]any{"kind": "person", "name": name} }
	verify := func(kind string, id int64) {
		s.call("POST", fmt.Sprintf("/api/v1/admin/property/%s/%d/verify", kind, id), cookie, nil, nil)
	}
	extract := func(number, owner, share string) []byte {
		return demoPDF("Extract from the property register", "Premise: "+number, "Owner: "+owner, "Share: "+share, "Registered: 2020")
	}
	ascii := func(i int) string { return fmt.Sprintf("Owner %d", i) }

	// Co-owners of flat 17 of house 1: the demo resident (1/3, linked to her user) and a relative (2/3).
	p17 := premise(houses[0], "17")
	a := own(p17, person(people[0].first+" "+people[0].last), 1, 3, "2019-03-12")
	b := own(p17, person(t.coOwner), 2, 3, "2019-03-12")
	s.uploadDocument(cookie, p17, "extract", "extract-17.pdf", extract("17", ascii(1)+", "+ascii(2), "1/3, 2/3"), []int64{a.ID, b.ID}, nil)
	verify("ownerships", a.ID)
	verify("ownerships", b.ID)
	if id := userID(people[0]); id != 0 {
		s.call("PATCH", fmt.Sprintf("/api/v1/admin/property/owners/%d", a.OwnerID), cookie, map[string]any{"userId": id}, nil)
	}
	wrong := s.uploadDocument(cookie, p17, "other", "scan-0412.png", demoScan(9), nil, nil)
	s.call("DELETE", fmt.Sprintf("/api/v1/admin/property/documents/%d", wrong), cookie, map[string]any{"reason": t.wrongUpload}, nil)

	// The shop on the first floor of house 1 belongs to an organisation.
	shop := premise(houses[0], s.t.prefix("C-1"))
	o := own(shop, map[string]any{"kind": "organisation", "name": t.organisation}, 1, 1, "2021-09-01")
	s.uploadDocument(cookie, shop, "extract", "extract-shop.pdf", extract("C-1", "Demo Market LLC", "1/1"), []int64{o.ID}, nil)
	verify("ownerships", o.ID)

	// Flat 58 of house 2: an owner abroad, not a user; a neighbour votes for him; an older power of attorney ended.
	p58 := premise(houses[1], "58")
	g := own(p58, map[string]any{"kind": "person", "name": t.abroad, "notes": t.abroadNotes}, 1, 1, "2012-05-30")
	s.uploadDocument(cookie, p58, "contract", "contract-58.pdf", demoPDF("Purchase contract", "Premise: 58", "Buyer: "+ascii(3), "Date: 30.05.2012"), []int64{g.ID}, nil)
	verify("ownerships", g.ID)
	poa := func(premiseID, ownerID int64, rep map[string]any, scope, from string, to any) demoRecord {
		in := map[string]any{"premiseId": premiseID, "ownerId": ownerID, "scope": scope, "validFrom": from, "validTo": to}
		for k, v := range rep {
			in[k] = v
		}
		var r demoRecord
		s.call("POST", "/api/v1/admin/property/poas", cookie, in, &r)
		return r
	}
	cur := poa(p58, g.OwnerID, map[string]any{"repUserId": userID(people[1])}, t.scope, "2025-01-15", nil)
	s.uploadDocument(cookie, p58, "poa", "poa-2025.png", demoScan(1), nil, []int64{cur.ID})
	verify("poas", cur.ID)
	old := poa(p58, g.OwnerID, map[string]any{"repName": t.oldRep}, t.scope, "2022-01-10", "2023-12-31")
	s.uploadDocument(cookie, p58, "poa", "poa-2022.png", demoScan(2), nil, []int64{old.ID})
	verify("poas", old.ID)

	// Flat 23 of house 1 was sold on 15.06.2023: the seller's record is closed, the buyer's opened that day.
	p23 := premise(houses[0], "23")
	seller := own(p23, person(t.seller), 1, 1, "2015-04-20")
	buyer := own(p23, person(people[2].first+" "+people[2].last), 1, 1, "2023-06-15")
	s.uploadDocument(cookie, p23, "contract", "sale-2023.pdf", demoPDF("Sale contract", "Premise: 23", "Seller: "+ascii(4), "Buyer: "+ascii(5),
		"Date: 15.06.2023"), []int64{seller.ID, buyer.ID}, nil)
	verify("ownerships", seller.ID)
	verify("ownerships", buyer.ID)
	s.call("PATCH", fmt.Sprintf("/api/v1/admin/property/ownerships/%d", seller.ID), cookie, map[string]any{"validTo": "2023-06-15"}, nil)

	// Flat 77 of house 2: two heirs with 1/4 each; the other half is not in the papers yet (the shares warning).
	p77 := premise(houses[1], "77")
	h1 := own(p77, person(t.heirA), 1, 4, "2024-02-01")
	h2 := own(p77, person(t.heirB), 1, 4, "2024-02-01")
	s.uploadDocument(cookie, p77, "inheritance", "inheritance-77.pdf", demoPDF("Inheritance certificate", "Premise: 77", "Heirs: "+ascii(6)+", "+ascii(7),
		"Shares: 1/4 each"), []int64{h1.ID, h2.ID}, nil)
	verify("ownerships", h1.ID)
	verify("ownerships", h2.ID)

	// Flat 120 of house 2: a record rejected after checking.
	p120 := premise(houses[1], "120")
	r := own(p120, person(t.rejected), 1, 1, "2020-08-08")
	s.uploadDocument(cookie, p120, "extract", "extract-120.pdf", extract("120", ascii(8), "1/2"), []int64{r.ID}, nil)
	s.call("POST", fmt.Sprintf("/api/v1/admin/property/ownerships/%d/reject", r.ID), cookie, map[string]any{"reason": t.rejectReason}, nil)

	// The queue: records waiting for a check.
	p31 := premise(houses[0], "31")
	q1 := own(p31, person(people[4].first+" "+people[4].last), 1, 1, "2018-11-02")
	s.uploadDocument(cookie, p31, "extract", "extract-31.pdf", extract("31", ascii(9), "1/1"), []int64{q1.ID}, nil)
	p96 := premise(houses[1], "96")
	q2 := own(p96, person(t.newcomer), 1, 2, "2024-10-21")
	s.uploadDocument(cookie, p96, "contract", "contract-page-1.png", demoScan(3), []int64{q2.ID}, nil)
	s.uploadDocument(cookie, p96, "contract", "contract-page-2.png", demoScan(4), []int64{q2.ID}, nil)
	own(premise(houses[0], "38"), person(t.noDocs), 1, 1, "2022-03-03")
	q4 := poa(p31, q1.OwnerID, map[string]any{"repName": t.newcomer}, t.billsScope, "2025-09-01", "2026-08-31")
	s.uploadDocument(cookie, p31, "poa", "poa-31.pdf", demoPDF("Power of attorney", "Premise: 31", "From: "+ascii(9), "To: "+ascii(10),
		"Valid until 31.08.2026"), nil, []int64{q4.ID})
}

// demoFile is a file a demo resident attaches to a submission.
type demoFile struct {
	name string
	data []byte
}

// submit sends a resident's ownership documents from the cabinet; it returns the new record's id.
func (s *seeder) submit(cookie string, fields map[string]string, files ...demoFile) int64 {
	s.agree(cookie, "property.verification")
	if s.err != nil {
		return 0
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	for _, f := range files {
		fw, _ := mw.CreateFormFile("files", f.name)
		_, _ = fw.Write(f.data)
	}
	_ = mw.Close()
	const path = "/api/v1/me/property/submissions"
	req, _ := http.NewRequest("POST", s.base+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.Header.Set("Cookie", cookie)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		s.err = err
		return 0
	}
	defer func() { _ = r.Body.Close() }()
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode >= 300 {
		s.err = fmt.Errorf("POST %s = %d %s", path, r.StatusCode, b)
		return 0
	}
	var out struct{ ID int64 }
	_ = json.Unmarshal(b, &out)
	return out.ID
}

// cabinetSubmissions has residents send their papers from the cabinet (design §11): the demo resident's storage
// room was rejected once (an unreadable photo) and is waiting again with the whole extract; another resident's
// flat was verified. The demo resident's flat 17 is her verified 1/3 from the admin side.
func (s *seeder) cabinetSubmissions(cookie string, resident demoCookie, houses []int64, premise func(int64, string) int64, people []demoPerson) {
	t := demoPropertyTexts[s.t.lang]
	rc := resident.Name + "=" + resident.Value
	storage := premise(houses[1], s.t.prefix("S-4"))
	owner := func(premiseID int64, from string) map[string]string {
		return map[string]string{"premiseId": fmt.Sprint(premiseID), "kind": "ownership", "shareNum": "1", "shareDen": "1",
			"validFrom": from, "documentKind": "extract"}
	}
	first := s.submit(rc, owner(storage, "2022-07-14"), demoFile{"photo-extract.png", demoScan(5)})
	s.call("POST", fmt.Sprintf("/api/v1/admin/property/ownerships/%d/reject", first), cookie, map[string]any{"reason": t.rejectScan}, nil)
	s.submit(rc, owner(storage, "2022-07-14"),
		demoFile{"extract-storage.pdf", demoPDF("Extract from the property register", "Premise: storage S-4", "Owner: Owner 11", "Share: 1/1")},
		demoFile{"extract-page-2.png", demoScan(6)})

	// A neighbour in flat 40 sent the contract; an admin verified it.
	other := s.login(people[9].phone, people[9].tg)
	flat40 := s.submit(other.Name+"="+other.Value, owner(premise(houses[0], "40"), "2016-10-03"),
		demoFile{"contract-40.pdf", demoPDF("Purchase contract", "Premise: 40", "Buyer: Owner 12", "Date: 03.10.2016")})
	s.call("POST", fmt.Sprintf("/api/v1/admin/property/ownerships/%d/verify", flat40), cookie, nil, nil)
}
