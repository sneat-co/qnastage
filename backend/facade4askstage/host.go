package facade4askstage

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// PresentQuestion is T5 present (roles: host or organiser): an approved
// question goes on air. While another question is on air it is refused
// (docs/slice1-plan.md). It bumps, and the stamp gets current.
func (f *Facade) PresentQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.presentOrFinish(ctx, caller, req, true)
}

// FinishQuestion is T5 finish (roles: host or organiser): the question on
// air is finished and never reopens (D1). It bumps, and the stamp's current
// is cleared (null).
func (f *Facade) FinishQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.presentOrFinish(ctx, caller, req, false)
}

func (f *Facade) presentOrFinish(ctx context.Context, caller Caller, req QuestionRequest, present bool) (*dbo4askstage.QuestionDbo, error) {
	if err := f.staffPreamble(ctx, caller, req, levelHost); err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	var adm admission // the limit admits this call once, not each attempt
	callCtx := ctx    // the role is checked with the call's context, not the transaction's
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := f.recheck(callCtx, &adm, req.Show, caller, levelHost); err != nil {
			return err
		}
		c, cRec, err := getRunningControls(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		o, oRec, err := getOpen(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		onAir := dbo4askstage.Value(c.Current)
		var status, statusOf, timeField string
		if present {
			switch {
			case q.Status == dbo4askstage.QuestionPresenting && onAir == req.QuestionID:
				return nil // already on air
			case q.Status != dbo4askstage.QuestionApproved:
				return ErrInvalidState
			case onAir != "":
				return ErrAnotherOnAir
			}
			status, statusOf, timeField = dbo4askstage.QuestionPresenting, dbo4askstage.StatusOfPresenting, dbo4askstage.FieldPresentedAt
			c.Current = dbo4askstage.Str(req.QuestionID)
		} else {
			switch q.Status {
			case dbo4askstage.QuestionFinished:
				return nil // already finished
			case dbo4askstage.QuestionPresenting:
			default:
				return ErrInvalidState
			}
			status, statusOf, timeField = dbo4askstage.QuestionFinished, dbo4askstage.StatusOfFinished, dbo4askstage.FieldFinishedAt
			if onAir == req.QuestionID {
				c.Current = nil
			}
		}
		if err := f.admit(&adm, caller.UserID, fmt.Sprintf("t5:%t:%s", present, req.QuestionID)); err != nil {
			return err
		}
		now := f.clock()
		q.Status = status
		if present {
			q.PresentedAt = &now
		} else {
			q.FinishedAt = &now
		}
		o.Current = c.Current
		o.SetStatusOf(req.QuestionID, statusOf)
		c.Rev++
		openUpdates, err := bump(ctx, tx, o, now, false, set(o.Current, dbo4askstage.FieldCurrent))
		if err != nil {
			return err
		}
		openUpdates = append(openUpdates, set(o.Current, dbo4askstage.FieldCurrent), set(statusOf, dbo4askstage.FieldStatusOf, req.QuestionID))
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		if err := write(ctx, tx, cRec.Key(), set(c.Current, dbo4askstage.FieldCurrent), set(c.Rev, dbo4askstage.FieldRev)); err != nil {
			return err
		}
		return write(ctx, tx, qRec.Key(), set(q.Status, dbo4askstage.FieldStatus), set(now, timeField))
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// SetSubmissionsRequest asks T5 pause or close.
type SetSubmissionsRequest struct {
	Show        dal4askstage.ShowRef
	Submissions string
}

// SetSubmissions is T5 pause and close (roles: host or organiser). Paused
// and closed stop submissions only; voting stays open until End. The sheet
// has no resume: a paused show can be closed, nothing reopens submissions
// (an open question to the owner). A change bumps, and the stamp gets
// submissions; asking for the current state writes nothing.
func (f *Facade) SetSubmissions(ctx context.Context, caller Caller, req SetSubmissionsRequest) (*dbo4askstage.ControlsDbo, error) {
	if err := validateShow(req.Show); err != nil {
		return nil, err
	}
	switch req.Submissions {
	case dbo4askstage.SubmissionsPaused, dbo4askstage.SubmissionsClosed:
	default:
		return nil, fmt.Errorf("%w: submissions can be paused or closed", ErrBadRequest)
	}
	if err := f.authorize(ctx, req.Show, caller, levelHost); err != nil {
		return nil, err
	}
	var result *dbo4askstage.ControlsDbo
	var adm admission // the limit admits this call once, not each attempt
	callCtx := ctx    // the role is checked with the call's context, not the transaction's
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := f.recheck(callCtx, &adm, req.Show, caller, levelHost); err != nil {
			return err
		}
		c, cRec, err := getRunningControls(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		result = c
		o, oRec, err := getOpen(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		if c.Submissions == req.Submissions {
			return nil
		}
		if c.Submissions == dbo4askstage.SubmissionsClosed {
			return ErrInvalidState
		}
		if err := f.admit(&adm, caller.UserID, "submissions:"+req.Submissions); err != nil {
			return err
		}
		c.Submissions = req.Submissions
		c.Rev++
		openUpdates, err := bump(ctx, tx, o, f.clock(), false, set(c.Submissions, dbo4askstage.FieldSubmissions))
		if err != nil {
			return err
		}
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		return write(ctx, tx, cRec.Key(), set(c.Submissions, dbo4askstage.FieldSubmissions), set(c.Rev, dbo4askstage.FieldRev))
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
