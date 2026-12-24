package main

import (
	"fmt"
	"strings"
)

// demoRequestWords are the demo's request texts per language.
type demoRequestWords struct {
	urgencies             [3]string // emergency, urgent, normal
	categories            [4]string // plumbing, lifts, electricity, cleaning
	workers, workersAbout string
	leakTitle, leakText   string
	lightTitle, lightText string
	liftTitle, liftText   string
	caller                string
	teamNote, publicNote  string
	trashTitle, trashText string
	trashOutcome          string
	residentReply         string
	// Two more calls about the same lift, merged into the first as duplicates.
	liftAgain [2]string
	callers   [2]string
	// noAnswer is the outcome a finished request closes with by itself after 72 hours.
	noAnswer string
	// The rule that opens a request when a lift stands for ten minutes.
	ruleTitle, ruleUntil string
}

var demoRequestTexts = map[string]demoRequestWords{
	"uk": {
		urgencies:  [3]string{"Аварійна", "Термінова", "Звичайна"},
		categories: [4]string{"Сантехніка", "Ліфти", "Електрика", "Прибирання"},
		workers:    "Майстри", workersAbout: "Сантехніки й електрики, що виконують звернення.",
		leakTitle:     "Тече зі стелі у ванній",
		leakText:      "Від учора ввечері на стелі у ванній мокра пляма, сьогодні капає. Сусідів згори вдома немає.",
		lightTitle:    "Не світить лампа на 3 поверсі",
		lightText:     "Біля ліфта на третьому поверсі темно вже кілька днів.",
		liftTitle:     "Ліфт зупинився між поверхами",
		liftText:      "Пасажирський ліфт стоїть між 5 і 6 поверхами, людей усередині немає.",
		caller:        "Ольга Кравець",
		teamNote:      "Стояк гарячої води, ймовірно, муфта на 6 поверсі. Потрібен доступ у квартиру 21, власник повертається о 18:00.",
		publicNote:    "Майстер прийде сьогодні після 18:00, спершу огляне квартиру над вами.",
		trashTitle:    "Не вивезли сміття біля 2 під'їзду",
		trashText:     "Контейнери переповнені з понеділка.",
		trashOutcome:  "Перевізник вивіз контейнери й додав вивезення по четвергах.",
		residentReply: "Дякую! Буду вдома з 18:00.",
		liftAgain:     [2]string{"Не працює ліфт", "Ліфт стоїть, не можу підняти візок"},
		callers:       [2]string{"Ігор Савчук", "Марія Литвин"},
		noAnswer:      "Роботу виконано. Закрито автоматично: зауважень за 72 години не було.",
		ruleTitle:     "Ліфт {{id}} зупинився",
		ruleUntil:     "Ліфт {{id}} знову працює.",
	},
	"en": {
		urgencies:  [3]string{"Emergency", "Urgent", "Normal"},
		categories: [4]string{"Plumbing", "Lifts", "Electricity", "Cleaning"},
		workers:    "Repair team", workersAbout: "Plumbers and electricians who do the work.",
		leakTitle:     "Water dripping from the bathroom ceiling",
		leakText:      "Since last night there's a wet patch on the bathroom ceiling, now it drips. The neighbours upstairs are away.",
		lightTitle:    "No light on the 3rd floor",
		lightText:     "It has been dark by the lift on the third floor for a few days.",
		liftTitle:     "Lift stopped between floors",
		liftText:      "The passenger lift is stuck between floors 5 and 6, nobody inside.",
		caller:        "Olga Kravets",
		teamNote:      "Hot water riser, probably the coupling on floor 6. Need access to flat 21, the owner is back at 6 pm.",
		publicNote:    "A plumber comes today after 6 pm and first checks the flat above yours.",
		trashTitle:    "Bins by entrance 2 not emptied",
		trashText:     "The bins have been overflowing since Monday.",
		trashOutcome:  "The carrier emptied the bins and added a Thursday collection.",
		residentReply: "Thank you! I'm home from 6 pm.",
		liftAgain:     [2]string{"Lift not working", "Lift is stuck, I can't get the pram up"},
		callers:       [2]string{"Ihor Savchuk", "Maria Lytvyn"},
		noAnswer:      "The work is done. Closed automatically: no remarks in 72 hours.",
		ruleTitle:     "Lift {{id}} has stopped",
		ruleUntil:     "Lift {{id}} works again.",
	},
}

