package mcpserver

import (
	"context"
	"encoding/base64"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Votes of a general meeting through MCP (#109): the count and which premises took part, and, with the personal scope,
// who voted how and entering paper sheets.

type meetingResultsOut struct {
	State       string                  `json:"state"`
	Questions   []meetingQuestionResult `json:"questions"`
	Turnout     domain.MeetingTurnout   `json:"turnout" jsonschema:"areas in hundredths of m²; full and part: premises whose whole area, or only a part of it, voted"`
	OwnersTotal int64                   `json:"owners_total" jsonschema:"how many co-owners there are; 0: not known"`
	Reminders   meetingReminders        `json:"reminders"`
	NeedOwners  bool                    `json:"need_owners" jsonschema:"a question is measured against owners_total: set it with meeting_owners_total when it is 0"`
}

type meetingReminders struct {
	People     int    `json:"people" jsonschema:"how many may vote in the cabinet and have not"`
	InvitedAt  string `json:"invited_at" jsonschema:"when the bot invited the voters; empty: not yet"`
	RemindedAt string `json:"reminded_at"`
}

type meetingRemindOut struct {
	People int `json:"people" jsonschema:"to how many the bot writes"`
}

func timeText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

type meetingQuestionResult struct {
	Title string `json:"title"`
	domain.QuestionResult
}

type meetingTurnoutIn struct {
	ID     int64  `json:"id"`
	Query  string `json:"query,omitempty" jsonschema:"the start of a premise number"`
	State  string `json:"state,omitempty" jsonschema:"full, part or none; empty: all"`
	Offset int    `json:"offset,omitempty"`
}

type meetingTurnoutRow struct {
	House   string `json:"house"`
	Premise string `json:"premise"`
	Area    int64  `json:"area" jsonschema:"hundredths of m²"`
	Voted   int64  `json:"voted" jsonschema:"the area that voted, hundredths of m²"`
	State   string `json:"state"`
}

type meetingTurnoutOut struct {
	Premises []meetingTurnoutRow `json:"premises" jsonschema:"at most 200; ask again with offset for more"`
	Total    int                 `json:"total"`
}

type meetingFindIn struct {
	ID    int64  `json:"id"`
	Query string `json:"query" jsonschema:"the start of a premise number or a part of a name"`
}

type meetingFoundVoter struct {
	OwnershipID int64  `json:"ownership_id" jsonschema:"0: not in the list of voters, entered by hand before"`
	Name        string `json:"name"`
	Rep         string `json:"representative"`
	Share       string `json:"share"`
	Weight      int64  `json:"weight" jsonschema:"hundredths of m²"`
	Voted       string `json:"voted" jsonschema:"sheet, meeting or empty"`
	SheetDone   bool   `json:"sheet_done" jsonschema:"already answered the sheet's questions"`
}

type meetingFoundPremise struct {
	PremiseID int64               `json:"premise_id"`
	House     string              `json:"house"`
	Premise   string              `json:"premise"`
	Area      int64               `json:"area" jsonschema:"hundredths of m²"`
	Free      string              `json:"free" jsonschema:"the part of the premise nobody voted with yet"`
	Voters    []meetingFoundVoter `json:"voters"`
}

type meetingFindOut struct {
	Premises []meetingFoundPremise `json:"premises" jsonschema:"at most 20"`
}

type meetingBallotsIn struct {
	ID     int64  `json:"id"`
	Query  string `json:"query,omitempty" jsonschema:"the start of a premise number or a part of a name"`
	State  string `json:"state,omitempty" jsonschema:"counted, no_scan (a counted paper sheet without a scan), electronic (signed in the cabinet), invalid or annulled; empty: all"`
	Offset int    `json:"offset,omitempty"`
}

type meetingBallotShare struct {
	OwnershipID int64  `json:"ownership_id,omitempty" jsonschema:"from meeting_find_voters; leave the other fields out with it"`
	PremiseID   int64  `json:"premise_id,omitempty" jsonschema:"for an owner who is not in the list of voters"`
	Owner       string `json:"owner,omitempty" jsonschema:"that owner's full name"`
	Share       string `json:"share,omitempty" jsonschema:"that owner's share: 1/2, or 1 for the whole premise"`
	Premise     string `json:"premise,omitempty" jsonschema:"in answers only: the number"`
}

type meetingBallotOut struct {
	ID          int64                `json:"id"`
	Way         string               `json:"way"`
	Electronic  bool                 `json:"electronic" jsonschema:"signed in the cabinet with an e-signature, not on paper"`
	SignedOn    string               `json:"signed_on"`
	Signer      string               `json:"signer"`
	Document    string               `json:"document"`
	Shares      []meetingBallotShare `json:"shares"`
	Weight      int64                `json:"weight" jsonschema:"hundredths of m²"`
	Answers     map[string]string    `json:"answers" jsonschema:"question number → for, against or abstain"`
	Invalid     string               `json:"invalid" jsonschema:"why it is not counted; empty: counted"`
	Note        string               `json:"note"`
	Scans       int                  `json:"scans"`
	Annulled    bool                 `json:"annulled"`
	AnnulReason string               `json:"annul_reason"`
	Countersign string               `json:"countersign" jsonschema:"the surveyor's signature under an electronic sheet: valid, checking, confirm, rejected; empty: none"`
}

type meetingBallotsOut struct {
	Ballots []meetingBallotOut `json:"ballots" jsonschema:"the last entered first, at most 200"`
	Total   int                `json:"total"`
}

type meetingBallotAddIn struct {
	ID       int64                `json:"id"`
	Way      string               `json:"way" jsonschema:"sheet (a signed paper sheet) or meeting (they voted at the meeting itself)"`
	SignedOn string               `json:"signed_on,omitempty" jsonschema:"the date written on the sheet, YYYY-MM-DD, within the survey"`
	Shares   []meetingBallotShare `json:"shares" jsonschema:"what one person votes with: one premise, or all of theirs when the voting has one sheet per owner"`
	Signer   string               `json:"signer,omitempty" jsonschema:"the representative, when they signed instead of the owner"`
	Document string               `json:"document,omitempty" jsonschema:"for an owner who is not in the list: the document the admin checked, such as a register extract with its number"`
	Answers  map[string]string    `json:"answers,omitempty" jsonschema:"question number → for, against or abstain; a sheet needs every question on it"`
	Invalid  string               `json:"invalid,omitempty" jsonschema:"keep the sheet without counting it: incomplete, words (other words than the sheet asks for), no_signature, not_owner, late or other (say what in note)"`
	Note     string               `json:"note,omitempty"`
	FileIDs  []int64              `json:"file_ids,omitempty" jsonschema:"scans from meeting_scan_upload"`
	Replace  bool                 `json:"replace,omitempty" jsonschema:"annul this person's earlier sheet; only where the voting's settings allow changing a vote"`
}

type meetingBallotIn struct {
	ID       int64 `json:"id"`
	BallotID int64 `json:"ballot_id" jsonschema:"from meeting_ballots"`
}

type meetingBallotAnnulIn struct {
	meetingBallotIn
	Reason string `json:"reason" jsonschema:"kept with the vote"`
}

type meetingBallotScansIn struct {
	meetingBallotIn
	FileIDs []int64 `json:"file_ids" jsonschema:"from meeting_scan_upload"`
}

type meetingOwnersIn struct {
	ID     int64 `json:"id"`
	Owners int64 `json:"owners" jsonschema:"how many co-owners there are, from the admin; 0 clears it"`
}

type meetingDoneOut struct {
	OK bool `json:"ok"`
}

func fileRefs(ids []int64) []domain.StoredFile {
	var out []domain.StoredFile
	for _, id := range ids {
		out = append(out, domain.StoredFile{ID: id})
	}
	return out
}

func ballotOut(b domain.MeetingBallot, numbers map[int64]int) meetingBallotOut {
	out := meetingBallotOut{ID: b.ID, Way: b.Way, Electronic: b.SignDocID != 0, SignedOn: b.SignedOn, Signer: b.Signer, Document: b.Document, Shares: []meetingBallotShare{},
		Weight: b.Weight(), Answers: map[string]string{}, Invalid: b.Invalid, Note: b.Note, Scans: len(b.Files), Annulled: b.AnnulledAt != nil,
		AnnulReason: b.AnnulReason, Countersign: b.Countersign}
	for _, s := range b.Shares {
		out.Shares = append(out.Shares, meetingBallotShare{OwnershipID: s.OwnershipID, PremiseID: s.PremiseID, Owner: s.OwnerName,
			Share: s.Share.String(), Premise: s.Number})
	}
	for q, a := range b.Answers {
		out.Answers[strconv.Itoa(numbers[q])] = a
	}
	return out
}

func questionNumbers(m domain.Meeting) map[int64]int {
	out := map[int64]int{}
	for i, q := range m.Questions {
		out[q.ID] = i + 1
	}
	return out
}

func (in meetingBallotAddIn) input(m domain.Meeting) (domain.BallotInput, error) {
	x := domain.BallotInput{Way: in.Way, SignedOn: in.SignedOn, Signer: in.Signer, Document: in.Document, Answers: map[int64]string{},
		Invalid: in.Invalid, Note: in.Note, Files: fileRefs(in.FileIDs), Replace: in.Replace}
	for _, s := range in.Shares {
		sh, ok := domain.ParseShare(s.Share)
		if s.OwnershipID == 0 && !ok {
			return x, inputError("shares: write the share as 1/2, or 1 for the whole premise")
		}
		x.Shares = append(x.Shares, domain.BallotShare{OwnershipID: s.OwnershipID, PremiseID: s.PremiseID, OwnerName: s.Owner, Share: sh})
	}
	for n, a := range in.Answers {
		i, err := strconv.Atoi(n)
		if err != nil || i < 1 || i > len(m.Questions) {
			return x, inputError("answers: %q is not a question's number", n)
		}
		x.Answers[m.Questions[i-1].ID] = a
	}
	return x, nil
}

func (t tools) addMeetingVotes(s *mcp.Server) {
	t.addMeetingSends(s)
	t.addMeetingProtocol(s)
	d := t.d.Meetings
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_results", Description: "Count a voting that started: votes for and against each " +
		"question, what they are measured against (area: hundredths of m² of all premises; owners: all co-owners; present: those who " +
		"voted at the meeting), how many votes \"for\" are missing and the verdict, and the turnout. The count is final only when " +
		"state is closed."},
		handler(t, func(ctx context.Context, _ domain.Actor, in meetingIDIn) (meetingResultsOut, error) {
			v, err := d.View(ctx, in.ID)
			if err != nil {
				return meetingResultsOut{}, err
			}
			r, err := d.Results(ctx, in.ID)
			if err != nil {
				return meetingResultsOut{}, err
			}
			rem, err := d.Reminders(ctx, in.ID)
			if err != nil {
				return meetingResultsOut{}, err
			}
			out := meetingResultsOut{State: v.State, Reminders: meetingReminders{rem.People, timeText(rem.InvitedAt), timeText(rem.RemindedAt)}, Questions: []meetingQuestionResult{}, Turnout: r.Turnout, OwnersTotal: r.OwnersTotal, NeedOwners: r.NeedOwners}
			for _, q := range r.Questions {
				out.Questions = append(out.Questions, meetingQuestionResult{Title: v.Questions[q.Number-1].Title, QuestionResult: q})
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_turnout", Description: "List which premises took part in a voting, fully or with a part " +
		"of their area. It never says how they voted."},
		handler(t, func(ctx context.Context, _ domain.Actor, in meetingTurnoutIn) (meetingTurnoutOut, error) {
			ps, n, err := d.Turnout(ctx, in.ID, in.Query, in.State, 200, in.Offset)
			if err != nil {
				return meetingTurnoutOut{}, err
			}
			out := meetingTurnoutOut{Premises: []meetingTurnoutRow{}, Total: n}
			for _, p := range ps {
				out.Premises = append(out.Premises, meetingTurnoutRow{House: p.House, Premise: p.Number, Area: p.Area, Voted: p.Voted, State: p.State})
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_owners_total", Description: "Say how many co-owners there are, for the questions counted " +
		"one owner, one vote. Only the number the admin gave you."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingOwnersIn) (meetingDoneOut, error) {
			_, err := d.SetOwnersTotal(ctx, in.ID, in.Owners, a)
			return meetingDoneOut{err == nil}, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_remind", Description: "Have the bot remind, in private, the people who may vote in the " +
		"cabinet and have not. Only when the admin asks; once a day at most. The bot also invites them itself when the survey begins " +
		"and reminds them two days before its last day."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingIDIn) (meetingRemindOut, error) {
			n, err := d.Remind(ctx, in.ID, a)
			return meetingRemindOut{n}, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_close", Description: "Ask an admin to close a voting: a proposal. The count is then " +
		"final and no vote can be entered."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingAskIn) (proposalRef, error) {
			if t.d.Proposals == nil {
				return proposalRef{}, domain.ErrForbidden
			}
			return t.propose(ctx, domain.ProposalMeetingClose, domain.MeetingTarget(in.ID), domain.MeetingProposal{ID: in.ID}, in.Note, a)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_find_voters", Description: "Find who a paper sheet belongs to: the premises by number or " +
		"name, their owners in the list of voters and whether they voted. Owners' names: personal data, for the admin only."},
		handler(t, func(ctx context.Context, _ domain.Actor, in meetingFindIn) (meetingFindOut, error) {
			ps, err := d.FindVoters(ctx, in.ID, in.Query)
			if err != nil {
				return meetingFindOut{}, err
			}
			out := meetingFindOut{Premises: []meetingFoundPremise{}}
			for _, p := range ps {
				x := meetingFoundPremise{PremiseID: p.ID, House: p.House, Premise: p.Number, Area: p.Area, Free: p.Free, Voters: []meetingFoundVoter{}}
				for _, v := range p.Voters {
					x.Voters = append(x.Voters, meetingFoundVoter{OwnershipID: v.OwnershipID, Name: v.Name, Rep: v.RepName, Share: v.Share.String(),
						Weight: v.Weight, Voted: v.Voted, SheetDone: v.SheetDone})
				}
				out.Premises = append(out.Premises, x)
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_ballots", Description: "List the votes entered: who voted, how, and the sheets that are " +
		"not counted. How a person voted is secret: only for the admin who asked."},
		handler(t, func(ctx context.Context, _ domain.Actor, in meetingBallotsIn) (meetingBallotsOut, error) {
			v, err := d.View(ctx, in.ID)
			if err != nil {
				return meetingBallotsOut{}, err
			}
			bs, n, err := d.Ballots(ctx, in.ID, domain.BallotFilter{Q: in.Query, State: in.State, Offset: in.Offset})
			if err != nil {
				return meetingBallotsOut{}, err
			}
			out, numbers := meetingBallotsOut{Ballots: []meetingBallotOut{}, Total: n}, questionNumbers(v.Meeting)
			for _, b := range bs {
				out.Ballots = append(out.Ballots, ballotOut(b, numbers))
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_scan_upload", Description: "Upload a scan of a signed sheet for meeting_ballot_add or meeting_ballot_scans."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingFileIn) (meetingFileOut, error) {
			b, err := base64.StdEncoding.DecodeString(in.Data)
			if err != nil {
				return meetingFileOut{}, inputError("data: not base64")
			}
			f, err := d.UploadScan(ctx, domain.UploadFile{Name: in.Name, Data: b}, a)
			if err != nil {
				return meetingFileOut{}, err
			}
			return meetingFileOut{ID: f.ID, Name: f.FileName}, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_ballot_add", Description: "Enter one person's vote from a signed paper sheet or from the " +
		"meeting itself. Copy exactly what is written; never guess an answer you can't read, ask the admin. A sheet with a missing " +
		"answer or other words is entered with invalid. Find the voter with meeting_find_voters first. A mistake is undone with " +
		"meeting_ballot_annul."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingBallotAddIn) (meetingBallotOut, error) {
			v, err := d.View(ctx, in.ID)
			if err != nil {
				return meetingBallotOut{}, err
			}
			x, err := in.input(v.Meeting)
			if err != nil {
				return meetingBallotOut{}, err
			}
			b, err := d.AddBallot(ctx, in.ID, x, a)
			if err != nil {
				return meetingBallotOut{}, err
			}
			return ballotOut(b, questionNumbers(v.Meeting)), nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_ballot_scans", Description: "Add scans to a vote entered without them."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingBallotScansIn) (meetingDoneOut, error) {
			err := d.AddScans(ctx, in.ID, in.BallotID, fileRefs(in.FileIDs), a)
			return meetingDoneOut{err == nil}, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_ballot_annul", Description: "Take a vote entered by mistake out of the count. It stays in the " +
		"list with the reason; enter the right one again."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingBallotAnnulIn) (meetingDoneOut, error) {
			err := d.AnnulBallot(ctx, in.ID, in.BallotID, in.Reason, a)
			return meetingDoneOut{err == nil}, err
		}))
}
