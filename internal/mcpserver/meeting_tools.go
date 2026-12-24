package mcpserver

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// General meetings through MCP (#109): an agent prepares a voting and its sheet; starting, cancelling and deleting are
// proposals an admin applies.

type meetingIDIn struct {
	ID int64 `json:"id" jsonschema:"the meeting's id from meeting_list"`
}

type meetingRowOut struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	State      string `json:"state" jsonschema:"draft, open (people vote; the agenda is frozen), closed (the count is final) or cancelled"`
	HeldOn     string `json:"held_on"`
	SurveyFrom string `json:"survey_from"`
	SurveyTo   string `json:"survey_to"`
	Questions  int    `json:"questions"`
	AdminURL   string `json:"admin_url"`
}

type meetingListOut struct {
	Meetings []meetingRowOut `json:"meetings"`
}

type meetingQuestionIO struct {
	ID         int64   `json:"id,omitempty" jsonschema:"keep the id of a question that stays; absent adds one"`
	Title      string  `json:"title" jsonschema:"as in the agenda; the number is the question's place in the list, don't write it"`
	Resolution string  `json:"resolution" jsonschema:"the draft decision people vote on, Markdown: paragraphs, lists, **bold**"`
	Counting   string  `json:"counting,omitempty" jsonschema:"area (the default: a vote weighs the premise's area times the share) or owner (every owner one vote)"`
	Majority   int     `json:"majority,omitempty" jsonschema:"accepted when more than this percent of ALL votes are for it: 50 (the default) to 75"`
	NotOnSheet bool    `json:"not_on_sheet,omitempty" jsonschema:"decided at the meeting itself: it keeps its number but is not printed"`
	Withdrawn  bool    `json:"withdrawn,omitempty" jsonschema:"taken off the vote: printed with a note, nobody answers"`
	FileIDs    []int64 `json:"file_ids,omitempty" jsonschema:"attachments: ids from meeting_file_upload, or the ones it already has; one left out is deleted"`
}

type meetingSettingsIO struct {
	AnswerFor     string   `json:"answer_for" jsonschema:"the word for a vote in favour, as people write it by hand"`
	AnswerAgainst string   `json:"answer_against"`
	AnswerAbstain string   `json:"answer_abstain,omitempty" jsonschema:"a third answer; leave out for none (it counts the same as against)"`
	Sheet         string   `json:"sheet" jsonschema:"each (a sheet for each premise) or one (one for all premises of an owner)"`
	Revote        bool     `json:"revote" jsonschema:"a person may sign a new sheet instead of theirs"`
	Results       string   `json:"results" jsonschema:"who sees the totals while people vote: residents or staff"`
	Turnout       string   `json:"turnout" jsonschema:"who sees which premises voted: residents or staff"`
	HouseIDs      []int64  `json:"house_ids,omitempty" jsonschema:"houses that vote; empty: all"`
	Types         []string `json:"types" jsonschema:"premise types that vote: apartment, nonresidential, parking, storage, technical"`
	FieldIDs      []int64  `json:"field_ids,omitempty" jsonschema:"ownership custom fields the sheet prints (fields_list)"`
	Trial         bool     `json:"trial,omitempty" jsonschema:"a rehearsal: only the people of label_ids see it, are written to and vote, each for an invented apartment"`
	Tell          string   `json:"tell,omitempty" jsonschema:"whom the bot invites and reminds: voters (everyone who can vote in the cabinet, the default), labels (of those, only the people of label_ids) or nobody; it never changes who may vote"`
	LabelIDs      []int64  `json:"label_ids,omitempty" jsonschema:"labels (label_list) for trial or tell: labels"`
}

