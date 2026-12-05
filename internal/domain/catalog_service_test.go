package domain_test

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestHouseValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	cases := []struct {
		h    domain.House
		want map[string]string
	}{
		{domain.House{Name: ""}, map[string]string{"name": "required"}},
		{domain.House{Name: "x", Kind: "garage"}, map[string]string{"kind": "invalid"}},
		{domain.House{Name: "x", Floors: ptr(0)}, map[string]string{"floors": "out_of_range"}},
		{domain.House{Name: "x", Latitude: ptr(91.0)}, map[string]string{"latitude": "out_of_range"}},
		{domain.House{Name: "x", Longitude: ptr(-181.0)}, map[string]string{"longitude": "out_of_range"}},
	}
	for _, c := range cases {
		_, err := e.catalog.CreateHouse(ctx, c.h, actor(adm))
		wantFields(t, err, c.want)
	}
	h, err := e.catalog.CreateHouse(ctx, domain.House{Name: " 24 ", Floors: ptr(16)}, actor(adm))
	if err != nil || h.ID == 0 || h.Name != "24" || h.Kind != domain.HouseResidential {
		t.Fatalf("CreateHouse = %+v, %v", h, err)
	}
	p, err := e.catalog.CreateHouse(ctx, domain.House{Name: "Parking", Kind: domain.HouseOther}, actor(adm))
	if err != nil || p.Kind != domain.HouseOther {
		t.Fatalf("CreateHouse other = %+v, %v", p, err)
	}
}

func TestHouseDetail(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_ = e.users.Apply(ctx, e.application("+380500000001"), public)
	h, st, err := e.catalog.HouseDetail(ctx, e.house.ID)
	want := domain.TypeCount{Total: 10, WithResidents: 1}
	if err != nil || h.ID != e.house.ID || st.People != 1 || st.ByType[domain.PremiseApartment] != want {
		t.Errorf("HouseDetail = %+v %+v %v", h, st, err)
	}
}

func TestStatusValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	_, err := e.catalog.CreateStatus(ctx, domain.ResidencyStatus{Code: "Bad Code", Names: domain.LocalizedText{"uk": "x"}}, actor(adm))
	wantFields(t, err, map[string]string{"code": "invalid"})
	_, err = e.catalog.CreateStatus(ctx, domain.ResidencyStatus{Code: "relative", Names: domain.LocalizedText{"en": "Relative"}}, actor(adm))
	wantFields(t, err, map[string]string{"names": "required"})
	_, err = e.catalog.CreateStatus(ctx, domain.ResidencyStatus{Code: "relative", Names: domain.LocalizedText{"uk": "Родич", "de": "x"}}, actor(adm))
	wantFields(t, err, map[string]string{"names": "invalid"})
	_, err = e.catalog.CreateStatus(ctx, domain.ResidencyStatus{Code: "owner", Names: domain.LocalizedText{"uk": "x"}}, actor(adm))
	wantFields(t, err, map[string]string{"code": "taken"})
	st, err := e.catalog.CreateStatus(ctx, domain.ResidencyStatus{Code: "relative", Names: domain.LocalizedText{"uk": "Родич", "en": "Relative"}}, actor(adm))
	if err != nil || st.ID == 0 {
		t.Fatalf("CreateStatus = %+v, %v", st, err)
	}
}

func TestSiteValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	_, err := e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "de"}, actor(adm))
	wantFields(t, err, map[string]string{"defaultLocale": "invalid"})
	_, err = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk", CommunityName: domain.LocalizedText{"de": "x"}}, actor(adm))
	wantFields(t, err, map[string]string{"communityName": "invalid"})
	_, err = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk", WelcomeText: domain.LocalizedText{"uk": string(bytes.Repeat([]byte("я"), 2001))}}, actor(adm))
	wantFields(t, err, map[string]string{"welcomeText": "too_long"})
	got, err := e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "en", CommunityName: domain.LocalizedText{"uk": "Дім"}}, actor(adm))
	if err != nil || got.DefaultLocale != "en" || got.CommunityName["uk"] != "Дім" {
		t.Errorf("SaveSite = %+v, %v", got, err)
	}
}

