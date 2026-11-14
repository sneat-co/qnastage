package facade4askstage

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// QuestionRequest names one question of a show.
type QuestionRequest struct {
	Show       dal4askstage.ShowRef
	QuestionID string
}

func (r QuestionRequest) validate() error {
	if err := validateShow(r.Show); err != nil {
		return err
	}
	if r.QuestionID == "" {
		return fmt.Errorf("%w: questionID is required", ErrBadRequest)
	}
	return nil
}

// staffPreamble is every staff command's check before its transaction:
// the request, the role (Appendix B) and one action a second.
func (f *Facade) staffPreamble(ctx context.Context, caller Caller, req QuestionRequest, need staffLevel) error {
	if err := req.validate(); err != nil {
		return err
	}
	if err := f.authorize(ctx, req.Show, caller, need); err != nil {
		return err
	}
	return f.limiter.allow(caller.UserID, f.clock())
}

// getQuestion reads Q(q), answering ErrQuestionNotFound when it is missing.
func getQuestion(ctx context.Context, tx dal.Getter, req QuestionRequest) (*dbo4askstage.QuestionDbo, record.Record, error) {
	q := new(dbo4askstage.QuestionDbo)
	rec := record.NewRecordWithData(dal4askstage.NewQuestionKey(req.Show, req.QuestionID), q)
	return q, rec, mustGet(ctx, tx, rec, ErrQuestionNotFound)
}

// getRunningControls reads C and refuses after End.
func getRunningControls(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef) (*dbo4askstage.ControlsDbo, record.Record, error) {
	c := new(dbo4askstage.ControlsDbo)
	rec := record.NewRecordWithData(dal4askstage.NewControlsKey(show), c)
	if err := mustGet(ctx, tx, rec, ErrShowNotFound); err != nil {
		return nil, nil, err
	}
	if c.Ended() {
		return nil, nil, ErrShowEnded
	}
	return c, rec, nil
}

func getOpen(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef) (*dbo4askstage.OpenDbo, record.Record, error) {
	o := new(dbo4askstage.OpenDbo)
	rec := record.NewRecordWithData(dal4askstage.NewOpenKey(show), o)
	if err := mustGet(ctx, tx, rec, ErrShowNotFound); err != nil {
		return nil, nil, err
	}
	return o, rec, nil
}

// ApproveQuestion is T3 (roles: moderator or above). It appends the entry to
// open, and when open then holds 100 entries the same transaction writes them
// as closed page k. It bumps.
func (f *Facade) ApproveQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	if err := f.staffPreamble(ctx, caller, req, levelModerator); err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		if q.Status != dbo4askstage.QuestionPending {
			return nil // no longer pending: its status is the answer
		}
		if _, _, err := getRunningControls(ctx, tx, req.Show); err != nil {
			return err
		}
		now := f.clock()
		author, pRec, err := getPerson(ctx, tx, req.Show, q.Author.UserID, now)
		if err != nil {
			return err
		}
		o, oRec, err := getOpen(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		if o.NextNumber > const4askstage.ApprovedQuestionsPerShow {
			return ErrListFull
		}
		q.Status, q.Number = dbo4askstage.QuestionApproved, o.NextNumber
		q.Decided = &dbo4askstage.Decided{By: caller.UserID, At: now, Action: dbo4askstage.ActionApprove}
		delete(author.Pending, req.QuestionID)
		setMine(author, req.QuestionID, dbo4askstage.QuestionApproved)
		o.NextNumber++
		o.Entries = append(o.Entries, dbo4askstage.Entry{ID: req.QuestionID, N: q.Number, Text: q.Text, Name: q.Author.DisplayName, At: &now})
		if err := bump(ctx, tx, o, now, false); err != nil {
			return err
		}
		if len(o.Entries) == const4askstage.EntriesPerPage {
			k := o.Page
			page := &dbo4askstage.PageDbo{Entries: o.Entries, ChangedAt: o.V}
			if err := tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewPageKey(req.Show, k), page)); err != nil {
				return err
			}
			o.SetPageChangedAt(strconv.Itoa(k), o.V)
			o.Entries = []dbo4askstage.Entry{}
			o.Page = k + 1
		}
		return setAll(ctx, tx, qRec, pRec, oRec)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RejectQuestion is T4 (roles): a waiting question is rejected and its
// waiting place freed. Nothing public changes, so it does not bump.
func (f *Facade) RejectQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	if err := f.staffPreamble(ctx, caller, req, levelModerator); err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		if q.Status != dbo4askstage.QuestionPending {
			return nil
		}
		if _, _, err := getRunningControls(ctx, tx, req.Show); err != nil {
			return err
		}
		now := f.clock()
		author, pRec, err := getPerson(ctx, tx, req.Show, q.Author.UserID, now)
		if err != nil {
			return err
		}
		q.Status = dbo4askstage.QuestionRejected
		q.Decided = &dbo4askstage.Decided{By: caller.UserID, At: now, Action: dbo4askstage.ActionReject}
		delete(author.Pending, req.QuestionID)
		setMine(author, req.QuestionID, dbo4askstage.QuestionRejected)
		return setAll(ctx, tx, qRec, pRec)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// closedPageOf reads page-k when the question sits on a closed page.