type meetingOut struct {
	ID           int64                 `json:"id"`
	Rev          int                   `json:"rev"`
	State        string                `json:"state"`
	Title        string                `json:"title"`
	Organisation string                `json:"organisation"`
	HeldOn       string                `json:"held_on"`
	HeldAt       string                `json:"held_at"`
	Place        string                `json:"place"`
	SurveyFrom   string                `json:"survey_from"`
	SurveyTo     string                `json:"survey_to"`
	Intro        string                `json:"intro"`
	Surveyor     string                `json:"surveyor"`
	Settings     meetingSettingsIO     `json:"settings"`
	Questions    []meetingQuestionIO   `json:"questions"`
	Premises     int                   `json:"premises" jsonschema:"how many premises vote"`
	Area         int64                 `json:"area" jsonschema:"their area, in hundredths of m²"`
	Votes        int                   `json:"votes" jsonschema:"confirmed owners' shares"`
	Weight       int64                 `json:"weight" jsonschema:"what those votes weigh, in hundredths of m²"`
	Confirmed    int                   `json:"confirmed" jsonschema:"premises with a confirmed owner"`
	Issues       []domain.MeetingIssue `json:"issues" jsonschema:"what is left to do; blocks: the voting can't start until it is fixed; question is the number of the question, 0: the meeting"`
	Ready        bool                  `json:"ready"`
	WillTell     int                   `json:"will_tell" jsonschema:"for a draft: how many people the bot will invite once it starts"`
	AdminURL     string                `json:"admin_url"`
}

type meetingCreateIn struct {
	Title string `json:"title" jsonschema:"what admins call it, in the community's language"`
	From  int64  `json:"from,omitempty" jsonschema:"copy the texts, questions and settings of this earlier meeting"`
}

type meetingSaveIn struct {
	ID           int64                `json:"id"`
	Rev          int                  `json:"rev" jsonschema:"rev from meeting_get; the save is refused when someone changed the draft since"`
	Title        *string              `json:"title,omitempty"`
	Organisation *string              `json:"organisation,omitempty" jsonschema:"as printed on the sheet"`
	HeldOn       *string              `json:"held_on,omitempty" jsonschema:"the meeting's day, YYYY-MM-DD"`
	HeldAt       *string              `json:"held_at,omitempty" jsonschema:"HH:MM"`
	Place        *string              `json:"place,omitempty"`
	SurveyFrom   *string              `json:"survey_from,omitempty" jsonschema:"the first day people fill in sheets, YYYY-MM-DD"`
	SurveyTo     *string              `json:"survey_to,omitempty" jsonschema:"the last day, inclusive"`
	Intro        *string              `json:"intro,omitempty" jsonschema:"printed above the questions, Markdown"`
	Surveyor     *string              `json:"surveyor,omitempty" jsonschema:"who runs the survey and signs the sheets; empty prints a line"`
	Settings     *meetingSettingsIO   `json:"settings,omitempty" jsonschema:"replaces all settings"`
	Questions    *[]meetingQuestionIO `json:"questions,omitempty" jsonschema:"replaces the whole agenda, in order: a question left out is deleted"`
}

type meetingAskIn struct {
	ID   int64  `json:"id"`
	Note string `json:"note,omitempty" jsonschema:"why, for the admin"`
}

type meetingCancelIn struct {
	ID     int64  `json:"id"`
	Reason string `json:"reason" jsonschema:"kept with the voting"`
	Note   string `json:"note,omitempty" jsonschema:"for the admin"`
}

type meetingSheetIn struct {
	ID     int64  `json:"id"`
	Format string `json:"format,omitempty" jsonschema:"png (the default: the pages as pictures, to look at) or pdf (to print)"`
	Sample bool   `json:"sample,omitempty" jsonschema:"png only: filled in for an invented owner"`
	Lang   string `json:"lang,omitempty"`
}

type meetingVotersIn struct {
	ID     int64  `json:"id"`
	Query  string `json:"query,omitempty" jsonschema:"the start of a premise number or a part of a name"`
	Offset int    `json:"offset,omitempty"`
}

type meetingVoterOut struct {
	OwnershipID int64  `json:"ownership_id"`
	House       string `json:"house"`
	Premise     string `json:"premise"`
	Owner       string `json:"owner"`
	Rep         string `json:"representative"`
	Area        int64  `json:"area" jsonschema:"hundredths of m²"`
	Share       string `json:"share"`
	Weight      int64  `json:"weight" jsonschema:"hundredths of m²"`
}

type meetingVotersOut struct {
	Voters []meetingVoterOut `json:"voters" jsonschema:"at most 200; ask again with offset for more"`
	Total  int               `json:"total"`
}

