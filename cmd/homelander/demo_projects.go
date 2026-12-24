package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

// demoProjectText is one invented project in one language.
type demoProjectText struct {
	title, summary, description string
	stages                      []string
}

// demoProjectTexts are the projects module's invented projects and words in one language.
type demoProjectTexts struct {
	cameras, battery, barrier, radiators, benches, cleanup demoProjectText
	cashTo, recipient, purpose                             string
	// sponsor, hoaFunds and stateAid are other sources of money; notes and reject are what people wrote.
	sponsor, hoaFunds, stateAid string
	notes                       []string
	reject                      string
	// What the projects spent (battery, radiators, clean-up) and the notes of closed stages (battery, radiators).
	batteryCosts, radiatorCosts, cleanupCosts []string
	batteryClosed, radiatorsClosed            string
	// The battery's estimate (#460): what each line is and its unit; the sums are in seedProjects' order.
	batteryPlan [][2]string
	// batteryExtra was bought outside the estimate.
	batteryExtra string
	// Updates the teams wrote (§9): the battery's lead and the admin about the cameras.
	batteryUpdate, camerasUpdate string
}

var demoProjectWords = map[string]demoProjectTexts{
	"uk": {
		cameras: demoProjectText{title: "Камери на вʼїзді у двір", summary: "Дві камери з записом на 30 днів для вʼїзду й дитячого майданчика.",
			description: "Ставимо дві вуличні камери: на вʼїзді у двір і над дитячим майданчиком.\nЗапис зберігається 30 днів, доступ — у правління."},
		battery: demoProjectText{title: "Акумулятор та інвертор для світла в підʼїздах", summary: "Світло в підʼїздах і ліфтових холах під час відключень.",
			description: "Під час відключень у підʼїздах темно. Ставимо акумулятор з інвертором і переводимо на нього освітлення підʼїздів.",
			stages:      []string{"Акумулятор та інвертор", "Проводка в підʼїздах"}},
		barrier: demoProjectText{title: "Шлагбаум на вʼїзді", summary: "Автоматичний шлагбаум з пультами для мешканців."},
		radiators: demoProjectText{title: "Заміна радіаторів у сходових клітинах", summary: "Нові радіатори на всіх поверхах, у два етапи.",
			stages: []string{"Поверхи 1–8", "Поверхи 9–16"}},
		benches: demoProjectText{title: "Нові лавки біля майданчика", summary: "Думаємо про чотири лавки зі спинками. Пишіть ідеї в чат."},
		cleanup: demoProjectText{title: "Весняне прибирання двору", summary: "Прибираємо двір, фарбуємо паркан і висаджуємо кущі вздовж доріжки.",
			description: "Збираємося щосуботи о 10:00 біля майданчика. Рукавички, мішки й фарбу дає ОСББ: купувати нічого не треба.\nПриходьте з дітьми — для них окреме завдання."},
		cashTo: "Олені Коваленко, кв. 17", recipient: "ОСББ «Липовий квартал»", purpose: "Благодійний внесок на камери",
		sponsor: "Спонсор: кавʼярня «Ранок» на розі", hoaFunds: "Кошти ОСББ", stateAid: "Програма «Світло в підʼїздах»",
		notes:        []string{"Переказала в банку, скріншот можу надіслати", "Готівкою Олені біля підʼїзду", "За себе і сусідку з 24-ї"},
		reject:       "У банці такого переказу немає — перевірте, будь ласка, і надішліть ще раз",
		batteryExtra: "Дюбелі та стяжки",
		batteryPlan: [][2]string{{"Акумулятор LiFePO4 200 А·год", "шт"}, {"Інвертор 3 кВт", "шт"}, {"Кабель, автомати, щиток", "м"},
			{"Світильники з датчиком руху", "шт"}, {"Монтаж електриком", "послуга"}},
		batteryCosts:    []string{"Акумулятор LiFePO4 200 А·год", "Інвертор 3 кВт", "Кабель і автомати"},
		radiatorCosts:   []string{"Радіатори, поверхи 1–8", "Радіатори, поверхи 9–16", "Монтаж"},
		cleanupCosts:    []string{"Фарба для паркану, 10 л", "Кущі, 15 шт."},
		batteryClosed:   "Встановлено в підвалі першого підʼїзду; світло в підʼїздах перемикається саме. Гарантія 5 років.",
		radiatorsClosed: "Прийнято правлінням, акт підписано.",
		batteryUpdate:   "Електрик почав прокладати кабель у другому підʼїзді. До кінця тижня світло в усіх підʼїздах буде на акумуляторі.",
		camerasUpdate:   "Обрали камери й домовилися з монтажниками: ставимо, щойно зберемо половину суми.",
	},
	"en": {
		cameras: demoProjectText{title: "Cameras at the yard entrance", summary: "Two cameras with 30 days of recording for the entrance and the playground.",
			description: "We put up two outdoor cameras: one at the yard entrance and one over the playground.\nRecordings are kept for 30 days; the board has access."},
		battery: demoProjectText{title: "Battery and inverter for the entrance lights", summary: "Lights in the entrances and lift halls during power cuts.",
			description: "During power cuts the entrances are dark. We install a battery with an inverter and move the entrance lights onto it.",
			stages:      []string{"Battery and inverter", "Wiring in the entrances"}},
		barrier: demoProjectText{title: "Barrier at the gate", summary: "An automatic barrier with remotes for residents."},
		radiators: demoProjectText{title: "New radiators in the stairwells", summary: "New radiators on every floor, in two stages.",
			stages: []string{"Floors 1–8", "Floors 9–16"}},
		benches: demoProjectText{title: "New benches by the playground", summary: "Thinking about four benches with backs. Share ideas in the chat."},
		cleanup: demoProjectText{title: "Spring clean-up of the yard", summary: "We clean the yard, paint the fence and plant shrubs along the path.",
			description: "We meet every Saturday at 10:00 by the playground. The HOA provides gloves, bags and paint: nothing to buy.\nBring the children — they get their own task."},
		cashTo: "Emma Collins, flat 17", recipient: "Linden Quarter HOA", purpose: "Donation for the cameras",
		sponsor: "Sponsor: the Morning café on the corner", hoaFunds: "HOA funds", stateAid: "Lights in the Entrances programme",
		notes:        []string{"Sent to the jar, I can share the screenshot", "Cash to Emma by the entrance", "For me and my neighbour in flat 24"},
		reject:       "There is no such payment in the jar — please check and send it again",
		batteryExtra: "Wall plugs and cable ties",
		batteryPlan: [][2]string{{"Battery LiFePO4 200 Ah", "pcs"}, {"Inverter 3 kW", "pcs"}, {"Cable, breakers, panel", "m"},
			{"Lights with a motion sensor", "pcs"}, {"Electrician's work", "service"}},
		batteryCosts:    []string{"Battery LiFePO4 200 Ah", "Inverter 3 kW", "Cable and breakers"},
		radiatorCosts:   []string{"Radiators, floors 1–8", "Radiators, floors 9–16", "Installation"},
		cleanupCosts:    []string{"Paint for the fence, 10 l", "Shrubs, 15 pcs"},
		batteryClosed:   "Installed in the basement of entrance 1; the entrance lights switch over by themselves. 5-year warranty.",
		radiatorsClosed: "Accepted by the board, act signed.",
		batteryUpdate:   "The electrician started laying the cable in entrance 2. By the end of the week every entrance runs on the battery.",
		camerasUpdate:   "We chose the cameras and agreed with the installers: they come as soon as half the sum is collected.",
	},
}

