package facade4askstage

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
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

// staffPreamble is every staff command's check before its transaction: the
// request and the role (Appendix B). The one-a-second limit runs inside the
// transaction, after the step's retry check.
func (f *Facade) staffPreamble(ctx context.Context, caller Caller, req QuestionRequest, need staffLevel) error {
	if err := req.validate(); err != nil {
		return err
	}
	return f.authorize(ctx, req.Show, caller, need)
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
// as closed page k. It bumps. A question no longer pending (a retry, or a
// question its author removed) returns with its status, writing nothing.
func (f *Facade) ApproveQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	if err := f.staffPreamble(ctx, caller, req, levelModerator); err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	var adm admission // the limit admits this call once, not each attempt
	callCtx := ctx    // the role is checked with the call's context, not the transaction's
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := f.recheck(callCtx, &adm, req.Show, caller, levelModerator); err != nil {
			return err
		}
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		if q.Status != dbo4askstage.QuestionPending {
			return nil // no longer pending: its status is the answer
		}
		if err := f.admit(&adm, caller.UserID, "approve:"+req.QuestionID); err != nil {
			return err
		}
		if _, _, err := getRunningControls(ctx, tx, req.Show); err != nil {
			return err
		}
		author, pRec, err := getAuthor(ctx, tx, req.Show, q.Author.UserID)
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
		now := f.clock()
		number := o.NextNumber
		q.Status, q.Number = dbo4askstage.QuestionApproved, &number
		q.Decided = &dbo4askstage.Decided{By: caller.UserID, At: now, Action: dbo4askstage.ActionApprove}
		delete(author.Pending, req.QuestionID)
		pUpdates := append([]update.Update{update.DeleteByFieldPath(dbo4askstage.FieldPending, req.QuestionID)},
			setMine(author, req.QuestionID, dbo4askstage.QuestionApproved)...)
		o.NextNumber++
		o.Entries = append(o.Entries, dbo4askstage.Entry{ID: req.QuestionID, N: number, Text: q.Text, Name: q.Author.DisplayName, At: &now})
		openUpdates, err := bump(ctx, tx, o, now, false)
		if err != nil {
			return err
		}
		if len(o.Entries) == const4askstage.EntriesPerPage {
			k := o.Page
			page := &dbo4askstage.PageDbo{Entries: o.Entries, ChangedAt: o.V}
			if err := tx.Insert(ctx, record.NewRecordWithData(dal4askstage.NewPageKey(req.Show, k), page)); err != nil {
				return err
			}
			o.SetPageChangedAt(strconv.Itoa(k), o.V)
			o.Entries = []dbo4askstage.Entry{}
			o.Page = k + 1
			openUpdates = append(openUpdates,
				set(o.V, dbo4askstage.FieldPageChangedAt, strconv.Itoa(k)),
				set(o.Page, dbo4askstage.FieldPage))
		}
		openUpdates = append(openUpdates, set(o.NextNumber, dbo4askstage.FieldNextNumber), set(o.Entries, dbo4askstage.FieldEntries))
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		if err := write(ctx, tx, qRec.Key(),
			set(q.Status, dbo4askstage.FieldStatus), set(q.Number, dbo4askstage.FieldNumber), set(q.Decided, dbo4askstage.FieldDecided)); err != nil {
			return err
		}
		return write(ctx, tx, pRec.Key(), pUpdates...)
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
	var adm admission // the limit admits this call once, not each attempt
	callCtx := ctx    // the role is checked with the call's context, not the transaction's
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := f.recheck(callCtx, &adm, req.Show, caller, levelModerator); err != nil {
			return err
		}
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		if q.Status != dbo4askstage.QuestionPending {
			return nil
		}
		if err := f.admit(&adm, caller.UserID, "reject:"+req.QuestionID); err != nil {
			return err
		}
		if _, _, err := getRunningControls(ctx, tx, req.Show); err != nil {
			return err
		}
		author, pRec, err := getAuthor(ctx, tx, req.Show, q.Author.UserID)
		if err != nil {
			return err
		}
		q.Status = dbo4askstage.QuestionRejected
		q.Decided = &dbo4askstage.Decided{By: caller.UserID, At: f.clock(), Action: dbo4askstage.ActionReject}
		delete(author.Pending, req.QuestionID)
		pUpdates := append([]update.Update{update.DeleteByFieldPath(dbo4askstage.FieldPending, req.QuestionID)},
			setMine(author, req.QuestionID, dbo4askstage.QuestionRejected)...)
		if err := write(ctx, tx, qRec.Key(), set(q.Status, dbo4askstage.FieldStatus), set(q.Decided, dbo4askstage.FieldDecided)); err != nil {
			return err
		}
		return write(ctx, tx, pRec.Key(), pUpdates...)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// closedPageOf reads page-k when the question sits on a closed page.
func closedPageOf(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef, o *dbo4askstage.OpenDbo, q *dbo4askstage.QuestionDbo) (*dbo4askstage.PageDbo, record.Record, int, error) {
	if q.Number == nil || pageOf(*q.Number) >= o.Page {
		return nil, nil, 0, nil
	}
	k := pageOf(*q.Number)
	page := new(dbo4askstage.PageDbo)
	rec := record.NewRecordWithData(dal4askstage.NewPageKey(show, k), page)
	if err := tx.Get(ctx, rec); err != nil {
		return nil, nil, 0, err
	}
	return page, rec, k, nil
}

// stripEntry rewrites the entry for q in entries; it reports whether that
// changed the entry. Stripping an entry already stripped (a repeated
// removal) changes nothing public, so the caller does not bump.
func stripEntry(entries []dbo4askstage.Entry, q string, strip func(*dbo4askstage.Entry)) bool {
	for i := range entries {
		if entries[i].ID == q {
			before := entries[i]
			strip(&entries[i])
			return entries[i] != before
		}
	}
	return false
}

func hideEntry(e *dbo4askstage.Entry) {
	*e = dbo4askstage.Entry{ID: e.ID, N: e.N, Hidden: true}
}

func removeEntryText(e *dbo4askstage.Entry) {
	e.Text, e.Name = dbo4askstage.RemovedText, ""
}

// stripText is the shared part of T4b and T4c, after every read: it strips
// q's entry in open or in its closed page and, when that changed the public
// entry, bumps with removedAt = the new v (rule S1) and sets the page's changedAt
// and open.pageChangedAt[k] to it, in the step's transaction. It returns
// open's updates for the caller to add its own to; none when nothing public
// changed.
func stripText(ctx context.Context, tx dal.ReadwriteTransaction, q string, o *dbo4askstage.OpenDbo,
	page *dbo4askstage.PageDbo, pageRec record.Record, k int, strip func(*dbo4askstage.Entry), now time.Time) ([]update.Update, error) {
	inOpen := stripEntry(o.Entries, q, strip)
	inPage := page != nil && stripEntry(page.Entries, q, strip)
	if !inOpen && !inPage {
		return nil, nil
	}
	openUpdates, err := bump(ctx, tx, o, now, true)
	if err != nil {
		return nil, err
	}
	if inOpen {
		openUpdates = append(openUpdates, set(o.Entries, dbo4askstage.FieldEntries))
	}
	if inPage {
		page.ChangedAt = o.V
		o.SetPageChangedAt(strconv.Itoa(k), o.V)
		openUpdates = append(openUpdates, set(o.V, dbo4askstage.FieldPageChangedAt, strconv.Itoa(k)))
		if err := write(ctx, tx, pageRec.Key(), set(page.Entries, dbo4askstage.FieldEntries), set(page.ChangedAt, dbo4askstage.FieldChangedAt)); err != nil {
			return nil, err
		}
	}
	return openUpdates, nil
}

// HideQuestion is T4b (roles), as the approved sheet words it: "Hide an
// approved question". A presenting or finished question is refused with
// ErrOnlyApprovedHidden: extending T4b to them is an open question to the
// owner (revision 13, "Also to ask"). The place and number stay; text and
// name leave open and the closed page in this transaction, which also sets
// removedAt. The question record keeps its text for moderation. It bumps.
func (f *Facade) HideQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	if err := f.staffPreamble(ctx, caller, req, levelModerator); err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	var adm admission // the limit admits this call once, not each attempt
	callCtx := ctx    // the role is checked with the call's context, not the transaction's
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := f.recheck(callCtx, &adm, req.Show, caller, levelModerator); err != nil {
			return err
		}
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		switch q.Status {
		case dbo4askstage.QuestionHidden:
			return nil
		case dbo4askstage.QuestionApproved:
		case dbo4askstage.QuestionPresenting, dbo4askstage.QuestionFinished:
			return ErrOnlyApprovedHidden
		default:
			return ErrInvalidState
		}
		if err := f.admit(&adm, caller.UserID, "hide:"+req.QuestionID); err != nil {
			return err
		}
		if _, _, err := getRunningControls(ctx, tx, req.Show); err != nil {
			return err
		}
		author, pRec, err := getAuthor(ctx, tx, req.Show, q.Author.UserID)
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
		now := f.clock()
		q.Status = dbo4askstage.QuestionHidden
		q.Decided = &dbo4askstage.Decided{By: caller.UserID, At: now, Action: dbo4askstage.ActionHide}
		pUpdates := setMine(author, req.QuestionID, dbo4askstage.QuestionHidden)
		o.SetStatusOf(req.QuestionID, dbo4askstage.StatusOfHidden)
		openUpdates, err := stripText(ctx, tx, req.QuestionID, o, page, pageRec, k, hideEntry, now)
		if err != nil {
			return err
		}
		if len(openUpdates) == 0 { // an approved question's entry always has text
			return fmt.Errorf("askstage: approved question %s has no public entry", req.QuestionID)
		}
		openUpdates = append(openUpdates, set(dbo4askstage.StatusOfHidden, dbo4askstage.FieldStatusOf, req.QuestionID))
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		if err := write(ctx, tx, qRec.Key(), set(q.Status, dbo4askstage.FieldStatus), set(q.Decided, dbo4askstage.FieldDecided)); err != nil {
			return err
		}
		return write(ctx, tx, pRec.Key(), pUpdates...)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RemoveOwnQuestion is T4c: the author removes their own question, at any
// time, also after End. The question's text is replaced by "removed at the
// author's request" and its display name blanked. Removal is never decided
// from the text (a question may be submitted with exactly that text): it is
// always applied to the question record, and the list bumps only when the
// public entry changed, so a repeat changes nothing public and does not bump.
//
//   - Waiting: the question becomes rejected, decided by its author, so it
//     leaves the moderation queue, cannot be approved, and frees its waiting
//     place (mine.q = rejected). Its waiting text stays on the person record,
//     as the sheet's removal table says ("kept"). Nothing public changes: no
//     bump.
//   - Rejected or hidden: only the question record changes; no bump.
//   - Approved, presenting or finished: the entry's text and name are
//     replaced in open or its closed page, in this transaction, which bumps
//     and sets removedAt.
func (f *Facade) RemoveOwnQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	// Removal has no retry lookup, so the limiter token names this call: the
	// same removal requested again in the same second is refused. The
	// transaction's own retries pass through the call's admission.
	token := "remove:" + req.QuestionID + ":" + strconv.FormatUint(f.calls.Add(1), 10)
	var result *dbo4askstage.QuestionDbo
	var adm admission // the limit admits this call once, not each attempt
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		if q.Author.UserID != caller.UserID {
			return ErrForbidden
		}
		result = q
		if err := f.admit(&adm, caller.UserID, token); err != nil {
			return err
		}
		now := f.clock()
		var openUpdates []update.Update
		var oRec record.Record
		switch q.Status {
		case dbo4askstage.QuestionApproved, dbo4askstage.QuestionPresenting, dbo4askstage.QuestionFinished:
			var o *dbo4askstage.OpenDbo
			if o, oRec, err = getOpen(ctx, tx, req.Show); err != nil {
				return err
			}
			page, pageRec, k, err := closedPageOf(ctx, tx, req.Show, o, q)
			if err != nil {
				return err
			}
			if openUpdates, err = stripText(ctx, tx, req.QuestionID, o, page, pageRec, k, removeEntryText, now); err != nil {
				return err
			}
		}
		q.Text, q.Author.DisplayName = dbo4askstage.RemovedText, ""
		qUpdates := []update.Update{set(q.Text, dbo4askstage.FieldText), set("", dbo4askstage.FieldAuthor, dbo4askstage.FieldDisplayName)}
		wasWaiting := q.Status == dbo4askstage.QuestionPending
		if wasWaiting {
			q.Status = dbo4askstage.QuestionRejected
			q.Decided = &dbo4askstage.Decided{By: caller.UserID, At: now, Action: dbo4askstage.ActionReject}
			qUpdates = append(qUpdates, set(q.Status, dbo4askstage.FieldStatus), set(q.Decided, dbo4askstage.FieldDecided))
		}
		if len(openUpdates) > 0 {
			if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
				return err
			}
		}
		if err := write(ctx, tx, qRec.Key(), qUpdates...); err != nil {
			return err
		}
		if wasWaiting { // the author's record exists: T1 wrote it with Q
			return write(ctx, tx, dal4askstage.NewPersonKey(req.Show, caller.UserID),
				set(dbo4askstage.QuestionRejected, dbo4askstage.FieldMine, req.QuestionID))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
