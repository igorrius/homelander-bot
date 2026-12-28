package main

import "fmt"

// demoGate is a gate shared by the demo's houses, per language.
var demoGate = map[string]string{"uk": "Хвіртка з вулиці", "en": "Street gate"}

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
