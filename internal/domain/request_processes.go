package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// Stored processes (spec 2026-12-15 §6.4, stage 2). A process has a draft, which its editors save as often as they
// like, valid or not, and published versions, numbered from 1, which never change. A request keeps the version it
// started on until it closes; publishing may move the open ones to the new version with a node mapping, in one
// audited transaction. Rolling back is publishing an older version again. Basic is built in: until someone edits it
// its version 1 is BasicProcess and it has no row.

// ProcessRow is a stored process: its draft and the number of its latest published version (0: none yet).
type ProcessRow struct {
	Key       string
	Name      map[string]string
	Draft     *Process
	Published int
	UpdatedAt time.Time
	UpdatedBy *int64
}

// ProcessVersionInfo is one published version.
type ProcessVersionInfo struct {
	Version     int
	PublishedAt time.Time
	PublishedBy *int64
}

// ProcessStateCount counts the open requests of a process standing on a node of a version.
type ProcessStateCount struct {
	Version int
	State   string
	Count   int
}

// ProcessInfo is a process as its editors see it.
type ProcessInfo struct {
	Key  string
	Name map[string]string
	// Published is the latest published version (nil: never published); Draft is the draft when it differs.
	Published *Process
	Draft     *Process
	Versions  []ProcessVersionInfo
	// Categories are the ids of the categories that run on it; Open counts its open requests by version and node.
	Categories []int64
	Open       []ProcessStateCount
	UpdatedAt  time.Time
	BuiltIn    bool
}

// ProcessPublishPreview says what publishing the draft would do: its problems, and where the open requests of
// earlier versions stand (Missing: the node is gone in the draft, so moving them needs a mapping).
type ProcessPublishPreview struct {
	Key      string            `json:"key"`
	Version  int               `json:"version"`
	Problems []ProcessProblem  `json:"problems"`
	Open     []ProcessOpenNode `json:"open"`
}

// ProcessOpenNode is a node with open requests on an older version.
type ProcessOpenNode struct {
	Version int    `json:"version"`
	State   string `json:"state"`
	Count   int    `json:"count"`
	Missing bool   `json:"missing"`
}

// ProcessPublishInput is how a publish treats the open requests: Migrate moves every open request of earlier versions
// to the new one; a node the new version lacks goes where Mapping says.
type ProcessPublishInput struct {
	Migrate bool              `json:"migrate"`
	Mapping map[string]string `json:"mapping,omitempty"`
}

// Audit actions of processes.
const (
	ActRequestProcessDraft     = "requests.process_draft_saved"
	ActRequestProcessPublished = "requests.process_published"
	ActRequestProcessDeleted   = "requests.process_deleted"
	ActRequestProcessDiscarded = "requests.process_draft_discarded"
)

// ProposalRequestsProcessPublish is an agent's ask to publish a process's draft.
const ProposalRequestsProcessPublish = "requests.process_publish"

// process returns a published version of a process; version 0 is the latest.
func (s *RequestService) process(ctx context.Context, key string, version int) (Process, error) {
	row, err := s.R.Requests.ProcessRow(ctx, key)
	switch {
	case errors.Is(err, ErrNotFound) && key == BasicProcess.ID && version <= 1:
		return BasicProcess, nil
	case err != nil:
		return Process{}, err
	}
	if version == 0 {
		version = row.Published
	}
	if version == 0 {
		return Process{}, ErrNotFound
	}
	p, err := s.R.Requests.ProcessVersion(ctx, key, version)
	if err != nil {
		return Process{}, err
	}
	p.ID, p.Version = key, version
	if len(p.Name) == 0 {
		p.Name = row.Name
	}
	return p, nil
}

// procOf returns the process version a request runs on; a missing one (never expected) is an empty graph, so the
// request shows its state's id and offers no steps.
func (s *RequestService) procOf(ctx context.Context, r Request) Process {
	p, err := s.process(ctx, r.Process, max(r.ProcessVersion, 1))
	if err != nil {
		return Process{ID: r.Process, Version: r.ProcessVersion}
	}
	return p
}

// processRefs checks the roles a graph names against the community's.
func (s *RequestService) processRefs(ctx context.Context) ProcessRefs {
	return ProcessRefs{Role: func(key string) bool {
		r, err := s.R.Roles.GetByKey(ctx, key)
		return err == nil && !r.Automatic()
	}}
}

