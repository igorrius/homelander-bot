package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The protocol of a general meeting through MCP (#109). Signatures need a person's key, so they stay in the panel.

type meetingProtocolIn struct {
	ID     int64  `json:"id"`
	Format string `json:"format,omitempty" jsonschema:"json (what the board wrote, default) or pdf (the whole protocol with the count)"`
	Lang   string `json:"lang,omitempty" jsonschema:"the PDF's language; empty: the community's"`
}

type meetingProtocolText struct {
	Number    string `json:"number"`
	Date      string `json:"date" jsonschema:"YYYY-MM-DD; empty prints a line to write on"`
	Chair     string `json:"chair" jsonschema:"who chaired the meeting; empty prints a line"`
	Secretary string `json:"secretary" jsonschema:"who kept the protocol; empty prints a line"`
	Course    string `json:"course" jsonschema:"Markdown: how the meeting went, who spoke and what was said"`
}

type meetingProtocolSaveIn struct {
	ID        int64   `json:"id"`
	Number    *string `json:"number,omitempty"`
	Date      *string `json:"date,omitempty" jsonschema:"YYYY-MM-DD"`
	Chair     *string `json:"chair,omitempty"`
	Secretary *string `json:"secretary,omitempty"`
	Course    *string `json:"course,omitempty" jsonschema:"Markdown: how the meeting went"`
}

type meetingVoteListIn struct {
	ID   int64  `json:"id"`
	Lang string `json:"lang,omitempty" jsonschema:"empty: the community's"`
}

func protocolText(p domain.MeetingProtocol) meetingProtocolText {
	return meetingProtocolText{Number: p.Number, Date: p.Date, Chair: p.Chair, Secretary: p.Secretary, Course: p.Course}
}

func (t tools) addMeetingProtocol(s *mcp.Server) {
	d := t.d.Meetings
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_protocol_get", Description: "Read the protocol of a voting that started: what the board " +
		"wrote in it, or the whole PDF with the agenda, the count of each question and lines to sign on. It is marked as a draft " +
		"until the voting is closed. It does not say how anyone voted."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in meetingProtocolIn) (*mcp.CallToolResult, any, error) {
			switch in.Format {
			case "", "json":
				v, err := d.View(ctx, in.ID)
				if err != nil {
					return nil, nil, t.toolError(err)
				}
				b, err := json.Marshal(protocolText(v.Protocol))
				if err != nil {
					return nil, nil, err
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
			case "pdf":
				b, err := d.ProtocolPDF(ctx, in.ID, in.Lang)
				if err != nil {
					return nil, nil, t.toolError(sheetError(err))
				}
				return pdfResult(fmt.Sprintf("protocol-%d.pdf", in.ID), b), nil, nil
			}
			return nil, nil, inputError("format: json or pdf")
		})
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_protocol_save", Description: "Write in the protocol of a voting that started what only the " +
		"board knows: its number and date, the chair, the secretary and how the meeting went. Fields left out stay as they are. " +
		"Only what the admin told you: never make up what was said. The votes are counted by the system."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingProtocolSaveIn) (meetingProtocolText, error) {
			v, err := d.View(ctx, in.ID)
			if err != nil {
				return meetingProtocolText{}, err
			}
			p := v.Protocol
			for to, from := range map[*string]*string{&p.Number: in.Number, &p.Date: in.Date, &p.Chair: in.Chair, &p.Secretary: in.Secretary, &p.Course: in.Course} {
				if from != nil {
					*to = *from
				}
			}
			p, err = d.SaveProtocol(ctx, in.ID, p, a)
			return protocolText(p), err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_vote_list", Description: "Get the PDF with the list of who voted and how, which goes with the " +
		"protocol. How a person voted is secret: only for the admin who asked; each one is written to the audit log."},
		func(ctx context.Context, req *mcp.CallToolRequest, in meetingVoteListIn) (*mcp.CallToolResult, any, error) {
			a, err := actor(req)
			if err != nil {
				return nil, nil, err
			}
			b, err := d.VoteListPDF(ctx, in.ID, in.Lang, a)
			if err != nil {
				return nil, nil, t.toolError(sheetError(err))
			}
			return pdfResult(fmt.Sprintf("protocol-%d-votes.pdf", in.ID), b), nil, nil
		})
}
