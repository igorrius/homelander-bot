package domain

import (
	"context"
	"strings"
	"unicode/utf8"
)

// Stage closing (§7): when a stage becomes Done the Work or Project team (or an admin) may add a note and 0–10
// photos or acts; who and when are recorded however the status was set.

// ClosingInput is what the closing dialog sends: the note (nil keeps it) and new photos / acts.
type ClosingInput struct {
	Note  *string
	Files []UploadFile
}

// closeRecord marks st closed now by a: status Done with who and when.
func (s *ProjectService) closeRecord(st *ProjectStage, a Actor) {
	now := s.Now()
	st.Status, st.ClosedBy, st.ClosedAt = ProjectDone, a.UserID, &now
}

// closedDetails are the audit details of a stage that became Done.
func closedDetails(st ProjectStage, from ProjectStatus, files int) map[string]any {
	d := stageDetails(st, nil)
	d["from"], d["to"] = from, ProjectDone
	if st.ClosedNote != "" {
		d["note"] = st.ClosedNote
	}
	if files > 0 {
		d["files"] = files
	}
	return d
}

// CloseStage sets a stage Done with its closing record, or, on a Done stage, changes the note and adds photos (at
// most 10 kept). The Work or Project tick, or an admin.
func (s *ProjectService) CloseStage(ctx context.Context, id, stageID int64, in ClosingInput, u User, a Actor) (ProjectStage, error) {
	var st ProjectStage
	v := validation{}
	var note string
	if in.Note != nil {
		note = strings.TrimSpace(strings.ReplaceAll(*in.Note, "\r\n", "\n"))
		if utf8.RuneCountInString(note) > maxClosingNote {
			v.add("note", "too_long")
		}
	}
	files := checkUploads(v, in.Files)
	var written []string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpStageStatus)
		if err != nil {
			return err
		}
		if st, _, err = s.stageOf(ctx, p, stageID); err != nil {
			return err
		}
		_, byStage, err := s.projectFiles(ctx, p.ID)
		if err != nil {
			return err
		}
		if len(byStage[st.ID])+len(files) > maxClosingFiles {
			v.add("files", "too_many")
		}
		if err := v.err(); err != nil {
			return err
		}
		from := st.Status
		oldNote := st.ClosedNote
		if in.Note != nil {
			st.ClosedNote = note
		}
		if from != ProjectDone {
			s.closeRecord(&st, a)
		}
		if from != ProjectDone || st.ClosedNote != oldNote {
			st.UpdatedAt = s.Now()
			if err := s.R.Projects.UpdateStage(ctx, &st); err != nil {
				return err
			}
		}
		if _, err := s.putFiles(ctx, p, nil, &st.ID, files, a, &written); err != nil {
			return err
		}
		switch {
		case from != ProjectDone:
			if err := s.audit(ctx, a, ActStageClosed, p.ID, closedDetails(st, from, len(files))); err != nil {
				return err
			}
			if err := s.tellRequests(ctx, ProjectChange{Project: p, Stage: &st, From: from, To: ProjectDone, Outcome: st.ClosedNote}, u, a); err != nil {
				return err
			}
		case st.ClosedNote != oldNote:
			if err := s.audit(ctx, a, ActStageUpdated, p.ID, stageDetails(st, map[string]fieldChange{"closedNote": {oldNote, st.ClosedNote}})); err != nil {
				return err
			}
		}
		return s.Refresh(ctx)
	})
	s.afterFiles(err, written, nil)
	return st, err
}

// DeleteClosingFile deletes a photo or act of a stage's closing (the Work or Project tick, or an admin) or a file of
// the estimate (the Money or Project tick, or an admin), with an optional reason.
func (s *ProjectService) DeleteClosingFile(ctx context.Context, id, fid int64, reason string, u User, a Actor) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > maxExpenseReason {
		return &ValidationError{Fields: map[string]string{"reason": "too_long"}}
	}
	var dropped []string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, acc, err := s.authorize(ctx, id, u, OpProjectView)
		if err != nil {
			return err
		}
		f, err := s.R.Expenses.File(ctx, fid)
		if err != nil {
			return err
		}
		op := OpStageStatus
		if f.Estimate {
			op = OpExpenses
		}
		if err := acc.Can(p, op); err != nil {
			return err
		}
		if f.ProjectID != p.ID || (f.StageID == nil && !f.Estimate) || f.Deleted() {
			return ErrNotFound
		}
		if err := s.deleteFile(ctx, f, reason, a); err != nil {
			return err
		}
		dropped = append(dropped, f.StoredName)
		return nil
	})
	s.afterFiles(err, nil, dropped)
	return err
}

// dropStageFiles deletes the closing files of a stage that is deleted (or becomes the hidden stage again); it
// returns their store names to remove after the transaction.
func (s *ProjectService) dropStageFiles(ctx context.Context, projectID int64, stageIDs []int64, reason string, a Actor) ([]string, error) {
	_, byStage, err := s.projectFiles(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, id := range stageIDs {
		for _, f := range byStage[id] {
			if err := s.deleteFile(ctx, f, reason, a); err != nil {
				return nil, err
			}
			names = append(names, f.StoredName)
		}
	}
	return names, nil
}
