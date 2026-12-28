package main

import "fmt"

// demoVehicleTexts are the demo's car names per language; the plates are the same everywhere.
var demoVehicleTexts = map[string][3]string{
	"uk": {"Сіра Škoda Octavia", "Синій Renault Kangoo", "Біла Toyota Corolla"},
	"en": {"Grey Škoda Octavia", "Blue Renault Kangoo", "White Toyota Corolla"},
}

// vehicles turns the Vehicles module and calls by QR codes on, gives the resident two cars and a neighbour one, and has that neighbour call
// the owner of the resident's first car, so the cabinet shows the cars and an incoming call waiting for an answer.
// It returns the neighbour's session (a demo person signs in once: the offline bot keeps every code it sent).
func (s *seeder) vehicles(cookie string, resident demoCookie, people []demoPerson) demoCookie {
	if s.err != nil {
		return demoCookie{}
	}
	names := demoVehicleTexts[s.t.lang]
	s.call("PUT", "/api/v1/admin/modules/vehicles", cookie, map[string]any{"enabled": true}, nil)
	rc := resident.Name + "=" + resident.Value
	s.agree(rc, "vehicles.registry")
	var settings map[string]any
	s.call("GET", "/api/v1/admin/vehicles/settings", cookie, nil, &settings)
	if s.err != nil {
		return demoCookie{}
	}
	settings["qrCalls"] = true
	s.call("PUT", "/api/v1/admin/vehicles/settings", cookie, settings, nil)
	s.call("POST", "/api/v1/me/vehicles", rc, map[string]string{"name": names[0], "plate": "HL-452-KX"}, nil)
	s.call("POST", "/api/v1/me/vehicles", rc, map[string]string{"name": names[1], "plate": "BC 917 TA"}, nil)

	neighbour := people[1]
	nc := s.login(neighbour.phone, neighbour.tg)
	if s.err != nil {
		return demoCookie{}
	}
	ncookie := nc.Name + "=" + nc.Value
	s.agree(ncookie, "vehicles.registry")
	s.call("POST", "/api/v1/me/vehicles", ncookie, map[string]string{"name": names[2], "plate": "KM 3310 E"}, nil)
	s.call("POST", "/api/v1/me/vehicle-calls", ncookie, map[string]string{"plate": "hl 452 kx", "reason": "blocking"}, nil)
	if s.err != nil {
		s.err = fmt.Errorf("vehicles: %w", s.err)
	}
	return nc
}
