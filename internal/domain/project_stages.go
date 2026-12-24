package domain

import (
	"context"
	"slices"
	"strings"
)

const (
	maxStageTitle = 120
	maxStages     = 20
	// maxTarget keeps targets far from integer overflow: 10 billion currency units.
	maxTarget = int64(1_000_000_000_000)
)

// StageInput is what changes in a stage (or in a project's own collection); nil fields
// stay as they are. Target 0 clears the target. TargetFromEstimate makes the target the total of the stage's
// estimate; off, the target stays the same number unless Target gives another.
type StageInput struct {
	Title              *string
	Status             *ProjectStatus
	Target             *int64
	CollectionOpen     *bool
	Suggest            *SuggestMode
	TargetFromEstimate *bool
}

// onlyStatus reports whether the input changes nothing but the status (the "Work" tick).
func (in StageInput) onlyStatus() bool {
	return in.Status != nil && in.Title == nil && in.Target == nil && in.CollectionOpen == nil && in.Suggest == nil &&
		in.TargetFromEstimate == nil
}

func (in StageInput) apply(st *ProjectStage) map[string]fieldChange {
	changed := map[string]fieldChange{}
	if in.Title != nil {
		if t := strings.TrimSpace(*in.Title); t != st.Title {
			changed["title"] = fieldChange{st.Title, t}
			st.Title = t
		}
	}
	if in.Status != nil && *in.Status != st.Status {
		changed["status"] = fieldChange{st.Status, *in.Status}
		st.Status = *in.Status
	}
	if in.TargetFromEstimate != nil && *in.TargetFromEstimate != st.TargetFromEstimate {
		changed["targetFromEstimate"] = fieldChange{st.TargetFromEstimate, *in.TargetFromEstimate}
		st.TargetFromEstimate = *in.TargetFromEstimate
	}
	if in.Target != nil && !st.TargetFromEstimate {
		var t *int64
		if *in.Target != 0 {
			t = ptrTo(*in.Target)
		}
		if !equalPtr(t, st.Target) {
			changed["target"] = fieldChange{st.Target, t}
			st.Target = t
		}
	}
	if in.CollectionOpen != nil && *in.CollectionOpen != st.CollectionOpen {
		changed["collectionOpen"] = fieldChange{st.CollectionOpen, *in.CollectionOpen}
		st.CollectionOpen = *in.CollectionOpen
	}
	if in.Suggest != nil && *in.Suggest != st.Suggest {
		changed["suggest"] = fieldChange{st.Suggest, *in.Suggest}
		st.Suggest = *in.Suggest
	}
	return changed
}

// checkStage validates a stage among the project's stages (all, before the change).
func checkStage(st ProjectStage, all []ProjectStage) error {
	v := validation{}
	if !st.Hidden {
		textLen(v, "title", st.Title, maxStageTitle, true)
	}
	if !st.Status.Valid() {
		v.add("status", "invalid")
	}
	if st.Target != nil && (*st.Target < 0 || *st.Target > maxTarget) {
		v.add("target", "out_of_range")
	}
	if !st.Suggest.Valid() {
		v.add("suggest", "invalid")
	}
	if st.CollectionOpen {
		for _, o := range all {
			if o.ID != st.ID && o.CollectionOpen {
				// One open collection per project at a time (owner's decision).
				v.add("collectionOpen", "open_elsewhere")
			}
		}
	}
	return v.err()
}

// moneyChanged refuses a change of a stage's collection settings while the project has no collection (§4.3).
func moneyChanged(p Project, changed map[string]fieldChange) error {
	if c, ok := changed["targetFromEstimate"]; ok && c.To == true && !p.EstimateOn {
		return &ValidationError{Fields: map[string]string{"targetFromEstimate": "estimate_off"}}
	}
	if p.CollectionOn {
		return nil
	}
	for _, k := range []string{"target", "targetFromEstimate", "collectionOpen", "suggest"} {
		if _, ok := changed[k]; ok {
			return &ValidationError{Fields: map[string]string{"collection": "off"}}
		}
	}
	return nil
}

func stageDetails(st ProjectStage, changed map[string]fieldChange) map[string]any {
	d := map[string]any{"stage": st.ID, "title": st.Title}
	if st.Hidden {
		d["hidden"] = true
	}
	if changed != nil {
		d["changes"] = changed
	}
	return d
}

// updateHidden changes a project's own collection (its hidden stage); refused once the
// project has stages, whose collections are set per stage.
func (s *ProjectService) updateHidden(ctx context.Context, p Project, in StageInput, a Actor) error {
	stages, err := s.R.Projects.Stages(ctx, p.ID)
	if err != nil {
		return err
	}
	var st *ProjectStage
	for i := range stages {
		if stages[i].Hidden {
			st = &stages[i]
		}
	}
	if st == nil {
		return &ValidationError{Fields: map[string]string{"collection": "has_stages"}}
	}
	in.Title, in.Status = nil, nil
	changed := in.apply(st)
	if len(changed) == 0 {
		return nil
	}
	if err := moneyChanged(p, changed); err != nil {
		return err
	}
	if err := checkStage(*st, stages); err != nil {
		return err
	}
	st.UpdatedAt = s.Now()
	if err := s.R.Projects.UpdateStage(ctx, st); err != nil {
		return err
	}
	return s.audit(ctx, a, ActStageUpdated, p.ID, stageDetails(*st, changed))
}

