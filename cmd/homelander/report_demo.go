package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/config"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/report"
	"github.com/igorrius/homelander-bot/internal/report/samples"
	"github.com/igorrius/homelander-bot/locales"
)

// reportCmd runs "homelander report …".
func reportCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "demo" {
		return fmt.Errorf("unknown report command\n%s", usage)
	}
	return reportDemo(ctx, args[1:], stdout, stderr)
}

// reportDemo renders the sample reports (made-up data) in Ukrainian and
// English to a folder as PDF, PNG, SVG and CSV.
func reportDemo(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("report demo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "report-demo", "folder to write the files to")
	only := fs.String("only", "", "draw only these samples, comma-separated: "+strings.Join(samples.Names, ", "))
	if err := fs.Parse(args); err != nil {
		return err
	}
	want := map[string]bool{}
	for _, n := range strings.Split(*only, ",") {
		if n = strings.TrimSpace(n); n != "" {
			if !slices.Contains(samples.Names, n) {
				return fmt.Errorf("report demo: no sample %q (samples: %s)", n, strings.Join(samples.Names, ", "))
			}
			want[n] = true
		}
	}
	if err := os.MkdirAll(*dir, 0o750); err != nil {
		return err
	}
	tr, err := i18n.New(locales.FS, config.SupportedLocales[0], config.SupportedLocales)
	if err != nil {
		return err
	}
	r := report.New(tr)
	kyiv, err := time.LoadLocation("Europe/Kyiv")
	if err != nil {
		kyiv = time.UTC
	}
	now := time.Now()
	for _, lang := range []string{"uk", "en"} {
		for _, s := range samples.All(lang, now) {
			if len(want) > 0 && !want[s.Name] {
				continue
			}
			s.Report.Location = kyiv
			for _, f := range []struct {
				ext  string
				draw func(context.Context, io.Writer, domain.Report) error
			}{
				{"pdf", r.PDF}, {"png", r.PNG}, {"svg", r.SVG},
				{"csv", func(_ context.Context, w io.Writer, rep domain.Report) error { return domain.WriteReportCSV(w, rep) }},
			} {
				var buf bytes.Buffer
				if err := f.draw(ctx, &buf, s.Report); err != nil {
					return fmt.Errorf("%s %s %s: %w", s.Name, lang, f.ext, err)
				}
				name := filepath.Join(*dir, s.Name+"."+lang+"."+f.ext)
				if err := os.WriteFile(name, buf.Bytes(), 0o600); err != nil {
					return err
				}
				if _, err := fmt.Fprintf(stdout, "%s\t%d KB\n", name, (buf.Len()+1023)/1024); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
