package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
)

// demoProjectText is one invented project in one language.
type demoProjectText struct {
	title, summary, description string
	stages                      []string
}

// demoProjectTexts are the projects module's invented projects and words in one language.
type demoProjectTexts struct {
	cameras, battery, barrier, radiators, benches demoProjectText
	cashTo, recipient, purpose                    string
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
		cashTo:  "Олені Коваленко, кв. 17", recipient: "ОСББ «Липовий квартал»", purpose: "Благодійний внесок на камери",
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
		cashTo:  "Emma Collins, flat 17", recipient: "Linden Quarter HOA", purpose: "Donation for the cameras",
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
// resident (people[0]) leads the battery project and does the work on the cameras.
func (s *seeder) projects(cookie string, houses []int64, people []demoPerson) {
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
	resident := users.Items[0].ID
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
	path := func(id int64, rest string) string { return fmt.Sprintf("/api/v1/projects/%d%s", id, rest) }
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
	patch(radiators, map[string]any{"scope": "houses", "houseIds": []int64{houses[1]}, "premiseTypes": []string{"apartment"},
		"plannedStart": "2026-06-01", "plannedEnd": "2026-09-30"})
	for i, title := range t.radiators.stages {
		st := stage(radiators, map[string]any{"title": title, "target": []int64{6000000, 7500000}[i]})
		s.call("PATCH", path(radiators, fmt.Sprintf("/stages/%d", st)), cookie, map[string]any{"status": "done"}, nil)
	}
	team(radiators, map[string]any{"userId": second, "money": true, "work": true, "manage": true})
	publish(radiators)
	patch(radiators, map[string]any{"status": "done", "actualEnd": "2026-10-12"})

	// Barrier: a draft the admin is still thinking about.
	create(t.barrier)

	// Battery: house 1, two stages, the first done, the second collecting; the demo resident leads it.
	battery := create(t.battery)
	patch(battery, map[string]any{"description": t.battery.description, "scope": "houses", "houseIds": []int64{houses[0]},
		"status": "execution", "plannedStart": "2026-11-01", "plannedEnd": "2027-01-31",
		"payWays": []map[string]any{{"kind": "jar", "url": "https://send.monobank.ua/jar/demo-battery"}, {"kind": "cash", "text": t.cashTo}}})
	first := stage(battery, map[string]any{"title": t.battery.stages[0], "target": 1200000})
	s.call("PATCH", path(battery, fmt.Sprintf("/stages/%d", first)), cookie, map[string]any{"status": "done"}, nil)
	stage(battery, map[string]any{"title": t.battery.stages[1], "target": 1300000, "collectionOpen": true, "status": "execution"})
	s.upload(path(battery, "/cover"), cookie, "battery.png", demoCover(1))
	team(battery, map[string]any{"userId": resident, "money": true, "work": true, "manage": true},
		map[string]any{"userId": second, "work": true})
	publish(battery)

	// Cameras: the whole community, no stages, a collection open, three ways to pay and the poll.
	cameras := create(t.cameras)
	in := map[string]any{"description": t.cameras.description, "status": "preparation", "plannedStart": "2026-12-15",
		"collection": map[string]any{"target": 4800000, "collectionOpen": true, "suggest": "equal"},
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
		map[string]any{"userId": resident, "work": true})
	publish(cameras)
}
