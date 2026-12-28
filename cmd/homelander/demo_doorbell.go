package main

import "fmt"

// demoGate is a gate shared by the demo's houses, per language.
var demoGate = map[string]string{"uk": "Хвіртка з вулиці", "en": "Street gate"}

var (
	demoBarrier = map[string]string{"uk": "Шлагбаум у двір", "en": "Yard barrier"}
	demoCourier = map[string]string{"uk": "Кур’єр або гість", "en": "Courier or guest"}
)

// gateModule installs the barrier module the agent proposed, lets residents use it and give it to guests, and puts it
// behind a QR code at the barrier and at the shared gate.
func (s *seeder) gateModule(cookie string, proposal int64) {
	var p struct {
		Proposal struct {
			PreviewHash string `json:"previewHash"`
		} `json:"proposal"`
	}
	s.call("GET", fmt.Sprintf("/api/v1/admin/proposals/%d", proposal), cookie, nil, &p)
	s.call("POST", fmt.Sprintf("/api/v1/admin/proposals/%d/apply", proposal), cookie, map[string]any{"previewHash": p.Proposal.PreviewHash}, nil)
	var roles []struct {
		ID          int64    `json:"id"`
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Automatic   bool     `json:"automatic"`
		Permissions []string `json:"permissions"`
	}
	s.call("GET", "/api/v1/admin/roles", cookie, nil, &roles)
	for _, r := range roles {
		if r.Automatic {
			s.call("PATCH", fmt.Sprintf("/api/v1/admin/roles/%d", r.ID), cookie, map[string]any{"name": r.Name, "description": r.Description,
				"permissions": append(r.Permissions, "module:gate.open")}, nil)
		}
	}
	s.call("POST", "/api/v1/admin/guest-pass-types", cookie, map[string]any{"name": demoCourier[s.t.lang], "enabled": true,
		"permissions": []string{"module:gate.open"}, "issuers": map[string]any{"residents": true, "statusIds": []int64{}, "roleIds": []int64{}}, "maxActive": 3, "maxHours": 24}, nil)
	open := []map[string]any{{"module": "gate", "action": "open", "opens": true}}
	var barrier struct {
		ID int64 `json:"id"`
	}
	s.call("POST", "/api/v1/admin/doorbell/points", cookie, map[string]any{"name": demoBarrier[s.t.lang]}, &barrier)
	s.call("PUT", fmt.Sprintf("/api/v1/admin/doorbell/points/%d/use", barrier.ID), cookie, map[string]any{"rings": false, "actions": open}, nil)
	var page struct {
		Points []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"points"`
	}
	s.call("GET", "/api/v1/admin/doorbell", cookie, nil, &page)
	for _, p := range page.Points {
		if p.Name == demoGate[s.t.lang] {
			s.call("PUT", fmt.Sprintf("/api/v1/admin/doorbell/points/%d/use", p.ID), cookie, map[string]any{"rings": true, "actions": open}, nil)
		}
	}
	if s.err != nil {
		s.err = fmt.Errorf("barrier module: %w", s.err)
	}
}

// doorbell turns the Doorbell module on and gives QR codes to the entrances of the small house, one of the big houses and a
// shared gate. The resident's own sticker is made in the cabinet, and a ring needs a visitor in Telegram.
func (s *seeder) doorbell(cookie string, houses []int64) {
	s.call("PUT", "/api/v1/admin/modules/doorbell", cookie, map[string]any{"enabled": true}, nil)
	var house struct {
		Entrances []struct {
			ID int64 `json:"id"`
		} `json:"entrances"`
	}
	s.call("GET", fmt.Sprintf("/api/v1/admin/stock/%d", houses[len(houses)-1]), cookie, nil, &house)
	for _, e := range house.Entrances {
		s.call("POST", "/api/v1/admin/doorbell/points", cookie, map[string]any{"entranceId": e.ID}, nil)
	}
	s.call("POST", "/api/v1/admin/doorbell/points", cookie, map[string]any{"houseId": houses[0]}, nil)
	s.call("POST", "/api/v1/admin/doorbell/points", cookie, map[string]any{"name": demoGate[s.t.lang]}, nil)
	if s.err != nil {
		s.err = fmt.Errorf("doorbell: %w", s.err)
	}
}
