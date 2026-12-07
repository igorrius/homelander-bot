package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

// TestDemoSeeds runs the demo in both languages: the seeding goes through the whole API, so a
// change that breaks it (a renamed field, a new required value) fails here, not in `make screenshots`.
func TestDemoSeeds(t *testing.T) {
	for _, lang := range []string{"uk", "en"} {
		t.Run(lang, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			pr, pw := io.Pipe()
			done := make(chan error, 1)
			go func() {
				done <- runDemo(ctx, []string{"--addr", freeAddr(t), "--lang", lang, "--dir", t.TempDir()}, pw, io.Discard)
				_ = pw.Close()
			}()
			lines := make(chan string, 1)
			go func() {
				sc := bufio.NewScanner(pr)
				if sc.Scan() {
					lines <- sc.Text()
				}
				close(lines)
				_, _ = io.Copy(io.Discard, pr)
			}()
			var out demoOutput
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("demo ended without output: %v", <-done)
				}
				if err := json.Unmarshal([]byte(line), &out); err != nil {
					t.Fatalf("output %q: %v", line, err)
				}
			// Seeding goes through the whole API on the pure-Go SQLite: about 30 s per language under -race alone,
			// and over a minute on a CI runner busy with the other packages' tests. The wait is a hang guard, not a
			// speed check.
			case <-time.After(3 * time.Minute):
				t.Fatal("demo did not finish seeding")
			}
			if out.Admin.Value == "" || out.Resident.Value == "" {
				t.Fatalf("output = %+v", out)
			}
			// The resident's session works and sees the appeal the demo filed.
			req, _ := http.NewRequest("GET", out.URL+"/api/v1/me/penalties", nil)
			req.Header.Set("Cookie", out.Resident.Name+"="+out.Resident.Value)
			r, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			var mine struct {
				Items []struct {
					Appeal *struct{ State string } `json:"appeal"`
				} `json:"items"`
			}
			_ = json.NewDecoder(r.Body).Decode(&mine)
			_ = r.Body.Close()
			if r.StatusCode != 200 || len(mine.Items) != 1 || mine.Items[0].Appeal == nil {
				t.Fatalf("resident penalties = %d %+v", r.StatusCode, mine)
			}
			// The stock has areas (filled in by an import), except house 3, left as after the upgrade.
			req, _ = http.NewRequest("GET", out.URL+"/api/v1/admin/stock/areas", nil)
			req.Header.Set("Cookie", out.Admin.Name+"="+out.Admin.Value)
			if r, err = http.DefaultClient.Do(req); err != nil {
				t.Fatal(err)
			}
			var areas struct {
				Houses []struct {
					Premises, WithArea int
					AreaTotal          int64
				} `json:"houses"`
			}
			_ = json.NewDecoder(r.Body).Decode(&areas)
			_ = r.Body.Close()
			// Houses 1–3, the parking, the house with four entrances (39 flats), the community premises.
			if len(areas.Houses) != 6 || areas.Houses[0].WithArea != areas.Houses[0].Premises || areas.Houses[0].AreaTotal == 0 ||
				areas.Houses[2].WithArea != 0 || areas.Houses[4].Premises != 39 || areas.Houses[5].AreaTotal == 0 {
				t.Errorf("areas = %+v", areas)
			}
			// Property: five records to check (one from the cabinet), co-owners with 1/3 and 2/3, an organisation,
			// a closed sale, an expired power of attorney.
			getAs := func(c demoCookie, path string, v any) {
				t.Helper()
				req, _ := http.NewRequest("GET", out.URL+path, nil)
				req.Header.Set("Cookie", c.Name+"="+c.Value)
				r, err := http.DefaultClient.Do(req)
				if err != nil || r.StatusCode != 200 {
					t.Fatalf("GET %s = %v %v", path, r, err)
				}
				_ = json.NewDecoder(r.Body).Decode(v)
				_ = r.Body.Close()
			}
			get := func(path string, v any) { t.Helper(); getAs(out.Admin, path, v) }
			var queue struct{ Total int }
			get("/api/v1/admin/property/queue", &queue)
			var owners struct {
				Items []struct{ Kind string } `json:"items"`
				Total int
			}
			get("/api/v1/admin/property/owners?pageSize=100", &owners)
			orgs := 0
			for _, o := range owners.Items {
				if o.Kind == "organisation" {
					orgs++
				}
			}
			if queue.Total != 5 || owners.Total < 10 || orgs != 1 {
				t.Errorf("property: queue %d, owners %d, organisations %d", queue.Total, owners.Total, orgs)
			}
			// The demo resident's cabinet: a verified record, a rejected submission and a pending one.
			var myRecords struct {
				Premises []struct {
					Records []struct{ State string } `json:"records"`
				} `json:"premises"`
			}
			getAs(out.Resident, "/api/v1/me/property", &myRecords)
			states := map[string]int{}
			for _, p := range myRecords.Premises {
				for _, r := range p.Records {
					states[r.State]++
				}
			}
			if states["verified"] != 1 || states["rejected"] != 1 || states["pending"] != 1 {
				t.Errorf("resident's records = %v", states)
			}
			cancel()
			if err := <-done; err != nil {
				t.Fatalf("runDemo = %v", err)
			}
		})
	}
}
