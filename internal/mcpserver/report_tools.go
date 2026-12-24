package mcpserver

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/buildinfo"
	"github.com/igorrius/homelander-bot/internal/domain"
)

// ReportRenderer draws report files (internal/report.Renderer, one per server: one render at a time). A busy or
// slow renderer gives an error wrapping domain.ErrReportBusy.
type ReportRenderer interface {
	PDF(ctx context.Context, w io.Writer, rep domain.Report) error
	PNG(ctx context.Context, w io.Writer, rep domain.Report) error
	SVG(ctx context.Context, w io.Writer, rep domain.Report) error
}

//go:embed report_guide.md
var reportGuideSource string

// ReportGuide tells a model how to make a custom report from Homelander's data; report_guide returns it and it is
// the resource ReportGuideURI. It carries the repository address of this build.
var ReportGuide = strings.ReplaceAll(reportGuideSource, "{{repo_url}}", buildinfo.RepoURL)

// ReportGuideURI is the MCP resource of the report guide.
const ReportGuideURI = "homelander://guide/report"

// The tools' descriptions are written for a model that has never seen Homelander.
const (
	reportListDesc  = `List the reports this resident community (a housing association) has now. Kinds: "poll" (a vote among residents: turnout and results), "project" (a community project: money collected, stages, spending), "questionnaire" (a form residents fill in: who answered, by entrance, the answers to its choice questions, and for admins the grid of premises; never texts, phones or names), "meeting" (the voting of a general meeting, by area: turnout, decisions, sections and which premises took part, never how anyone voted), "register" (ownership of the premises: verified, pending, none) and "coverage" (which flats have residents registered in Homelander). Each entry has kind, id (0 for register and coverage), title, state, and per level ("open" = what residents may see, "closed" = admins only) the files report_file can draw and whether that level has the per-flat table. Read report_guide before making a custom report.`
	reportDataDesc  = `Get one report's data as JSON (take kind and id from report_list): headline numbers (kpis), a donut, a ranking of sections (entrances or houses), bars (poll options, project stages), grids of premises painted by state (tones), the per-flat table and notes, all texts already in the report's language. level "open" is what residents may see and may be shown to them; "closed" is for admins and the team only (more detail: every flat, amounts). Reports are about premises, never people: there are no names or phones. Amounts: {"v": n, "unit": ""} is a count, unit "money" is minor units (kopecks) of the report's currency, unit "area" is hundredths of m². lang: "uk" or "en", default the community's language. Every call is recorded in the audit log. Read report_guide first.`
	reportFileDesc  = `Get Homelander's own drawing of a report (take kind and id from report_list): "png" (a 1280×1280 card, returned as an image), "pdf" (A4 pages: summary, results, grids of flats, the per-flat table; returned as a base64 resource), "svg" (the card as SVG text) or "csv" (the per-flat table, only for levels where report_list says table: true). The files already carry the "Powered by Homelander" footer. Use them as they are or as a starting point for your own design. Only one report is drawn at a time on the server: if it is busy, wait a minute and try again. Closed-level files are recorded in the audit log.`
	reportGuideDesc = `Read this before making a custom report, poster, slides or dashboard from Homelander's reports: the required "Powered by Homelander" credit, what the open and closed levels mean and where each may be shown, privacy rules, how to get the data (report_list, report_data) and our files (report_file), and a worked example.`
)