// AddStage adds a stage at the end. The first stage of a project takes over its hidden
// stage, with the collection set so far (§12).
func (s *ProjectService) AddStage(ctx context.Context, id int64, in StageInput, u User, a Actor) (ProjectStage, error) {
	var st ProjectStage
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectEdit)
		if err != nil {
			return err
		}
		stages, err := s.R.Projects.Stages(ctx, p.ID)
		if err != nil {
			return err
		}
		now := s.Now()
		took := len(stages) == 1 && stages[0].Hidden
		if took {
			st = stages[0]
			st.Hidden = false
		} else {
			if len(stages) >= maxStages {
				return &ValidationError{Fields: map[string]string{"stages": "too_many"}}
			}
			st = ProjectStage{ProjectID: p.ID, Status: ProjectIdea, Suggest: SuggestNone, CreatedAt: now}
			for _, o := range stages {
				st.Position = max(st.Position, o.Position+1)
			}
		}
		if err := moneyChanged(p, in.apply(&st)); err != nil {
			return err
		}
		if err := checkStage(st, stages); err != nil {
			return err
		}
		st.UpdatedAt = now
		if took {
			err = s.R.Projects.UpdateStage(ctx, &st)
		} else {
			err = s.R.Projects.CreateStage(ctx, &st)
		}
		if err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActStageCreated, p.ID, stageDetails(st, nil)); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return st, err
}

func (s *ProjectService) stageOf(ctx context.Context, p Project, stageID int64) (ProjectStage, []ProjectStage, error) {
	stages, err := s.R.Projects.Stages(ctx, p.ID)
	if err != nil {
		return ProjectStage{}, nil, err
	}
	for _, st := range stages {
		if st.ID == stageID && !st.Hidden {
			return st, stages, nil
		}
	}
	return ProjectStage{}, nil, ErrNotFound
}

// UpdateStage changes a stage. Its status alone needs the "Work" or "Project" tick;
// anything else the "Project" tick.
func (s *ProjectService) UpdateStage(ctx context.Context, id, stageID int64, in StageInput, u User, a Actor) (ProjectStage, error) {
	var st ProjectStage
	op := OpProjectEdit
	if in.onlyStatus() {
		op = OpStageStatus
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, op)
		if err != nil {
			return err
		}
		var stages []ProjectStage
		if st, stages, err = s.stageOf(ctx, p, stageID); err != nil {
			return err
		}
		changed := in.apply(&st)
		if len(changed) == 0 {
			return nil
		}
		if err := moneyChanged(p, changed); err != nil {
			return err
		}
		if err := checkStage(st, stages); err != nil {
			return err
		}
		status, statusChanged := changed["status"]
		if statusChanged && st.Status == ProjectDone {
			s.closeRecord(&st, a) // Done records who closed it and when, however it was set (§7)
		}
		st.UpdatedAt = s.Now()
		if err := s.R.Projects.UpdateStage(ctx, &st); err != nil {
			return err
		}
		if statusChanged {
			delete(changed, "status")
			d := stageDetails(st, nil)
			d["from"], d["to"] = status.From, status.To
			action := ActStageStatusChanged
			if st.Status == ProjectDone {
				d, action = closedDetails(st, status.From.(ProjectStatus), 0), ActStageClosed
			}
			if err := s.audit(ctx, a, action, p.ID, d); err != nil {
				return err
			}
			if err := s.tellRequests(ctx, ProjectChange{Project: p, Stage: &st, From: status.From.(ProjectStatus), To: st.Status,
				Outcome: st.ClosedNote}, u, a); err != nil {
				return err
			}
		}
		if len(changed) > 0 {
			if err := s.audit(ctx, a, ActStageUpdated, p.ID, stageDetails(st, changed)); err != nil {
				return err
			}
		}
		return s.Refresh(ctx)
	})
	return st, err
}

// DeleteStage removes a stage; the project's last stage becomes its hidden stage again.
// A stage whose collection is open is not deleted, nor one with contributions, live expenses or
// estimate lines (but the last stage, which keeps them as the project's own). Its closing record and photos go with it.
func (s *ProjectService) DeleteStage(ctx context.Context, id, stageID int64, u User, a Actor) error {
	var dropped []string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpProjectEdit)
		if err != nil {
			return err
		}
		st, stages, err := s.stageOf(ctx, p, stageID)
		if err != nil {
			return err
		}
		if st.CollectionOpen {
			return &ValidationError{Fields: map[string]string{"stage": "collection_open"}}
		}
		if len(stages) > 1 {
			if used, err := s.R.Contributions.StageInUse(ctx, st.ID); err != nil {
				return err
			} else if used {
				return &ValidationError{Fields: map[string]string{"stage": "has_contributions"}}
			}
			if used, err := s.R.Expenses.StageInUse(ctx, st.ID); err != nil {
				return err
			} else if used {
				return &ValidationError{Fields: map[string]string{"stage": "has_expenses"}}
			}
			lines, err := s.R.Estimates.List(ctx, p.ID)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(lines, func(l EstimateLine) bool { return l.StageID == st.ID }) {
				return &ValidationError{Fields: map[string]string{"stage": "has_estimate"}}
			}
		}
		if dropped, err = s.dropStageFiles(ctx, p.ID, []int64{st.ID}, "stage deleted", a); err != nil {
			return err
		}
		if len(stages) == 1 {
			st.Hidden, st.Title, st.UpdatedAt = true, "", s.Now()
			st.ClosedNote, st.ClosedBy, st.ClosedAt = "", nil, nil
			err = s.R.Projects.UpdateStage(ctx, &st)
		} else {
			err = s.R.Projects.DeleteStage(ctx, st.ID)
		}
		if err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActStageDeleted, p.ID, map[string]any{"stage": stageID, "title": stageTitle(stages, stageID)}); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	s.afterFiles(err, nil, dropped)
	return err
}

func stageTitle(stages []ProjectStage, id int64) string {
	for _, st := range stages {
		if st.ID == id {
			return st.Title
		}
	}
	return ""
}
