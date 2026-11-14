package facade4askstage

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// PresentQuestion is T5 present (roles: host or organiser): an approved
// question goes on air. While another question is on air it is refused
// (docs/slice1-plan.md item 9). It bumps, and the stamp gets current.
func (f *Facade) PresentQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.presentOrFinish(ctx, caller, req, true)
}

// FinishQuestion is T5 finish (roles: host or organiser): the question on
// air is finished and never reopens (D1). It bumps, and the stamp's current
// is cleared.
func (f *Facade) FinishQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.presentOrFinish(ctx, caller, req, false)
}

func (f *Facade) presentOrFinish(ctx context.Context, caller Caller, req QuestionRequest, present bool) (*dbo4askstage.QuestionDbo, error) {
	if err := f.staffPreamble(ctx, caller, req, levelHost); err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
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
		now := f.clock()
		if present {
			switch {
			case q.Status == dbo4askstage.QuestionPresenting && c.Current == req.QuestionID:
				return nil // already on air
			case q.Status != dbo4askstage.QuestionApproved:
				return ErrInvalidState
			case c.Current != "":
				return ErrAnotherOnAir
			}
			q.Status, q.PresentedAt = dbo4askstage.QuestionPresenting, &now
			c.Current, o.Current = req.QuestionID, req.QuestionID
			o.SetStatusOf(req.QuestionID, dbo4askstage.StatusOfPresenting)
		} else {
			switch q.Status {
			case dbo4askstage.QuestionFinished:
				return nil // already finished
			case dbo4askstage.QuestionPresenting:
			default:
				return ErrInvalidState
			}
			q.Status, q.FinishedAt = dbo4askstage.QuestionFinished, &now
			if c.Current == req.QuestionID {
				c.Current, o.Current = "", ""
			}
			o.SetStatusOf(req.QuestionID, dbo4askstage.StatusOfFinished)
		}
		c.Rev++
		if err := bump(ctx, tx, o, now, false, update.ByFieldName(dbo4askstage.StampFieldCurrent, o.Current)); err != nil {
			return err
		}
		return setAll(ctx, tx, cRec, qRec, oRec)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// SetSubmissionsRequest asks T5 pause or close; "open" resumes a pause.
type SetSubmissionsRequest struct {
	Show        dal4askstage.ShowRef
	Submissions string
}

// SetSubmissions is T5 pause and close (roles: host or organiser). Paused
// and closed stop submissions only; voting stays open until End. A pause
// can be resumed; a close is final (docs/slice1-plan.md item 10). A change
// bumps, and the stamp gets submissions; asking for the current state
// writes nothing.
func (f *Facade) SetSubmissions(ctx context.Context, caller Caller, req SetSubmissionsRequest) (*dbo4askstage.ControlsDbo, error) {
	if err := validateShow(req.Show); err != nil {
		return nil, err
	}
	switch req.Submissions {
	case dbo4askstage.SubmissionsOpen, dbo4askstage.SubmissionsPaused, dbo4askstage.SubmissionsClosed:
	default:
		return nil, fmt.Errorf("%w: submissions must be open, paused or closed", ErrBadRequest)
	}
	if err := f.authorize(ctx, req.Show, caller, levelHost); err != nil {
		return nil, err
	}
	if err := f.limiter.allow(caller.UserID, f.clock()); err != nil {
		return nil, err
	}
	var result *dbo4askstage.ControlsDbo
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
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
		c.Submissions = req.Submissions
		c.Rev++
		if err := bump(ctx, tx, o, f.clock(), false, update.ByFieldName(dbo4askstage.StampFieldSubmissions, c.Submissions)); err != nil {
			return err
		}
		return setAll(ctx, tx, cRec, oRec)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