func TestSiteLanguages(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	if st, _ := e.catalog.Site(ctx); !slices.Equal(st.Languages, []string{"uk", "en"}) {
		t.Errorf("default languages = %v", st.Languages)
	}
	_, err := e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk", Languages: []string{}}, actor(adm))
	wantFields(t, err, map[string]string{"languages": "required"})
	_, err = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk", Languages: []string{"uk", "de"}}, actor(adm))
	wantFields(t, err, map[string]string{"languages": "invalid"})
	_, err = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk", Languages: []string{"en"}}, actor(adm))
	wantFields(t, err, map[string]string{"defaultLocale": "disabled"})
	var saved domain.SiteSettings
	e.catalog.SiteSaved = func(st domain.SiteSettings) { saved = st }
	got, err := e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "en", Languages: []string{"en"},
		CommunityName: domain.LocalizedText{"uk": "Дім", "en": "Home"}}, actor(adm))
	if err != nil || !slices.Equal(got.Languages, []string{"en"}) || got.CommunityName["uk"] != "Дім" || !slices.Equal(saved.Languages, []string{"en"}) {
		t.Fatalf("SaveSite = %+v, %v (hook got %v)", got, err, saved.Languages)
	}
	// Languages left out stay as they are.
	got, err = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "en"}, actor(adm))
	if err != nil || !slices.Equal(got.Languages, []string{"en"}) {
		t.Errorf("kept languages = %v, %v", got.Languages, err)
	}
	if st, _ := e.catalog.Site(ctx); !slices.Equal(st.Languages, []string{"en"}) {
		t.Errorf("stored languages = %v", st.Languages)
	}
}

func TestCatalogAudit(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	h, _ := e.catalog.CreateHouse(ctx, domain.House{Name: "2"}, actor(adm))
	_, _ = e.catalog.UpdateHouse(ctx, h, actor(adm))
	_, _ = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk"}, actor(adm))
	for _, a := range []string{domain.ActHouseCreated, domain.ActHouseUpdated, domain.ActSiteUpdated} {
		if e.auditCount(a) != 1 {
			t.Errorf("audit %s missing", a)
		}
	}
}

func TestSiteHomeItems(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	items := []domain.HomeItem{
		{Key: "contacts", Title: domain.LocalizedText{"uk": " Контакти ", "en": "Contacts"}},
		{Key: "house.address", Title: domain.LocalizedText{}},
		{Key: "contacts", Title: domain.LocalizedText{"uk": "Друге"}},
	}
	got, err := e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk", HomeItems: items}, actor(adm))
	want := []domain.HomeItem{{Key: "contacts", Title: domain.LocalizedText{"uk": "Контакти", "en": "Contacts"}}, {Key: "house.address", Title: domain.LocalizedText{}}}
	if err != nil || !reflect.DeepEqual(got.HomeItems, want) {
		t.Fatalf("SaveSite = %+v, %v", got.HomeItems, err)
	}
	stored, _ := e.catalog.Site(ctx)
	if !reflect.DeepEqual(stored.HomeItems, want) {
		t.Fatalf("stored = %+v", stored.HomeItems)
	}
	_, err = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk", HomeItems: []domain.HomeItem{{Key: "Bad Key"}}}, actor(adm))
	wantFields(t, err, map[string]string{"homeItems": "invalid"})
	_, err = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk", HomeItems: []domain.HomeItem{{Key: "a", Title: domain.LocalizedText{"uk": strings.Repeat("я", 101)}}}}, actor(adm))
	wantFields(t, err, map[string]string{"homeItems": "too_long"})
	many := make([]domain.HomeItem, 21)
	for i := range many {
		many[i] = domain.HomeItem{Key: fmt.Sprintf("k%d", i)}
	}
	_, err = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk", HomeItems: many}, actor(adm))
	wantFields(t, err, map[string]string{"homeItems": "too_many"})
	// Saving without items clears them; an empty site has none.
	got, _ = e.catalog.SaveSite(ctx, domain.SiteSettings{DefaultLocale: "uk"}, actor(adm))
	if got.HomeItems == nil || len(got.HomeItems) != 0 {
		t.Fatalf("cleared = %#v", got.HomeItems)
	}
}
