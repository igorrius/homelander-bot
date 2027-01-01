package main

import (
	_ "embed"
	"fmt"
)

//go:embed demodata/pet-dog.png
var demoDog []byte

//go:embed demodata/pet-cat.png
var demoCat []byte

// demoPetTexts are the demo's pets per language, and where the neighbour saw a dog.
var demoPetTexts = map[string]struct{ dog, cat, place string }{
	"uk": {"Лара, руда такса", "Мурчик, сірий у смужку", "Біля арки, сидить під лавкою"},
	"en": {"Lara, a red dachshund", "Smokey, grey tabby", "By the archway, sitting under the bench"},
}

// pets turns the Pets module on, gives the resident a dog with a code and another service's tag and a cat, and has the
// neighbour find a dog without a tag, so the cabinet shows the pets and a found animal waiting for an answer.
func (s *seeder) pets(cookie string, resident, neighbour demoCookie) {
	t := demoPetTexts[s.t.lang]
	s.call("PUT", "/api/v1/admin/modules/pets", cookie, map[string]any{"enabled": true}, nil)
	rc, nc := resident.Name+"="+resident.Value, neighbour.Name+"="+neighbour.Value
	s.agree(rc, "pets.registry")
	var dog struct {
		ID int64 `json:"id"`
	}
	s.call("POST", "/api/v1/me/pets", rc, map[string]any{"kind": "dog", "about": t.dog, "photoId": s.petPhoto(rc, demoDog), "tag": "A40417"}, &dog)
	s.call("POST", fmt.Sprintf("/api/v1/me/pets/%d/qr", dog.ID), rc, map[string]any{"replace": false}, nil)
	s.call("POST", "/api/v1/me/pets", rc, map[string]any{"kind": "cat", "about": t.cat, "photoId": s.petPhoto(rc, demoCat)}, nil)
	s.call("POST", "/api/v1/me/pet-calls", nc, map[string]any{"kind": "dog", "photoId": s.petPhoto(nc, demoDog), "note": t.place}, nil)
	if s.err != nil {
		s.err = fmt.Errorf("pets: %w", s.err)
	}
}

func (s *seeder) petPhoto(cookie string, data []byte) int64 {
	var out struct {
		PhotoID int64 `json:"photoId"`
	}
	s.sendFile("/api/v1/me/pets/photo", cookie, "pet.png", data, &out)
	return out.PhotoID
}
