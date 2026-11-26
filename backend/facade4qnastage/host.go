package facade4qnastage

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// PresentQuestion is T5 present (roles: host or organiser): an approved
// question goes on air. Presenting Y while X is on air finishes X (answered)
// and puts Y on air in the same transaction, with one bump (approved
// 2026-11-15, answer "A"). The stamp gets current. A hidden question is
// refused (ErrInvalidState).
func (f *Facade) PresentQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4qnastage.QuestionDbo, error) {
	return f.presentOrFinish(ctx, caller, req, true, false)
}

// FinishQuestion is T5 finish (roles: host or organiser): the question on
// air is finished and never reopens (D1). It bumps, and the stamp's current
// is cleared (null). A hidden question is refused (ErrInvalidState): after
// T4b hid the one on air, a stale finish changes nothing.
func (f *Facade) FinishQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4qnastage.QuestionDbo, error) {
	return f.presentOrFinish(ctx, caller, req, false, false)
}

func (f *Facade) presentOrFinish(ctx context.Context, caller Caller, req QuestionRequest, present, liveTake bool) (*dbo4qnastage.QuestionDbo, error) {
	call, err := f.staffPreamble(ctx, caller, req, levelHost)
	if err != nil {
		return nil, err
	}
	if liveTake && !f.boostEnrolled(req.Show) {
		// A paid take exists only on a show enrolled for boosts.
		return nil, ErrInvalidState
	}
	var result *dbo4qnastage.QuestionDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := call.recheck(); err != nil {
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
		var take *dbo4qnastage.QuestionLiveTake
		if liveTake {
			show, err := getShow(ctx, tx, req.Show)
			if err != nil {
				return err
			}
			if show.Kind != dbo4qnastage.ShowKind || show.State != dbo4qnastage.ShowStateLive || show.PublishedAt == nil || show.PublishedAt.IsZero() || show.EndedAt != nil || validateTakeID(show.StampID, "st_") != nil || show.StampID != c.StampID || show.StampID != o.StampID || !consistentBoostQuestion(q, show) {
				return ErrInvalidState
			}
			access, err := f.followUpRoles(ctx, tx, req.Show, caller.UserID)
			if err != nil {
				return err
			}
			if !access.host {
				return ErrForbidden
			}
			if q.LiveTake != nil {
				return nil
			}
			if !hasBoostText(q.Text) {
				return ErrInvalidState
			}
			at := f.clock().UTC().Truncate(time.Microsecond)
			if at.Before(q.SubmittedAt) || (show.LiveAt != nil && at.Before(*show.LiveAt)) {
				return ErrInvalidState
			}
			take = &dbo4qnastage.QuestionLiveTake{At: latest(at, c.AiredAt, q.PresentedAt), By: caller.UserID}
		}
		onAir := dbo4qnastage.Value(c.Current)
		var status, statusOf, timeField string
		var prev *dbo4qnastage.QuestionDbo // the question on air that presenting finishes
		var countClip func() error         // videoQuestionsPlayed, for a clip
		var prevRec record.Record
		if present {
			switch {
			case q.Status == dbo4qnastage.QuestionPresenting && onAir == req.QuestionID:
				if take != nil {
					q.LiveTake, q.SettlementDue, c.AiredAt = take, true, &take.At
					if err := write(ctx, tx, cRec.Key(), set(take.At, dbo4qnastage.FieldAiredAt)); err != nil {
						return err
					}
					return write(ctx, tx, qRec.Key(), set(take, dbo4qnastage.FieldLiveTake), set(true, dbo4qnastage.FieldSettlementDue))
				}
				return nil // already on air
			case q.Status != dbo4qnastage.QuestionApproved:
				return ErrInvalidState
			}
			if onAir != "" {
				if prev, prevRec, err = getQuestion(ctx, tx, QuestionRequest{Show: req.Show, QuestionID: onAir}); err != nil {
					return err
				}
				if prev.Status != dbo4qnastage.QuestionPresenting {
					return fmt.Errorf("%w: the question on air, %s, is %s", ErrInvalidState, onAir, prev.Status)
				}
			}
			if countClip, err = presentClip(ctx, tx, req.Show, q); err != nil {
				return err
			}
			status, statusOf, timeField = dbo4qnastage.QuestionPresenting, dbo4qnastage.StatusOfPresenting, dbo4qnastage.FieldPresentedAt
			c.Current = dbo4qnastage.Str(req.QuestionID)
		} else {
			switch q.Status {
			case dbo4qnastage.QuestionFinished:
				return nil // already finished
			case dbo4qnastage.QuestionPresenting:
			default:
				return ErrInvalidState
			}
			status, statusOf, timeField = dbo4qnastage.QuestionFinished, dbo4qnastage.StatusOfFinished, dbo4qnastage.FieldFinishedAt
			if onAir == req.QuestionID {
				c.Current = nil
			}
		}
		if err := call.admit(actionToken(req.Show, "t5", strconv.FormatBool(present), req.QuestionID)); err != nil {
			return err
		}
		now := f.clock()
		if take != nil {
			now = take.At
		}
		// A skewed instance's clock never orders this step before the on-air
		// times it follows (consistentBoostQuestion would refuse it forever).
		now = latest(now, c.AiredAt, &q.SubmittedAt, q.PresentedAt, liveTakeAt(q.LiveTake))
		if prev != nil {
			now = latest(now, prev.PresentedAt, liveTakeAt(prev.LiveTake))
		}
		c.AiredAt = &now
		if take != nil {
			take.At = now
			q.LiveTake, q.SettlementDue = take, true
		}
		q.Status = status
		if present {
			q.PresentedAt = &now
		} else {
			q.FinishedAt = &now
		}
		o.Current = c.Current
		o.SetStatusOf(req.QuestionID, statusOf)
		c.Rev++
		openUpdates, err := bump(ctx, tx, o, now, false, set(o.Current, dbo4qnastage.FieldCurrent))
		if err != nil {
			return err
		}
		openUpdates = append(openUpdates, set(o.Current, dbo4qnastage.FieldCurrent), set(statusOf, dbo4qnastage.FieldStatusOf, req.QuestionID))
		if prev != nil {
			prev.Status, prev.FinishedAt = dbo4qnastage.QuestionFinished, &now
			o.SetStatusOf(onAir, dbo4qnastage.StatusOfFinished)
			openUpdates = append(openUpdates, set(dbo4qnastage.StatusOfFinished, dbo4qnastage.FieldStatusOf, onAir))
		}
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		if err := write(ctx, tx, cRec.Key(), set(c.Current, dbo4qnastage.FieldCurrent), set(c.Rev, dbo4qnastage.FieldRev), set(now, dbo4qnastage.FieldAiredAt)); err != nil {
			return err
		}
		if prev != nil {
			if err := write(ctx, tx, prevRec.Key(), set(prev.Status, dbo4qnastage.FieldStatus), set(now, dbo4qnastage.FieldFinishedAt)); err != nil {
				return err
			}
		}
		if countClip != nil {
			if err := countClip(); err != nil {
				return err
			}
		}
		updates := []update.Update{set(q.Status, dbo4qnastage.FieldStatus), set(now, timeField)}
		if take != nil {
			updates = append(updates, set(take, dbo4qnastage.FieldLiveTake), set(true, dbo4qnastage.FieldSettlementDue))
		}
		return write(ctx, tx, qRec.Key(), updates...)
	})
	if err != nil {
		return nil, err
	}
	f.hintStreamQuestion(ctx, req.Show)
	return result, nil
}

