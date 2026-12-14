package main

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"github.com/igorrius/homelander-bot/locales"
)

// Every private command registered with HandleCommand is in the bot menu, which shows bot.commands.<name>; a missing
// key would show the raw key.
func TestRegisteredCommandsHaveMenuTexts(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	names := regexp.MustCompile(`HandleCommand\("([a-z]+)"`).FindAllSubmatch(src, -1)
	if len(names) == 0 {
		t.Fatal("no HandleCommand registrations found in main.go")
	}
	files, err := locales.FS.ReadDir(".")
	if err != nil || len(files) == 0 {
		t.Fatalf("locales: %v %d", err, len(files))
	}
	for _, f := range files {
		raw, err := locales.FS.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Bot struct {
				Commands map[string]string `json:"commands"`
			} `json:"bot"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if doc.Bot.Commands[string(n[1])] == "" {
				t.Errorf("%s: no bot.commands.%s", f.Name(), n[1])
			}
		}
	}
}