// ProcessGraphs returns every published version of every process: the board and the request pages draw states with
// them.
func (s *RequestService) ProcessGraphs(ctx context.Context) ([]Process, error) {
	rows, err := s.R.Requests.ProcessRows(ctx)
	if err != nil {
		return nil, err
	}
	out := []Process{}
	basic := false
	for _, row := range rows {
		basic = basic || row.Key == BasicProcess.ID
		for v := 1; v <= row.Published; v++ {
			p, err := s.process(ctx, row.Key, v)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		}
	}
	if !basic {
		out = append([]Process{BasicProcess}, out...)
	}
	return out, nil
}

// StartStates are the start nodes of every published version: a dispatcher's "nobody took it yet".
func (s *RequestService) startStates(ctx context.Context) ([]string, error) {
	ps, err := s.ProcessGraphs(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, p := range ps {
		if st := p.Start(); st != "" && !slices.Contains(out, st) {
			out = append(out, st)
		}
	}
	return out, nil
}

// Processes lists the processes for their editors: Basic first, then by key.
func (s *RequestService) Processes(ctx context.Context) ([]ProcessInfo, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return nil, err
	}
	rows, err := s.R.Requests.ProcessRows(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(rows, func(r ProcessRow) bool { return r.Key == BasicProcess.ID }) {
		rows = append(rows, ProcessRow{Key: BasicProcess.ID, Name: BasicProcess.Name, Published: 1})
	}
	slices.SortFunc(rows, func(a, b ProcessRow) int {
		if (a.Key == BasicProcess.ID) != (b.Key == BasicProcess.ID) {
			if a.Key == BasicProcess.ID {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Key, b.Key)
	})
	cats, err := s.R.Requests.Categories(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make([]ProcessInfo, 0, len(rows))
	for _, row := range rows {
		info, err := s.processInfo(ctx, row, cats)
		if err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, nil
}

// Process returns one process for its editors.
func (s *RequestService) Process(ctx context.Context, key string) (ProcessInfo, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return ProcessInfo{}, err
	}
	row, err := s.processRow(ctx, key)
	if err != nil {
		return ProcessInfo{}, err
	}
	cats, err := s.R.Requests.Categories(ctx, true)
	if err != nil {
		return ProcessInfo{}, err
	}
	return s.processInfo(ctx, row, cats)
}

// processRow returns a process's row; Basic without one is its built-in version 1.
func (s *RequestService) processRow(ctx context.Context, key string) (ProcessRow, error) {
	row, err := s.R.Requests.ProcessRow(ctx, key)
	if errors.Is(err, ErrNotFound) && key == BasicProcess.ID {
		return ProcessRow{Key: BasicProcess.ID, Name: BasicProcess.Name, Published: 1}, nil
	}
	return row, err
}

func (s *RequestService) processInfo(ctx context.Context, row ProcessRow, cats []RequestCategory) (ProcessInfo, error) {
	info := ProcessInfo{Key: row.Key, Name: row.Name, Draft: row.Draft, UpdatedAt: row.UpdatedAt, BuiltIn: row.Key == BasicProcess.ID,
		Categories: []int64{}, Versions: []ProcessVersionInfo{}, Open: []ProcessStateCount{}}
	if row.Published > 0 {
		p, err := s.process(ctx, row.Key, row.Published)
		if err != nil {
			return info, err
		}
		info.Published = &p
	}
	vs, err := s.R.Requests.ProcessVersions(ctx, row.Key)
	if err != nil {
		return info, err
	}
	if len(vs) == 0 && row.Published == 1 && row.Key == BasicProcess.ID {
		vs = []ProcessVersionInfo{{Version: 1}}
	}
	info.Versions = vs
	for _, c := range cats {
		if c.Process == row.Key {
			info.Categories = append(info.Categories, c.ID)
		}
	}
	if info.Open, err = s.R.Requests.OpenStates(ctx, row.Key); err != nil {
		return info, err
	}
	return info, nil
}

// ensureProcessRow gives Basic its row (and its built-in graph as version 1) the first time someone edits it.
func (s *RequestService) ensureProcessRow(ctx context.Context, key string, by *int64) (ProcessRow, error) {
	row, err := s.R.Requests.ProcessRow(ctx, key)
	if !errors.Is(err, ErrNotFound) || key != BasicProcess.ID {
		return row, err
	}
	row = ProcessRow{Key: key, Name: BasicProcess.Name, Published: 1, UpdatedAt: s.Now(), UpdatedBy: by}
	if err := s.R.Requests.SaveProcessRow(ctx, row); err != nil {
		return row, err
	}
	return row, s.R.Requests.AddProcessVersion(ctx, key, 1, BasicProcess, s.Now(), nil)
}

// cleanGraph trims what an editor sent and refuses only what can't be stored; the rest is the draft's problems.
// It works on its own copy of the lists: the caller's graph may share them with the built-in process.
func cleanGraph(p *Process) error {
	if len(p.Nodes) > MaxProcessNodes*2 || len(p.Edges) > MaxProcessEdges*2 {
		return &ValidationError{Fields: map[string]string{"graph": "too_big"}}
	}
	p.Nodes, p.Edges = slices.Clone(p.Nodes), slices.Clone(p.Edges)
	for i := range p.Nodes {
		p.Nodes[i].ID = strings.TrimSpace(p.Nodes[i].ID)
		if p.Nodes[i].Kind == NodeNormal {
			p.Nodes[i].Kind = ""
		}
	}
	for i := range p.Edges {
		e := &p.Edges[i]
		e.ID, e.From, e.To = strings.TrimSpace(e.ID), strings.TrimSpace(e.From), strings.TrimSpace(e.To)
		if e.Who == nil {
			e.Who = []string{}
		}
	}
	if b, err := json.Marshal(p); err != nil || len(b) > 256<<10 {
		return &ValidationError{Fields: map[string]string{"graph": "too_big"}}
	}
	return nil
}

// newProcessKey makes a key for a new process: "process-2", "process-3"…
func newProcessKey(rows []ProcessRow) string {
	for n := 2; ; n++ {
		k := "process-" + strconv.Itoa(n)
		if !slices.ContainsFunc(rows, func(r ProcessRow) bool { return r.Key == k }) {
			return k
		}
	}
}

// SaveProcessDraft stores a process's draft, creating the process when key is "" (or new). The draft may be
// unfinished: its problems come back with it, and only publishing needs none. The caller holds requests.manage.
func (s *RequestService) SaveProcessDraft(ctx context.Context, key string, name map[string]string, g Process, a Actor) (ProcessInfo, []ProcessProblem, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return ProcessInfo{}, nil, err
	}
	if err := cleanGraph(&g); err != nil {
		return ProcessInfo{}, nil, err
	}
	if longName(name) {
		return ProcessInfo{}, nil, &ValidationError{Fields: map[string]string{"name": "too_long"}}
	}
	var (
		info     ProcessInfo
		problems []ProcessProblem
	)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		rows, err := s.R.Requests.ProcessRows(ctx)
		if err != nil {
			return err
		}
		key = strings.TrimSpace(key)
		if key == "" {
			key = newProcessKey(rows)
		}
		if !processIDRe.MatchString(key) {
			return &ValidationError{Fields: map[string]string{"key": "invalid"}}
		}
		row, err := s.ensureProcessRow(ctx, key, a.UserID)
		switch {
		case errors.Is(err, ErrNotFound):
			if len(rows) >= MaxProcesses {
				return &ValidationError{Fields: map[string]string{"key": "too_many"}}
			}
			if !hasName(name) {
				return &ValidationError{Fields: map[string]string{"name": "required"}}
			}
			row = ProcessRow{Key: key}
		case err != nil:
			return err
		}
		if hasName(name) {
			row.Name = name
		}
		g.ID, g.Version, g.Name = key, row.Published+1, row.Name
		row.Draft, row.UpdatedAt, row.UpdatedBy = &g, s.Now(), a.UserID
		if err := s.R.Requests.SaveProcessRow(ctx, row); err != nil {
			return err
		}
		problems = g.Problems(s.processRefs(ctx))
		cats, err := s.R.Requests.Categories(ctx, true)
		if err != nil {
			return err
		}
		if info, err = s.processInfo(ctx, row, cats); err != nil {
			return err
		}
		return s.processAudit(ctx, a, ActRequestProcessDraft, key, map[string]any{"problems": len(problems)})
	})
	if problems == nil {
		problems = []ProcessProblem{}
	}
	return info, problems, err
}

