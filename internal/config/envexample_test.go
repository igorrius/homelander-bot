package config

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestEnvExampleMatchesCode keeps .env.example, the documented list of every
// variable, in step with the variables the binary reads.
func TestEnvExampleMatchesCode(t *testing.T) {
	read := map[string]bool{}

	// Everything Load asks for, in both update modes (webhook reaches
	// TELEGRAM_WEBHOOK_SECRET; an empty HTTP_ADDR reaches PORT).
	for _, env := range []map[string]string{
		{"TELEGRAM_UPDATES": "polling", "HTTP_ADDR": ":8080"},
		{"TELEGRAM_UPDATES": "webhook"},
	} {
		_, _ = Load(func(k string) string { read[k] = true; return env[k] })
	}

	// Direct reads elsewhere, such as the restore command.
	literal := regexp.MustCompile(`[gG]etenv\("([A-Z][A-Z0-9_]+)"\)`)
	for _, dir := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range literal.FindAllStringSubmatch(string(src), -1) {
				read[m[1]] = true
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	listed := map[string]bool{}
	f, err := os.Open("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	line := regexp.MustCompile(`^#?\s?([A-Z][A-Z0-9_]+)=`)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m := line.FindStringSubmatch(sc.Text()); m != nil {
			listed[m[1]] = true
		}
	}

	var undocumented, unused []string
	for k := range read {
		if !listed[k] {
			undocumented = append(undocumented, k)
		}
	}
	for k := range listed {
		if !read[k] {
			unused = append(unused, k)
		}
	}
	slices.Sort(undocumented)
	slices.Sort(unused)
	if len(undocumented) > 0 {
		t.Errorf("read by the code but missing from .env.example: %v", undocumented)
	}
	if len(unused) > 0 {
		t.Errorf("listed in .env.example but not read by the code: %v", unused)
	}
}