// requests turns the Requests module on with categories, urgency levels and a repair team, and fills the board: the
// resident's leak (accepted, with a closed team note and a public answer), a dark landing, a dispatcher's call about a
// lift (with two duplicates merged into it), and a closed request about the bins.
func (s *seeder) requests(cookie string, resident, worker demoCookie, houses []int64, people []demoPerson) {
	if s.err != nil {
		return
	}
	w := demoRequestTexts[s.t.lang]
	s.call("PUT", "/api/v1/admin/modules/requests", cookie, map[string]any{"enabled": true}, nil)
	urg := make([]int64, 3)
	for i, c := range []string{"red", "orange", "blue"} {
		var u struct{ ID int64 }
		s.call("POST", "/api/v1/admin/request-setup/urgencies", cookie, map[string]any{"name": w.urgencies[i], "color": c}, &u)
		urg[i] = u.ID
	}
	var role struct{ ID int64 }
	s.call("POST", "/api/v1/admin/roles", cookie, map[string]any{"name": w.workers, "description": w.workersAbout,
		"permissions": []string{"requests.work"}}, &role)
	var users struct {
		Items []struct{ ID int64 } `json:"items"`
	}
	// The worker is the neighbour the vehicles demo signed in (people[1]).
	wcookie := worker.Name + "=" + worker.Value
	s.call("GET", "/api/v1/admin/users?q="+strings.TrimPrefix(people[1].phone, "+"), cookie, nil, &users)
	if s.err == nil && len(users.Items) == 0 {
		s.err = fmt.Errorf("requests: no demo worker")
	}
	if s.err != nil {
		return
	}
	workerID := users.Items[0].ID
	s.call("POST", fmt.Sprintf("/api/v1/admin/users/%d/roles", workerID), cookie, map[string]any{"roleId": role.ID}, nil)
	cat := make([]int64, 4)
	for i, icon := range []string{"droplet", "elevator", "bolt", "broom"} {
		var c struct{ ID int64 }
		team := []int64{}
		if i != 1 {
			team = []int64{role.ID}
		}
		def := urg[2]
		if i == 1 {
			def = urg[1]
		}
		// Lifts go through the dispatcher; the team takes electricity itself; plumbing either way.
		dist := []string{"both", "dispatcher", "team", "dispatcher"}[i]
		s.call("POST", "/api/v1/admin/request-setup/categories", cookie, map[string]any{"name": w.categories[i], "icon": icon,
			"defaultUrgencyId": def, "residentsMayFile": true, "teamRoleIds": team, "distribution": dist}, &c)
		cat[i] = c.ID
	}

	// Deadlines: two working hours to accept, three days for an urgent request, and a finished one closes by itself.
	for _, d := range []map[string]any{
		{"process": "basic", "state": "new", "limit": 120, "workHours": true, "enabled": true,
			"steps": []map[string]any{{"after": -30, "do": "remind"}, {"after": 0, "do": "dispatchers"}}},
		{"urgencyId": urg[1], "limit": 3 * 24 * 60, "enabled": true, "steps": []map[string]any{{"after": -12 * 60, "do": "remind"}}},
		{"process": "basic", "state": "done", "limit": 3 * 24 * 60, "enabled": true,
			"steps": []map[string]any{{"after": 0, "do": "edge", "edge": "close", "text": w.noAnswer}}},
	} {
		s.call("POST", "/api/v1/admin/request-setup/deadlines", cookie, d, nil)
	}

	// A lift that stands for ten minutes opens a request by itself.
	is := func(field, value string) []map[string]any {
		return []map[string]any{{"field": field, "op": "eq", "value": value}}
	}
	s.call("POST", "/api/v1/admin/request-setup/rules", cookie, map[string]any{"name": w.categories[1], "enabled": true,
		"topic": "telemetry.state_changed", "only": is("kind", "lift"), "when": is("state", "off"), "hold": 10, "key": "lift:{{id}}",
		"categoryId": cat[1], "urgencyId": urg[1], "title": w.ruleTitle, "place": map[string]any{"scope": "house", "id": houses[1]},
		"until": is("state", "on"), "untilText": w.ruleUntil}, nil)

	// The resident files about their flat and their entrance from the cabinet.
	rc := resident.Name + "=" + resident.Value
	var catalog struct {
		Places []struct {
			Scope      string `json:"scope"`
			PremiseID  int64  `json:"premiseId"`
			EntranceID int64  `json:"entranceId"`
			HouseID    int64  `json:"houseId"`
		} `json:"places"`
	}
	s.call("GET", "/api/v1/me/requests/catalog", rc, nil, &catalog)
	var flat, entrance, house int64
	for _, p := range catalog.Places {
		switch {
		case p.Scope == "premise" && flat == 0:
			flat = p.PremiseID
		case p.Scope == "entrance" && entrance == 0:
			entrance = p.EntranceID
		case p.Scope == "house" && house == 0:
			house = p.HouseID
		}
	}
	type filed struct{ ID, Number int64 }
	var leak, trash, lift filed
	s.call("POST", "/api/v1/me/requests", rc, map[string]any{"categoryId": cat[0], "title": w.leakTitle, "text": w.leakText,
		"scope": "premise", "premiseId": flat}, &leak)
	lightPlace := map[string]any{"scope": "house", "houseId": house}
	if entrance != 0 {
		lightPlace = map[string]any{"scope": "entrance", "entranceId": entrance}
	}
	s.call("POST", "/api/v1/me/requests", rc, mergeMaps(lightPlace, map[string]any{"categoryId": cat[2], "title": w.lightTitle,
		"text": w.lightText}), nil)

	// The dispatcher takes a call about a lift and files a request about the bins.
	s.call("POST", "/api/v1/admin/requests", cookie, map[string]any{"categoryId": cat[1], "urgencyId": urg[0], "title": w.liftTitle,
		"text": w.liftText, "scope": "house", "houseId": houses[1], "callerName": w.caller, "callerPhone": "+380671234567"}, &lift)
	// Two more neighbours call about the same lift; the dispatcher marks their requests duplicates of the first.
	for i, title := range w.liftAgain {
		var d filed
		s.call("POST", "/api/v1/admin/requests", cookie, map[string]any{"categoryId": cat[1], "title": title, "text": w.liftText,
			"scope": "house", "houseId": houses[1], "callerName": w.callers[i]}, &d)
		s.call("PUT", fmt.Sprintf("/api/v1/admin/requests/%d/merge", d.ID), cookie, map[string]any{"main": lift.Number}, nil)
	}
	s.call("POST", "/api/v1/admin/requests", cookie, map[string]any{"categoryId": cat[3], "title": w.trashTitle, "text": w.trashText,
		"scope": "house", "houseId": houses[0]}, &trash)

	// The leak is accepted with the plumber, who notes the cause for the team; the resident gets an answer and replies.
	s.call("POST", fmt.Sprintf("/api/v1/me/requests/%d/transitions", leak.ID), cookie, map[string]any{"edge": "accept",
		"assignees": []int64{workerID}}, nil)
	s.call("POST", fmt.Sprintf("/api/v1/me/requests/%d/transitions", leak.ID), wcookie, map[string]any{"edge": "start"}, nil)
	s.call("POST", fmt.Sprintf("/api/v1/me/requests/%d/comments", leak.ID), wcookie, map[string]any{"text": w.teamNote, "public": false}, nil)
	s.call("POST", fmt.Sprintf("/api/v1/me/requests/%d/comments", leak.ID), cookie, map[string]any{"text": w.publicNote, "public": true}, nil)
	s.call("POST", fmt.Sprintf("/api/v1/me/requests/%d/comments", leak.ID), rc, map[string]any{"text": w.residentReply}, nil)

	// The bins: accepted, done and closed with the outcome the resident reads in the bot.
	s.call("POST", fmt.Sprintf("/api/v1/me/requests/%d/transitions", trash.ID), cookie, map[string]any{"edge": "accept",
		"assignees": []int64{workerID}}, nil)
	s.call("POST", fmt.Sprintf("/api/v1/me/requests/%d/transitions", trash.ID), wcookie, map[string]any{"edge": "start"}, nil)
	s.call("POST", fmt.Sprintf("/api/v1/me/requests/%d/transitions", trash.ID), wcookie, map[string]any{"edge": "finish"}, nil)
	s.call("POST", fmt.Sprintf("/api/v1/me/requests/%d/transitions", trash.ID), cookie, map[string]any{"edge": "close",
		"texts": map[string]string{"outcome": w.trashOutcome}}, nil)
	if s.err != nil {
		s.err = fmt.Errorf("requests: %w", s.err)
	}
}