type (
	reportLevelOut struct {
		Level   string   `json:"level" jsonschema:"open: what residents may see; closed: admins and the team only"`
		Formats []string `json:"formats" jsonschema:"files report_file can draw at this level: pdf, png, svg, and csv when the level has the per-flat table"`
		Table   bool     `json:"table" jsonschema:"the level has the per-flat table and the grids of premises"`
	}
	reportEntryOut struct {
		Kind   string           `json:"kind" jsonschema:"poll, project, questionnaire, meeting, register or coverage"`
		ID     int64            `json:"id" jsonschema:"the poll's, project's, questionnaire's or meeting's id; 0 for register and coverage"`
		Title  string           `json:"title"`
		State  string           `json:"state,omitempty" jsonschema:"poll, questionnaire and meeting: open or closed; project: idea, preparation, execution, done or cancelled"`
		Levels []reportLevelOut `json:"levels"`
	}
	reportListOut struct {
		Reports []reportEntryOut `json:"reports"`
		// Lang is the community's language: the default of report_data and report_file.
		Lang string `json:"lang" jsonschema:"the community's language, the default of report_data and report_file"`
	}
	reportIn struct {
		Kind  string `json:"kind" jsonschema:"poll, project, questionnaire, meeting, register or coverage"`
		ID    int64  `json:"id,omitempty" jsonschema:"the poll's, project's, questionnaire's or meeting's id from report_list; 0 or omitted for register and coverage"`
		Level string `json:"level" jsonschema:"open (what residents may see) or closed (admins and the team only)"`
		Lang  string `json:"lang,omitempty" jsonschema:"uk or en, of those the community uses; default the community's language"`
		reportPart
	}
	// reportPart is a part of a meeting's report.
	reportPart struct {
		Part    string `json:"part,omitempty" jsonschema:"kind meeting only: all (the default), section (one section, see section) or public (turnout and decisions alone, for people outside)"`
		Section string `json:"section,omitempty" jsonschema:"with part section: the section's key from meeting_sends_get"`
	}
	reportDataOut struct {
		Kind   string        `json:"kind"`
		ID     int64         `json:"id"`
		Level  string        `json:"level"`
		Lang   string        `json:"lang"`
		Report domain.Report `json:"report"`
	}
	reportFileIn struct {
		Kind   string `json:"kind" jsonschema:"poll, project, questionnaire, meeting, register or coverage"`
		ID     int64  `json:"id,omitempty" jsonschema:"the poll's, project's, questionnaire's or meeting's id from report_list; 0 or omitted for register and coverage"`
		Level  string `json:"level" jsonschema:"open (what residents may see) or closed (admins and the team only)"`
		Format string `json:"format" jsonschema:"png, pdf, svg or csv"`
		Lang   string `json:"lang,omitempty" jsonschema:"uk or en, of those the community uses; default the community's language"`
		reportPart
	}
)

func (p reportPart) scope() domain.MeetingReportScope {
	return domain.MeetingReportScope{Part: p.Part, Section: p.Section}
}

// reportLocales are the languages a report is built in.
var reportLocales = []string{"uk", "en"}

func (t tools) reportArgs(ctx context.Context, kind string, id int64, level, lang string) (domain.ReportKind, domain.ReportLevel, string, error) {
	k := domain.ReportKind(kind)
	switch k {
	case domain.ReportPoll, domain.ReportProject, domain.ReportQuestionnaire, domain.ReportMeeting:
		if id <= 0 {
			return "", "", "", inputError("id: give the %s's id from report_list", kind)
		}
	case domain.ReportRegister, domain.ReportCoverage:
		if id != 0 {
			return "", "", "", inputError("id: the %s report is about the whole community; give id 0 or leave it out", kind)
		}
	default:
		return "", "", "", inputError("kind: one of poll, project, questionnaire, meeting, register, coverage")
	}
	l := domain.ReportLevel(level)
	if l != domain.ReportOpen && l != domain.ReportClosed {
		return "", "", "", inputError("level: open or closed")
	}
	langs := t.reportLangs(ctx)
	if lang == "" {
		lang = t.d.Reports.Locale(ctx)
		if !slices.Contains(langs, lang) {
			lang = langs[0]
		}
	}
	if !slices.Contains(langs, lang) {
		return "", "", "", inputError("lang: %s", strings.Join(langs, " or "))
	}
	return k, l, lang, nil
}