func closedPageOf(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef, o *dbo4askstage.OpenDbo, q *dbo4askstage.QuestionDbo) (*dbo4askstage.PageDbo, record.Record, int, error) {
	if q.Number == 0 || pageOf(q.Number) >= o.Page {
		return nil, nil, 0, nil
	}
	k := pageOf(q.Number)
	page := new(dbo4askstage.PageDbo)
	rec := record.NewRecordWithData(dal4askstage.NewPageKey(show, k), page)
	if err := tx.Get(ctx, rec); err != nil {
		return nil, nil, 0, err
	}
	return page, rec, k, nil
}

// stripEntry rewrites the entry for q in entries; it reports whether q was there.
func stripEntry(entries []dbo4askstage.Entry, q string, strip func(*dbo4askstage.Entry)) bool {
	for i := range entries {
		if entries[i].ID == q {
			strip(&entries[i])
			return true
		}
	}
	return false
}

func hideEntry(e *dbo4askstage.Entry) {
	*e = dbo4askstage.Entry{ID: e.ID, N: e.N, Hidden: true}
}

func removeEntryText(e *dbo4askstage.Entry) {
	if !e.Hidden {
		e.Text, e.Name = dbo4askstage.RemovedText, ""
	}
}

// stripTextTx is the shared part of T4b and T4c: in one transaction it
// strips the entry's text from open and from its closed page, bumps with
// removedAt = the new v (S1), and sets the page's changedAt and
// open.pageChangedAt[k] to it.
func stripTextTx(ctx context.Context, tx dal.ReadwriteTransaction, req QuestionRequest, o *dbo4askstage.OpenDbo, oRec record.Record,
	page *dbo4askstage.PageDbo, pageRec record.Record, k int, strip func(*dbo4askstage.Entry), now time.Time) error {
	stripEntry(o.Entries, req.QuestionID, strip)
	if err := bump(ctx, tx, o, now, true); err != nil {
		return err
	}
	if page != nil {
		stripEntry(page.Entries, req.QuestionID, strip)
		page.ChangedAt = o.V
		o.SetPageChangedAt(strconv.Itoa(k), o.V)
		if err := tx.Set(ctx, pageRec); err != nil {
			return err
		}
	}
	return tx.Set(ctx, oRec)
}

// HideQuestion is T4b (roles): an approved, presenting or finished question
// is hidden. Its place and number stay; its text and name leave open and its
// closed page in this transaction, which also sets removedAt. The question
// record keeps its text for moderation. It bumps.
func (f *Facade) HideQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	if err := f.staffPreamble(ctx, caller, req, levelModerator); err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		switch q.Status {
		case dbo4askstage.QuestionHidden:
			return nil
		case dbo4askstage.QuestionApproved, dbo4askstage.QuestionPresenting, dbo4askstage.QuestionFinished:
		default:
			return ErrInvalidState
		}
		if _, _, err := getRunningControls(ctx, tx, req.Show); err != nil {
			return err
		}
		now := f.clock()
		author, pRec, err := getPerson(ctx, tx, req.Show, q.Author.UserID, now)
		if err != nil {
			return err
		}
		o, oRec, err := getOpen(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		page, pageRec, k, err := closedPageOf(ctx, tx, req.Show, o, q)
		if err != nil {
			return err
		}
		q.Status = dbo4askstage.QuestionHidden
		q.Decided = &dbo4askstage.Decided{By: caller.UserID, At: now, Action: dbo4askstage.ActionHide}
		setMine(author, req.QuestionID, dbo4askstage.QuestionHidden)
		o.SetStatusOf(req.QuestionID, dbo4askstage.StatusOfHidden)
		if err := setAll(ctx, tx, qRec, pRec); err != nil {
			return err
		}
		return stripTextTx(ctx, tx, req, o, oRec, page, pageRec, k, hideEntry, now)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RemoveOwnQuestion is T4c: the author removes their own question, at any
// time, also after End. The text and display name are replaced by "removed
// at the author's request" in the question, open and its closed page, in
// this transaction, which also sets removedAt. It bumps. A repeat finds the
// text already replaced and writes nothing.
func (f *Facade) RemoveOwnQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	if err := f.limiter.allow(caller.UserID, f.clock()); err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		if q.Author.UserID != caller.UserID {
			return ErrForbidden
		}
		result = q
		if q.Text == dbo4askstage.RemovedText {
			return nil
		}
		o, oRec, err := getOpen(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		page, pageRec, k, err := closedPageOf(ctx, tx, req.Show, o, q)
		if err != nil {
			return err
		}
		q.Text, q.Author.DisplayName = dbo4askstage.RemovedText, ""
		if err := tx.Set(ctx, qRec); err != nil {
			return err
		}
		return stripTextTx(ctx, tx, req, o, oRec, page, pageRec, k, removeEntryText, f.clock())
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
