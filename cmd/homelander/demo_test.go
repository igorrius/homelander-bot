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
			case <-time.After(60 * time.Second):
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
			cancel()
			if err := <-done; err != nil {
				t.Fatalf("runDemo = %v", err)
			}
		})
	}
}