// latest is t moved up to the latest of the recorded times bounds.
func latest(t time.Time, bounds ...*time.Time) time.Time {
	for _, b := range bounds {
		if b != nil && b.After(t) {
			t = *b
		}
	}
	return t
}

// liveTakeAt is take's time, or nil without a take.
func liveTakeAt(take *dbo4qnastage.QuestionLiveTake) *time.Time {
	if take == nil {
		return nil
	}
	return &take.At
}

// SetSubmissionsRequest asks T5 pause, reopen (open) or close. Rev is the
// controls revision the asker saw (the staff board's rev): a change applies
// only while the stored revision is still Rev, so a delayed repeat cannot
// undo a later decision of another host (A opens, its answer is lost, B
// pauses, A's repeat would open again: B's pause moved the revision). Open
// and paused alternate, so the state alone cannot tell this apart (ABA).
type SetSubmissionsRequest struct {
	Show        dal4qnastage.ShowRef
	Rev         int
	Submissions string
}

// checkSubmissionsChange checks a change's form: to open, paused or closed,
// from a revision that is not negative.
func checkSubmissionsChange(rev int, to string) error {
	switch to {
	case dbo4qnastage.SubmissionsOpen, dbo4qnastage.SubmissionsPaused, dbo4qnastage.SubmissionsClosed:
	default:
		return fmt.Errorf("%w: submissions can be open, paused or closed", ErrBadRequest)
	}
	if rev < 0 {
		return fmt.Errorf("%w: rev is the controls revision seen", ErrBadRequest)
	}
	return nil
}

// SetSubmissions is T5 pause, reopen and close (roles: host or organiser).
// Submissions go open and paused any number of times; closed is final
// (approved 2026-11-15). Paused and closed stop submissions only; voting
// stays open until End. A change bumps, reopen exactly like pause, and the
// stamp gets submissions. Asking for the current state writes nothing and
// answers it, whatever Rev (an exact repeat). Otherwise a stored revision
// other than Rev refuses the change (ErrStale), and a closed show refuses it
// (ErrInvalidState). The revision moves with every change of the controls:
// submissions, present, finish, hide on air (Appendix T).
func (f *Facade) SetSubmissions(ctx context.Context, caller Caller, req SetSubmissionsRequest) (*dbo4qnastage.ControlsDbo, error) {
	if err := validateShow(req.Show); err != nil {
		return nil, err
	}
	if err := checkSubmissionsChange(req.Rev, req.Submissions); err != nil {
		return nil, err
	}
	call, err := f.newStaffCall(ctx, req.Show, caller, levelHost)
	if err != nil {
		return nil, err
	}
	var result *dbo4qnastage.ControlsDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := call.recheck(); err != nil {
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
		if c.Submissions == dbo4qnastage.SubmissionsClosed {
			return ErrInvalidState
		}
		if c.Rev != req.Rev {
			return ErrStale
		}
		if err := call.admit(actionToken(req.Show, "submissions", strconv.Itoa(req.Rev), req.Submissions)); err != nil {
			return err
		}
		c.Submissions = req.Submissions
		c.Rev++
		openUpdates, err := bump(ctx, tx, o, f.clock(), false, set(c.Submissions, dbo4qnastage.FieldSubmissions))
		if err != nil {
			return err
		}
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		return write(ctx, tx, cRec.Key(), set(c.Submissions, dbo4qnastage.FieldSubmissions), set(c.Rev, dbo4qnastage.FieldRev))
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