type meetingVoterSheetIn struct {
	ID          int64  `json:"id"`
	OwnershipID int64  `json:"ownership_id" jsonschema:"from meeting_voters"`
	Lang        string `json:"lang,omitempty"`
}

type meetingFileIn struct {
	Name string `json:"name" jsonschema:"the file's name; it is printed on the sheet"`
	Data string `json:"data" jsonschema:"a PDF, JPEG, PNG or WebP, base64"`
}

type meetingFileOut struct {
	ID   int64  `json:"id" jsonschema:"for file_ids of a question; a file no question takes is deleted"`
	Name string `json:"name"`
}

func (t tools) meetingURL(id int64) string {
	return fmt.Sprintf("%s/admin/meetings/%d", t.d.PublicURL, id)
}

func (t tools) meetingOut(v domain.MeetingView) meetingOut {
	s := v.Settings
	out := meetingOut{ID: v.ID, Rev: v.Rev, State: v.State, Title: v.Title, Organisation: v.Organisation, HeldOn: v.HeldOn, HeldAt: v.HeldAt,
		Place: v.Place, SurveyFrom: v.SurveyFrom, SurveyTo: v.SurveyTo, Intro: v.Intro, Surveyor: v.Surveyor,
		Settings: meetingSettingsIO{AnswerFor: s.Answers.For, AnswerAgainst: s.Answers.Against, AnswerAbstain: s.Answers.Abstain,
			Sheet: s.Sheet, Revote: s.Revote, Results: s.Results, Turnout: s.Turnout, HouseIDs: s.HouseIDs, Types: []string{}, FieldIDs: s.FieldIDs,
			Trial: s.Trial, Tell: s.Tell, LabelIDs: s.LabelIDs},
		Questions: []meetingQuestionIO{}, Premises: v.Roll.Premises, Area: v.Roll.Area, Votes: v.Roll.Votes, Weight: v.Roll.Weight,
		Confirmed: v.Roll.Confirmed, Issues: v.Issues, Ready: v.Ready(), WillTell: v.Tell, AdminURL: t.meetingURL(v.ID)}
	for _, x := range s.Types {
		out.Settings.Types = append(out.Settings.Types, string(x))
	}
	for _, q := range v.Questions {
		o := meetingQuestionIO{ID: q.ID, Title: q.Title, Resolution: q.Resolution, Counting: q.Counting, Majority: q.Majority,
			NotOnSheet: !q.OnSheet, Withdrawn: q.Withdrawn}
		for _, f := range q.Files {
			o.FileIDs = append(o.FileIDs, f.ID)
		}
		out.Questions = append(out.Questions, o)
	}
	return out
}

// apply puts what the agent sent over the draft.
func (in meetingSaveIn) apply(m *domain.Meeting) {
	m.Rev = in.Rev
	for _, x := range []struct {
		to   *string
		from *string
	}{{&m.Title, in.Title}, {&m.Organisation, in.Organisation}, {&m.HeldOn, in.HeldOn}, {&m.HeldAt, in.HeldAt}, {&m.Place, in.Place},
		{&m.SurveyFrom, in.SurveyFrom}, {&m.SurveyTo, in.SurveyTo}, {&m.Intro, in.Intro}, {&m.Surveyor, in.Surveyor}} {
		if x.from != nil {
			*x.to = *x.from
		}
	}
	if s := in.Settings; s != nil {
		m.Settings = domain.MeetingSettings{Answers: domain.MeetingAnswers{For: s.AnswerFor, Against: s.AnswerAgainst, Abstain: s.AnswerAbstain},
			Sheet: s.Sheet, Revote: s.Revote, Results: s.Results, Turnout: s.Turnout, HouseIDs: s.HouseIDs, FieldIDs: s.FieldIDs,
			Trial: s.Trial, Tell: s.Tell, LabelIDs: s.LabelIDs}
		for _, x := range s.Types {
			m.Settings.Types = append(m.Settings.Types, domain.PremiseType(x))
		}
	}
	if in.Questions == nil {
		return
	}
	m.Questions = nil
	for _, q := range *in.Questions {
		x := domain.MeetingQuestion{ID: q.ID, Title: q.Title, Resolution: q.Resolution, Counting: q.Counting, Majority: q.Majority,
			OnSheet: !q.NotOnSheet, Withdrawn: q.Withdrawn}
		if x.Counting == "" {
			x.Counting = domain.CountByArea
		}
		if x.Majority == 0 {
			x.Majority = domain.MinMajority
		}
		for _, id := range q.FileIDs {
			x.Files = append(x.Files, domain.StoredFile{ID: id})
		}
		m.Questions = append(m.Questions, x)
	}
}