// reportLangs are the report languages the community uses; when it uses
// none of them (only added languages), every report language, English first.
func (t tools) reportLangs(ctx context.Context) []string {
	if t.d.Catalog == nil {
		return reportLocales
	}
	st, err := t.d.Catalog.Site(ctx)
	if err != nil {
		return reportLocales
	}
	langs := slices.DeleteFunc(slices.Clone(reportLocales), func(l string) bool { return !slices.Contains(st.Languages, l) })
	if len(langs) == 0 {
		return []string{"en", "uk"}
	}
	return langs
}

// reportError explains the errors of the report tools; others go through toolError.
func reportError(kind domain.ReportKind, err error) error {
	switch {
	case errors.Is(err, domain.ErrReportBusy):
		return plainError("report_busy: the server draws one report at a time and is busy (or the drawing took too long); wait a minute and call report_file again")
	case errors.Is(err, domain.ErrModuleOff):
		module := map[domain.ReportKind]string{domain.ReportPoll: "Polls", domain.ReportProject: "Projects", domain.ReportQuestionnaire: "Questionnaires", domain.ReportMeeting: "Meetings", domain.ReportRegister: "Property"}[kind]
		return plainError("module_off: the " + module + " module is turned off, so this report does not exist now; see report_list")
	case errors.Is(err, domain.ErrProjectDraft):
		return plainError("not found: the project is a draft and has no report until it is published; see report_list")
	case (kind == domain.ReportPoll || kind == domain.ReportQuestionnaire || kind == domain.ReportMeeting) && errors.Is(err, domain.ErrConflict):
		return plainError("not found: a cancelled " + string(kind) + " has no report; see report_list")
	case errors.Is(err, domain.ErrNotFound):
		return plainError("not found: no such report now (drafts have none); see report_list")
	case errors.Is(err, domain.ErrForbidden):
		return plainError("forbidden: reports are for active admins")
	}
	return err
}

// user is the admin behind the token.
func (t tools) user(req *mcp.CallToolRequest) (domain.User, error) {
	if req != nil && req.Extra != nil {
		if p, ok := principalOf(req.Extra.TokenInfo); ok {
			return p.User, nil
		}
	}
	return domain.User{}, errors.New("not authorized")
}

// reportName is the file name of a report, as the admin panel downloads it.
func reportName(kind domain.ReportKind, id int64, level domain.ReportLevel, format string) string {
	if id == 0 {
		return string(kind) + "-report-" + string(level) + "." + format
	}
	return string(kind) + "-" + strconv.FormatInt(id, 10) + "-report-" + string(level) + "." + format
}