// demoCover is a 1200×630 PNG for a project's cover: a sky, a ground line and a few houses.
func demoCover(seed int) []byte {
	const w, h = 1200, 630
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	sky := []color.RGBA{{196, 230, 220, 255}, {214, 226, 246, 255}, {245, 226, 200, 255}}[seed%3]
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, sky)
		}
	}
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		for y := max(0, y0); y < min(h, y1); y++ {
			for x := max(0, x0); x < min(w, x1); x++ {
				img.Set(x, y, c)
			}
		}
	}
	fill(0, 500, w, h, color.RGBA{120, 170, 120, 255}) // grass
	wall := color.RGBA{240, 240, 236, 255}
	window := color.RGBA{90, 120, 150, 255}
	for i, b := range [][4]int{{120, 180, 360, 500}, {440, 120, 700, 500}, {780, 220, 1020, 500}} {
		fill(b[0], b[1], b[2], b[3], wall)
		for y := b[1] + 30; y < b[3]-40; y += 56 {
			for x := b[0] + 24; x < b[2]-30; x += 52 {
				if (x+y+i+seed)%7 != 0 {
					fill(x, y, x+28, y+30, window)
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// projects makes five invented projects: cameras for the whole community (no stages, linked to
// the open cameras poll), a battery for house 1 in two stages led by the demo resident, a
// barrier left as a draft, finished radiators in house 2 and benches still an idea. The demo
// resident (people[0]) leads the battery project and does the work on the cameras. Money:
// the cameras collect by area with a sponsor, the resident's own "I contributed" waits and a
// neighbour's was rejected; the battery's first stage is collected (with HOA funds) and two
// neighbours' "I contributed" wait in the resident's queue; the radiators are paid.
func (s *seeder) projects(cookie string, resident demoCookie, houses []int64, premise func(int64, string) int64, people []demoPerson, residents int64) {
	t := demoProjectWords[s.t.lang]
	var users struct {
		Items []struct{ ID int64 } `json:"items"`
	}
	s.call("GET", "/api/v1/admin/users?q="+strings.TrimPrefix(people[0].phone, "+"), cookie, nil, &users)
	if s.err != nil || len(users.Items) == 0 {
		if s.err == nil {
			s.err = fmt.Errorf("no demo resident for projects")
		}
		return
	}
	residentID := users.Items[0].ID
	s.call("GET", "/api/v1/admin/users?q="+strings.TrimPrefix(people[1].phone, "+"), cookie, nil, &users)
	if s.err != nil || len(users.Items) == 0 {
		return
	}
	second := users.Items[0].ID
	var polls struct {
		Items []struct{ ID int64 } `json:"items"`
	}
	s.call("GET", "/api/v1/admin/polls?tab=open", cookie, nil, &polls)
	create := func(p demoProjectText) int64 {
		var out struct{ ID int64 }
		s.call("POST", "/api/v1/admin/projects", cookie, map[string]any{"title": p.title, "summary": p.summary}, &out)
		return out.ID
	}
	day0 := func(daysFromNow int) string { return time.Now().UTC().AddDate(0, 0, daysFromNow).Format("2006-01-02") }
	// The admin manages every project from the admin panel's routes; residents use the cabinet's (cab).
	path := func(id int64, rest string) string { return fmt.Sprintf("/api/v1/admin/projects/%d%s", id, rest) }
	cab := func(id int64, rest string) string { return fmt.Sprintf("/api/v1/projects/%d%s", id, rest) }
	patch := func(id int64, in map[string]any) { s.call("PATCH", path(id, ""), cookie, in, nil) }
	team := func(id int64, members ...map[string]any) {
		s.call("PUT", fmt.Sprintf("/api/v1/admin/projects/%d/team", id), cookie, map[string]any{"members": members}, nil)
	}
	publish := func(id int64) { s.call("POST", fmt.Sprintf("/api/v1/admin/projects/%d/publish", id), cookie, nil, nil) }
	stage := func(id int64, in map[string]any) int64 {
		var out struct {
			Stages []struct{ ID int64 } `json:"stages"`
		}
		s.call("POST", path(id, "/stages"), cookie, in, &out)
		if len(out.Stages) == 0 {
			return 0
		}
		return out.Stages[len(out.Stages)-1].ID
	}

	// Benches: an idea, published, nothing else yet (created first, so it lists last).
	benches := create(t.benches)
	publish(benches)

	// Radiators: done, in house 2, two finished stages.
	radiators := create(t.radiators)
	patch(radiators, map[string]any{"collectionOn": true, "scope": "houses", "houseIds": []int64{houses[1]}, "premiseTypes": []string{"apartment"},
		"plannedStart": "2026-06-01", "plannedEnd": "2026-09-30"})
	var radiatorStages []int64
	for i, title := range t.radiators.stages {
		st := stage(radiators, map[string]any{"title": title, "target": []int64{6000000, 7500000}[i]})
		if i == 0 {
			s.form("POST", path(radiators, fmt.Sprintf("/stages/%d/close", st)), cookie, map[string]string{"note": t.radiatorsClosed},
				demoFile{"act-floors-1-8.pdf", demoPDF("Act of acceptance", "Radiators, floors 1-8", "Sample HOA")})
		} else {
			s.call("PATCH", path(radiators, fmt.Sprintf("/stages/%d", st)), cookie, map[string]any{"status": "done"}, nil)
		}
		radiatorStages = append(radiatorStages, st)
	}
	team(radiators, map[string]any{"userId": second, "money": true, "work": true, "manage": true})
	publish(radiators)
	patch(radiators, map[string]any{"status": "done", "actualEnd": "2026-10-12"})

	// Barrier: a draft the admin is still thinking about.
	create(t.barrier)

	// Battery: house 1, two stages, the first done, the second collecting; the demo resident leads it.
	battery := create(t.battery)
	patch(battery, map[string]any{"collectionOn": true, "description": t.battery.description, "scope": "houses", "houseIds": []int64{houses[0]},
		"status": "execution", "plannedStart": "2026-11-01", "plannedEnd": "2027-01-31",
		"payWays": []map[string]any{{"kind": "jar", "url": "https://send.monobank.ua/jar/demo-battery"}, {"kind": "cash", "text": t.cashTo}}})
	first := stage(battery, map[string]any{"title": t.battery.stages[0], "target": 1200000})
	s.form("POST", path(battery, fmt.Sprintf("/stages/%d/close", first)), cookie, map[string]string{"note": t.batteryClosed},
		demoFile{"inverter.png", demoCover(3)}, demoFile{"act.pdf", demoPDF("Act of acceptance", "Battery and inverter installed", "Sample HOA")})
	second2 := stage(battery, map[string]any{"title": t.battery.stages[1], "target": 1300000, "collectionOpen": true, "status": "execution", "suggest": "equal"})
	s.upload(path(battery, "/cover"), cookie, "battery.png", demoCover(1))
	team(battery, map[string]any{"userId": residentID, "money": true, "work": true, "manage": true},
		map[string]any{"userId": second, "work": true})
	publish(battery)

	// Cameras: the whole community, no stages, a collection open, three ways to pay and the poll.
	cameras := create(t.cameras)
	in := map[string]any{"collectionOn": true, "description": t.cameras.description, "status": "preparation", "plannedStart": "2026-12-15", "showContributors": true,
		"collection": map[string]any{"target": 4800000, "collectionOpen": true, "suggest": "area"},
		"payWays": []map[string]any{
			{"kind": "jar", "url": "https://send.monobank.ua/jar/demo-cameras"},
			{"kind": "account", "recipient": t.recipient, "iban": "UA213223130000026007233566001", "purpose": t.purpose},
			{"kind": "cash", "text": t.cashTo},
		}}
	if len(polls.Items) > 0 {
		in["pollIds"] = []int64{polls.Items[0].ID}
	}
	patch(cameras, in)
	s.upload(path(cameras, "/cover"), cookie, "cameras.png", demoCover(0))
	team(cameras, map[string]any{"userId": second, "money": true, "manage": true},
		map[string]any{"userId": residentID, "work": true})
	publish(cameras)

	// Clean-up: no money at all, the team's percentage shows how far it is (made last, so the ids above stay).
	cleanup := create(t.cleanup)
	patch(cleanup, map[string]any{"description": t.cleanup.description, "status": "execution", "progressPercent": 60,
		"scope": "houses", "houseIds": []int64{houses[0]}, "plannedStart": day0(-20), "plannedEnd": day0(25)})
	team(cleanup, map[string]any{"userId": residentID, "work": true, "manage": true})
	publish(cleanup)

	// Money. The admin records what the teams received; residents say "I contributed" themselves.
	day := func(daysAgo int) string { return time.Now().UTC().AddDate(0, 0, -daysAgo).Format("2006-01-02") }
	record := func(project, stage int64, house int, number string, amount int64, way string, daysAgo int) {
		in := map[string]any{"amount": amount, "way": way, "day": day(daysAgo)}
		if stage != 0 {
			in["stageId"] = stage
		}
		if number != "" {
			in["premiseId"] = premise(houses[house], number)
		}
		s.call("POST", path(project, "/contributions"), cookie, in, nil)
	}
	other := func(project, stage int64, name string, amount int64, daysAgo int) {
		in := map[string]any{"otherName": name, "amount": amount, "way": "account", "day": day(daysAgo)}
		if stage != 0 {
			in["stageId"] = stage
		}
		s.call("POST", path(project, "/contributions"), cookie, in, nil)
	}
	contribute := func(who demoCookie, project int64, amount int64, way, note string, daysAgo int) int64 {
		s.agree(who.Name+"="+who.Value, "projects.contributions")
		var out struct {
			MySubmissions []struct{ ID int64 } `json:"mySubmissions"`
		}
		s.call("POST", cab(project, "/contribute"), who.Name+"="+who.Value, map[string]any{"amount": amount, "way": way, "note": note,
			"day": day(daysAgo)}, &out)
		if len(out.MySubmissions) == 0 {
			return 0
		}
		return out.MySubmissions[0].ID
	}
	neighbour := s.login(people[2].phone, people[2].tg) // flat 23 of house 1
	far := s.login(people[4].phone, people[4].tg)       // flat 31 of house 1

	// Cameras: flats of both houses, a parking place (counts in the money, not in "contributed") and a sponsor.
	for i, f := range []struct {
		house  int
		number string
		amount int64
	}{{0, "3", 60000}, {0, "8", 45000}, {0, "12", 50000}, {0, "26", 80000}, {0, "35", 40000}, {1, "47", 70000}, {1, "52", 50000},
		{1, "66", 100000}, {1, "81", 30000}, {1, "103", 60000}, {1, "118", 45000}} {
		record(cameras, 0, f.house, f.number, f.amount, []string{"jar", "account", "cash"}[i%3], 12-i)
	}
	record(cameras, 0, 0, s.t.prefix("P-7"), 20000, "cash", 6)
	other(cameras, 0, t.sponsor, 500000, 9)
	contribute(resident, cameras, 75000, "jar", t.notes[0], 1)
	if id := contribute(far, cameras, 40000, "jar", "", 3); id != 0 {
		s.call("POST", path(cameras, fmt.Sprintf("/contributions/%d/reject", id)), cookie, map[string]any{"reason": t.reject}, nil)
	}

	// Battery: the first stage collected with HOA funds, the second collecting; two neighbours wait for the
	// resident (its Money lead) to confirm.
	for i, f := range []struct {
		number string
		amount int64
	}{{"2", 50000}, {"5", 100000}, {"9", 60000}, {"14", 40000}, {"17", 100000}, {"19", 50000}, {"27", 80000}, {"33", 70000}, {"41", 50000}} {
		record(battery, first, 0, f.number, f.amount, []string{"cash", "jar"}[i%2], 30-i)
	}
	other(battery, first, t.hoaFunds, 600000, 25)
	for i, n := range []string{"2", "5", "11", "29", "36"} {
		record(battery, second2, 0, n, 30000+int64(i)*5000, "jar", 6-i)
	}
	other(battery, second2, t.stateAid, 300000, 4)
	contribute(neighbour, battery, 31000, "cash", t.notes[1], 1)
	contribute(far, battery, 50000, "account", t.notes[2], 0)

	// Expenses. The battery shows its lines to residents; the radiators keep them for the team; the clean-up has no
	// collection and is paid from the HOA's funds, so residents see only what was spent.
	expense := func(project, stage, line int64, what string, amount int64, daysAgo int, files ...demoFile) {
		f := map[string]string{"what": what, "amount": fmt.Sprint(amount), "day": day(daysAgo)}
		if stage != 0 {
			f["stageId"] = fmt.Sprint(stage)
		}
		if line != 0 {
			f["estimateLineId"] = fmt.Sprint(line)
		}
		s.form("POST", path(project, "/expenses"), cookie, f, files...)
	}
	receipt := func(name, what string, amount int64) demoFile {
		return demoFile{name, demoPDF("Receipt", what, fmt.Sprintf("Total: %d.%02d", amount/100, amount%100), "Sample shop")}
	}
	patch(battery, map[string]any{"expensesOn": true, "showExpenses": true, "estimateOn": true, "showEstimate": true})
	// The battery's estimate: its second stage collects exactly what the estimate says.
	var plan []int64
	for i, l := range []struct{ stage, qty, price int64 }{
		{first, 1000, 880000}, {first, 1000, 300000}, {second2, 120000, 4500}, {second2, 12000, 35000}, {second2, 1000, 340000},
	} {
		var out struct {
			Lines []struct{ ID int64 } `json:"lines"`
		}
		s.call("POST", path(battery, "/estimate/lines"), cookie, map[string]any{"stageId": l.stage, "what": t.batteryPlan[i][0],
			"unit": t.batteryPlan[i][1], "qty": l.qty, "price": l.price}, &out)
		if len(out.Lines) == 0 {
			return
		}
		plan = append(plan, out.Lines[len(out.Lines)-1].ID)
	}
	s.call("PATCH", path(battery, fmt.Sprintf("/stages/%d", second2)), cookie, map[string]any{"targetFromEstimate": true}, nil)
	expense(battery, first, plan[0], t.batteryCosts[0], 900000, 28, receipt("receipt-battery.pdf", "Battery LiFePO4 200 Ah", 900000))
	expense(battery, first, plan[1], t.batteryCosts[1], 280000, 27, receipt("receipt-inverter.pdf", "Inverter 3 kW", 280000))
	expense(battery, second2, plan[2], t.batteryCosts[2], 45000, 3, demoFile{"receipt-cable.png", demoScan(4)})
	expense(battery, second2, 0, t.batteryExtra, 18000, 2)
	patch(cleanup, map[string]any{"expensesOn": true})
	expense(cleanup, 0, 0, t.cleanupCosts[0], 120000, 12, receipt("receipt-paint.pdf", "Paint 10 l", 120000))
	expense(cleanup, 0, 0, t.cleanupCosts[1], 225000, 5)

	// Radiators: paid in full long ago.
	if len(radiatorStages) == 2 {
		patch(radiators, map[string]any{"expensesOn": true})
		expense(radiators, radiatorStages[0], 0, t.radiatorCosts[0], 5400000, 125, receipt("invoice-1.pdf", "Radiators x 16", 5400000))
		expense(radiators, radiatorStages[1], 0, t.radiatorCosts[1], 6600000, 90, receipt("invoice-2.pdf", "Radiators x 16", 6600000))
		expense(radiators, radiatorStages[1], 0, t.radiatorCosts[2], 1200000, 70)
		for i, n := range []string{"45", "50", "58", "63", "70", "77", "85", "96", "110", "124"} {
			record(radiators, radiatorStages[i%2], 1, n, 200000+int64(i%3)*50000, "account", 120-i)
		}
		other(radiators, radiatorStages[0], t.hoaFunds, 3800000, 110)
		other(radiators, radiatorStages[1], t.hoaFunds, 5000000, 80)
	}

	// Telegram (§9): the battery and the cameras announce to the residents' chats; the battery's status is pinned
	// there. Its lead writes an update in the cabinet, the admin one about the cameras in the admin panel.
	for _, id := range []int64{battery, cameras} {
		patch(id, map[string]any{"labelIds": []int64{residents}})
	}
	s.call("POST", path(battery, "/status"), cookie, map[string]any{"pin": true}, nil)
	s.call("POST", path(cameras, "/status"), cookie, map[string]any{"pin": false}, nil)
	s.call("POST", cab(battery, "/updates"), resident.Name+"="+resident.Value, map[string]any{"body": t.batteryUpdate, "labelIds": []int64{residents}}, nil)
	s.call("POST", path(cameras, "/updates"), cookie, map[string]any{"body": t.camerasUpdate, "labelIds": []int64{residents}}, nil)
}

// form sends a multipart form with fields and "files", as the panel does for expenses and stage closings.
func (s *seeder) form(method, path, cookie string, fields map[string]string, files ...demoFile) {
	if s.err != nil {
		return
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
	req, _ := http.NewRequest(method, s.base+path, &body)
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
		s.err = fmt.Errorf("%s %s = %d %s", method, path, r.StatusCode, b)
	}
}