func (s *RequestService) processAudit(ctx context.Context, a Actor, action, key string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: "request_process:" + key, Details: a.AuditDetails(details), IP: a.IP})
}

// ValidateProcess checks a graph against the community's roles without storing it.
func (s *RequestService) ValidateProcess(ctx context.Context, g Process) ([]ProcessProblem, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return nil, err
	}
	if err := cleanGraph(&g); err != nil {
		return nil, err
	}
	ps := g.Problems(s.processRefs(ctx))
	if ps == nil {
		ps = []ProcessProblem{}
	}
	return ps, nil
}

// DraftFromVersion replaces a process's draft with a published version: the start of a rollback.
func (s *RequestService) DraftFromVersion(ctx context.Context, key string, version int, a Actor) (ProcessInfo, error) {
	p, err := s.process(ctx, key, version)
	if err != nil {
		return ProcessInfo{}, err
	}
	info, _, err := s.SaveProcessDraft(ctx, key, nil, p, a)
	return info, err
}

// DiscardProcessDraft drops a process's draft. A process never published is deleted with it.
func (s *RequestService) DiscardProcessDraft(ctx context.Context, key string, a Actor) error {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		row, err := s.R.Requests.ProcessRow(ctx, key)
		if errors.Is(err, ErrNotFound) && key == BasicProcess.ID {
			return nil
		}
		if err != nil {
			return err
		}
		if row.Published == 0 {
			if err := s.R.Requests.DeleteProcessRow(ctx, key); err != nil {
				return err
			}
			return s.processAudit(ctx, a, ActRequestProcessDeleted, key, nil)
		}
		row.Draft, row.UpdatedAt, row.UpdatedBy = nil, s.Now(), a.UserID
		if err := s.R.Requests.SaveProcessRow(ctx, row); err != nil {
			return err
		}
		return s.processAudit(ctx, a, ActRequestProcessDiscarded, key, nil)
	})
}