func (t tools) addReports(s *mcp.Server) {
	d := t.d
	s.AddResource(&mcp.Resource{URI: ReportGuideURI, Name: "report-guide", Title: "How to make a custom report from Homelander's data", MIMEType: "text/markdown"},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: ReportGuideURI, MIMEType: "text/markdown", Text: ReportGuide}}}, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "report_guide", Description: reportGuideDesc},
		func(context.Context, *mcp.CallToolRequest, noArgs) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: ReportGuide}}}, nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "report_list", Description: reportListDesc},
		func(ctx context.Context, req *mcp.CallToolRequest, _ noArgs) (*mcp.CallToolResult, reportListOut, error) {
			u, err := t.user(req)
			if err != nil {
				return nil, reportListOut{}, err
			}
			es, err := d.Reports.List(ctx, u)
			if err != nil {
				return nil, reportListOut{}, t.toolError(reportError("", err))
			}
			out := reportListOut{Reports: make([]reportEntryOut, 0, len(es)), Lang: d.Reports.Locale(ctx)}
			for _, e := range es {
				o := reportEntryOut{Kind: string(e.Kind), ID: e.ID, Title: e.Title, State: e.State, Levels: make([]reportLevelOut, 0, len(e.Levels))}
				for _, l := range e.Levels {
					o.Levels = append(o.Levels, reportLevelOut{Level: string(l.Level), Formats: l.Formats, Table: l.Table})
				}
				out.Reports = append(out.Reports, o)
			}
			return nil, out, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "report_data", Description: reportDataDesc},
		func(ctx context.Context, req *mcp.CallToolRequest, in reportIn) (*mcp.CallToolResult, reportDataOut, error) {
			var zero reportDataOut
			u, err := t.user(req)
			if err != nil {
				return nil, zero, err
			}
			a, err := actor(req)
			if err != nil {
				return nil, zero, err
			}
			kind, level, lang, err := t.reportArgs(ctx, in.Kind, in.ID, in.Level, in.Lang)
			if err != nil {
				return nil, zero, err
			}
			rep, err := d.Reports.BuildPart(ctx, kind, in.ID, in.scope(), level, lang, u)
			if err != nil {
				return nil, zero, t.toolError(reportError(kind, err))
			}
			if err := d.Reports.Exported(ctx, a, domain.ActReportRead, kind, in.ID, level, "json"); err != nil {
				return nil, zero, t.toolError(err)
			}
			return nil, reportDataOut{Kind: string(kind), ID: in.ID, Level: string(level), Lang: lang, Report: rep}, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "report_file", Description: reportFileDesc},
		func(ctx context.Context, req *mcp.CallToolRequest, in reportFileIn) (*mcp.CallToolResult, any, error) {
			u, err := t.user(req)
			if err != nil {
				return nil, nil, err
			}
			a, err := actor(req)
			if err != nil {
				return nil, nil, err
			}
			kind, level, lang, err := t.reportArgs(ctx, in.Kind, in.ID, in.Level, in.Lang)
			if err != nil {
				return nil, nil, err
			}
			if !slices.Contains(domain.ReportFormats, in.Format) {
				return nil, nil, inputError("format: png, pdf, svg or csv")
			}
			rep, err := d.Reports.BuildPart(ctx, kind, in.ID, in.scope(), level, lang, u)
			if err != nil {
				return nil, nil, t.toolError(reportError(kind, err))
			}
			if kind == domain.ReportMeeting && level == domain.ReportOpen && (in.Format == "png" || in.Format == "svg") {
				rep = rep.ForChats()
			}
			var buf bytes.Buffer
			switch in.Format {
			case "pdf":
				err = d.Render.PDF(ctx, &buf, rep)
			case "png":
				err = d.Render.PNG(ctx, &buf, rep)
			case "svg":
				err = d.Render.SVG(ctx, &buf, rep)
			case "csv":
				if rep.Table == nil {
					return nil, nil, plainError("no_table: the " + string(level) + " level of this report has no per-flat table, so no CSV; report_list says which level has one (table: true)")
				}
				err = domain.WriteReportCSV(&buf, rep)
			}
			if err != nil {
				return nil, nil, t.toolError(reportError(kind, err))
			}
			if level == domain.ReportClosed {
				if err := d.Reports.Exported(ctx, a, domain.ActReportExported, kind, in.ID, level, in.Format); err != nil {
					return nil, nil, t.toolError(err)
				}
			}
			name := reportName(kind, in.ID, level, in.Format)
			uri := "homelander://report/" + name
			about := fmt.Sprintf("%s: %q, %s level, %s, %d bytes. Homelander's own drawing; it already carries the \"Powered by Homelander\" footer.",
				name, rep.Title, level, lang, buf.Len())
			var file mcp.Content
			switch in.Format {
			case "png":
				file = &mcp.ImageContent{Data: buf.Bytes(), MIMEType: "image/png"}
			case "pdf":
				file = &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{URI: uri, MIMEType: "application/pdf", Blob: buf.Bytes()}}
			case "svg":
				file = &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{URI: uri, MIMEType: "image/svg+xml", Text: buf.String()}}
			case "csv":
				if lang == "uk" {
					about += ` Columns are separated by ";" and numbers have a decimal comma.`
				} else {
					about += ` Columns are separated by "," and numbers have a decimal point.`
				}
				file = &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{URI: uri, MIMEType: "text/csv",
					Text: strings.TrimPrefix(buf.String(), "\ufeff")}}
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: about}, file}}, nil, nil
		})
}