func sheetError(err error) error {
	if errors.Is(err, domain.ErrReportBusy) {
		return plainError("report_busy: the server draws one document at a time and is busy; wait a minute and try again")
	}
	return err
}

func pdfResult(name string, b []byte) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("%s, %d bytes", name, len(b))},
		&mcp.EmbeddedResource{Resource: &mcp.ResourceContents{URI: "homelander://meeting/" + name, MIMEType: "application/pdf", Blob: b}}}}
}

func (t tools) addMeetings(s *mcp.Server) {
	t.addMeetingVotes(s)
	d := t.d.Meetings
	ask := func(ctx context.Context, kind string, p domain.MeetingProposal, note string, a domain.Actor) (proposalRef, error) {
		if t.d.Proposals == nil {
			return proposalRef{}, domain.ErrForbidden
		}
		return t.propose(ctx, kind, domain.MeetingTarget(p.ID), p, note, a)
	}
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_list", Description: "List the general meetings of co-owners and their votings " +
		"(the Meetings module): title, state, dates and how many questions. For a quick question to residents use a poll instead: " +
		"a meeting is the formal vote by the area people own, on signed sheets."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (meetingListOut, error) {
			ms, err := d.List(ctx)
			if err != nil {
				return meetingListOut{}, err
			}
			out := meetingListOut{Meetings: []meetingRowOut{}}
			for _, m := range ms {
				out.Meetings = append(out.Meetings, meetingRowOut{ID: m.ID, Title: m.Title, State: m.State, HeldOn: m.HeldOn,
					SurveyFrom: m.SurveyFrom, SurveyTo: m.SurveyTo, Questions: len(m.Questions), AdminURL: t.meetingURL(m.ID)})
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_get", Description: "Get a meeting: its texts, agenda, settings, how many premises " +
		"and votes take part, and issues: what is left to do before the voting can start."},
		handler(t, func(ctx context.Context, _ domain.Actor, in meetingIDIn) (meetingOut, error) {
			v, err := d.View(ctx, in.ID)
			if err != nil {
				return meetingOut{}, err
			}
			return t.meetingOut(v), nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_create", Description: "Create a draft of a general meeting, empty or a copy of an " +
		"earlier one. Fill it in with meeting_save. Nobody but admins sees a draft."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingCreateIn) (meetingOut, error) {
			v, err := d.Create(ctx, in.Title, in.From, a)
			if err != nil {
				return meetingOut{}, err
			}
			return t.meetingOut(v), nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_save", Description: "Change a meeting's draft. Send only what changes; questions and " +
		"settings are replaced as a whole, so take them from meeting_get and keep the questions' ids. The wording of the agenda is " +
		"the community's legal text: write what the admin gave you, don't invent sums, dates or decisions, and leave no template " +
		"marks such as ${name}. Then look at the sheet with meeting_sheet."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingSaveIn) (meetingOut, error) {
			v, err := d.View(ctx, in.ID)
			if err != nil {
				return meetingOut{}, err
			}
			m := v.Meeting
			in.apply(&m)
			if v, err = d.Save(ctx, m, a); err != nil {
				return meetingOut{}, err
			}
			return t.meetingOut(v), nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_file_upload", Description: "Upload an attachment for a question of a draft (an estimate, " +
		"a report). Put the id it returns into the question's file_ids with meeting_save."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingFileIn) (meetingFileOut, error) {
			b, err := base64.StdEncoding.DecodeString(in.Data)
			if err != nil {
				return meetingFileOut{}, inputError("data: not base64")
			}
			f, err := d.Upload(ctx, domain.UploadFile{Name: in.Name, Data: b}, a)
			if err != nil {
				return meetingFileOut{}, err
			}
			return meetingFileOut{ID: f.ID, Name: f.FileName}, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_start", Description: "Ask an admin to start the voting: a proposal, give them the " +
		"admin_url. From then on the agenda, the settings and the list of owners with the weight of their votes can't change. " +
		"Refused while meeting_get shows an issue that blocks."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingAskIn) (proposalRef, error) {
			v, err := d.View(ctx, in.ID)
			if err != nil {
				return proposalRef{}, err
			}
			return ask(ctx, domain.ProposalMeetingStart, domain.MeetingProposal{ID: in.ID, Rev: v.Rev}, in.Note, a)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_cancel", Description: "Ask an admin to cancel a voting that started: a proposal. It " +
		"can't be opened again; a copy (meeting_create with from) can."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingCancelIn) (proposalRef, error) {
			if in.Reason == "" {
				return proposalRef{}, inputError("reason: say why, it is kept with the voting")
			}
			return ask(ctx, domain.ProposalMeetingCancel, domain.MeetingProposal{ID: in.ID, Reason: in.Reason}, in.Note, a)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_delete", Description: "Ask an admin to delete a draft with its files: a proposal."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingAskIn) (proposalRef, error) {
			return ask(ctx, domain.ProposalMeetingDelete, domain.MeetingProposal{ID: in.ID}, in.Note, a)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_sheet", Description: "Draw the voting sheet people fill in by hand, with the owner's " +
		"part blank: pictures of its pages to check how it looks, or the PDF to print. A draft's sheet is marked as one."},
		func(ctx context.Context, req *mcp.CallToolRequest, in meetingSheetIn) (*mcp.CallToolResult, any, error) {
			a, err := actor(req)
			if err != nil {
				return nil, nil, err
			}
			switch in.Format {
			case "pdf":
				b, err := d.SheetPDF(ctx, in.ID, 0, in.Lang, a)
				if err != nil {
					return nil, nil, t.toolError(sheetError(err))
				}
				return pdfResult(fmt.Sprintf("voting-sheet-%d.pdf", in.ID), b), nil, nil
			case "", "png":
				pics, err := d.SheetPreview(ctx, in.ID, in.Sample, in.Lang)
				if err != nil {
					return nil, nil, t.toolError(sheetError(err))
				}
				out := &mcp.CallToolResult{}
				for _, p := range pics {
					out.Content = append(out.Content, &mcp.ImageContent{Data: p, MIMEType: "image/png"})
				}
				return out, nil, nil
			}
			return nil, nil, inputError("format: png or pdf")
		})
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_voters", Description: "List who votes: the confirmed owners' shares of the premises with " +
		"the weight of each vote. Owners' names: personal data, for the admin only."},
		handler(t, func(ctx context.Context, _ domain.Actor, in meetingVotersIn) (meetingVotersOut, error) {
			vs, n, err := d.Voters(ctx, in.ID, in.Query, 200, in.Offset)
			if err != nil {
				return meetingVotersOut{}, err
			}
			out := meetingVotersOut{Voters: []meetingVoterOut{}, Total: n}
			for _, v := range vs {
				out.Voters = append(out.Voters, meetingVoterOut{OwnershipID: v.OwnershipID, House: v.House, Premise: v.Number, Owner: v.OwnerName,
					Rep: v.RepName, Area: v.Area, Share: v.Share.String(), Weight: domain.VotersWeight([]domain.MeetingVoter{v})})
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_voter_sheet", Description: "Get the PDF of one owner's sheet with their name, premise and " +
		"weight filled in, to print and sign. Personal data; each one is written to the audit log."},
		func(ctx context.Context, req *mcp.CallToolRequest, in meetingVoterSheetIn) (*mcp.CallToolResult, any, error) {
			a, err := actor(req)
			if err != nil {
				return nil, nil, err
			}
			if in.OwnershipID <= 0 {
				return nil, nil, inputError("ownership_id: take it from meeting_voters")
			}
			b, err := d.SheetPDF(ctx, in.ID, in.OwnershipID, in.Lang, a)
			if err != nil {
				return nil, nil, t.toolError(sheetError(err))
			}
			return pdfResult(fmt.Sprintf("voting-sheet-%d-%d.pdf", in.ID, in.OwnershipID), b), nil, nil
		})
}