// DeleteProcess deletes a process no category runs on and no request ever ran on. Basic stays.
func (s *RequestService) DeleteProcess(ctx context.Context, key string, a Actor) error {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return err
	}
	if key == BasicProcess.ID {
		return ErrConflict
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.R.Requests.ProcessRow(ctx, key); err != nil {
			return err
		}
		cats, err := s.R.Requests.Categories(ctx, true)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(cats, func(c RequestCategory) bool { return c.Process == key }) {
			return &ValidationError{Fields: map[string]string{"key": "in_use"}}
		}
		_, n, err := s.R.Requests.List(ctx, RequestQuery{Process: key, Limit: 1})
		if err != nil {
			return err
		}
		if n > 0 {
			return &ValidationError{Fields: map[string]string{"key": "in_use"}}
		}
		if err := s.R.Requests.DeleteProcessDeadlines(ctx, key); err != nil {
			return err
		}
		if err := s.R.Requests.DeleteProcessRow(ctx, key); err != nil {
			return err
		}
		return s.processAudit(ctx, a, ActRequestProcessDeleted, key, nil)
	})
}

// PublishPreview says what publishing a process's draft would do.
func (s *RequestService) PublishPreview(ctx context.Context, key string) (ProcessPublishPreview, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return ProcessPublishPreview{}, err
	}
	row, err := s.processRow(ctx, key)
	if err != nil {
		return ProcessPublishPreview{}, err
	}
	return s.publishPreview(ctx, row)
}

func (s *RequestService) publishPreview(ctx context.Context, row ProcessRow) (ProcessPublishPreview, error) {
	out := ProcessPublishPreview{Key: row.Key, Version: row.Published + 1, Problems: []ProcessProblem{}, Open: []ProcessOpenNode{}}
	if row.Draft == nil {
		out.Problems = append(out.Problems, ProcessProblem{Code: "no_draft"})
		return out, nil
	}
	if ps := row.Draft.Problems(s.processRefs(ctx)); ps != nil {
		out.Problems = ps
	}
	open, err := s.R.Requests.OpenStates(ctx, row.Key)
	if err != nil {
		return out, err
	}
	for _, o := range open {
		_, ok := row.Draft.Node(o.State)
		out.Open = append(out.Open, ProcessOpenNode{Version: o.Version, State: o.State, Count: o.Count, Missing: !ok})
	}
	return out, nil
}

// PublishProcess publishes a process's draft as its next version. With Migrate, every open request of an earlier
// version moves to it: onto the node of the same id, or where Mapping sends a node the new version lacks; each gets a
// team entry. Without it they finish on their own version (spec §14 Q3).
func (s *RequestService) PublishProcess(ctx context.Context, key string, in ProcessPublishInput, a Actor) (Process, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return Process{}, err
	}
	var (
		p     Process
		moved []Request
	)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		row, err := s.R.Requests.ProcessRow(ctx, key)
		if err != nil {
			return err
		}
		if row.Draft == nil {
			return &ValidationError{Fields: map[string]string{"draft": "required"}}
		}
		if err := row.Draft.validate(s.processRefs(ctx)); err != nil {
			return err
		}
		p = *row.Draft
		p.ID, p.Version, p.Name = key, row.Published+1, row.Name
		if in.Migrate {
			open := true
			rs, _, err := s.R.Requests.List(ctx, RequestQuery{Process: key, Open: &open, Limit: 100000})
			if err != nil {
				return err
			}
			val := validation{}
			for _, r := range rs {
				if r.ProcessVersion == p.Version {
					continue
				}
				to := r.State
				if _, ok := p.Node(to); !ok {
					to = in.Mapping[r.State]
					if _, ok := p.Node(to); !ok {
						val.add("mapping."+r.State, "required")
						continue
					}
				}
				moved = append(moved, r)
				from, fromVersion := r.State, r.ProcessVersion
				r.ProcessVersion, r.State, r.UpdatedAt = p.Version, to, s.Now()
				if p.Final(to) {
					now := s.Now()
					r.ClosedAt = &now
				}
				if err := s.R.Requests.Update(ctx, r); err != nil {
					return err
				}
				if err := s.R.Requests.AddEntry(ctx, &RequestEntry{RequestID: r.ID, Kind: EntrySystem, AuthorUserID: a.UserID,
					CreatedAt: s.Now(), Data: map[string]any{"process_version": p.Version, "from_version": fromVersion, "from": from,
						"to": to}}); err != nil {
					return err
				}
			}
			if err := val.err(); err != nil {
				return err
			}
		}
		if err := s.R.Requests.AddProcessVersion(ctx, key, p.Version, p, s.Now(), a.UserID); err != nil {
			return err
		}
		row.Published, row.Draft, row.UpdatedAt, row.UpdatedBy = p.Version, nil, s.Now(), a.UserID
		if err := s.R.Requests.SaveProcessRow(ctx, row); err != nil {
			return err
		}
		return s.processAudit(ctx, a, ActRequestProcessPublished, key, map[string]any{"version": p.Version,
			"migrated": len(moved)})
	})
	return p, err
}

// RequestProcessPublishPayload asks to publish a process's draft (an agent's proposal, spec §10).
type RequestProcessPublishPayload struct {
	Key string `json:"key"`
	ProcessPublishInput
}

// RequestProposalKinds are the proposals of the requests module.
func RequestProposalKinds(s *RequestService, tr *i18n.Bundle) map[string]ProposalKind {
	return map[string]ProposalKind{
		ProposalRequestsProcessPublish: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in RequestProcessPublishPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				pv, err := s.PublishPreview(ctx, in.Key)
				if err != nil {
					return nil, "", err
				}
				if len(pv.Problems) > 0 {
					return nil, "", &ProcessError{Problems: pv.Problems}
				}
				moved := 0
				if in.Migrate {
					for _, o := range pv.Open {
						if o.Version != pv.Version {
							moved += o.Count
						}
					}
				}
				summary := ProposalRequestsProcessPublish + " " + in.Key
				if tr != nil {
					summary = tr.T(lang, "proposal.summary.requests_process_publish", map[string]any{"process": in.Key,
						"version": pv.Version, "moved": moved}, nil)
				}
				return map[string]any{"preview": pv, "migrate": in.Migrate, "mapping": in.Mapping, "moved": moved}, summary, nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in RequestProcessPublishPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				p, err := s.PublishProcess(ctx, in.Key, in.ProcessPublishInput, a)
				if err != nil {
					return nil, err
				}
				return map[string]any{"key": p.ID, "version": p.Version}, nil
			},
		},
		ProposalRequestsRule: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in RequestRule
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				x, err := s.CheckRule(ctx, in)
				if err != nil {
					return nil, "", err
				}
				pv := map[string]any{"rule": x}
				if x.ID != 0 {
					have, err := s.R.Requests.Rules(ctx, "")
					if err != nil {
						return nil, "", err
					}
					i := slices.IndexFunc(have, func(o RequestRule) bool { return o.ID == x.ID })
					if i < 0 {
						return nil, "", ErrNotFound
					}
					pv["previous"] = have[i]
				}
				summary := ProposalRequestsRule + " " + x.Name
				if tr != nil {
					summary = tr.T(lang, "proposal.summary.requests_rule", map[string]any{"name": x.Name}, nil)
				}
				return pv, summary, nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in RequestRule
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				x, err := s.SaveRule(ctx, in, a)
				return map[string]any{"id": x.ID}, err
			},
		},
	}
}
