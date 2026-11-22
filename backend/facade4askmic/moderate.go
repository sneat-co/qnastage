package facade4askmic

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askmic/backend/const4askmic"
	"github.com/sneat-co/askmic/backend/dal4askmic"
	"github.com/sneat-co/askmic/backend/dbo4askmic"
)

// QuestionRequest names one question of a show.
type QuestionRequest struct {
	Show       dal4askmic.ShowRef
	QuestionID string
	// ClipTag and StillTag are the store tags the moderator's card loaded:
	// approving a video question refuses other files (V7).
	ClipTag, StillTag string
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

// staffPreamble is every question staff command's check before its
// transaction: the request and the role (Appendix B). The one-a-second limit
// runs inside the transaction, after the step's retry check.
func (f *Facade) staffPreamble(ctx context.Context, caller Caller, req QuestionRequest, need staffLevel) (*staffCall, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}
	return f.newStaffCall(ctx, req.Show, caller, need)
}

// getQuestion reads Q(q), answering ErrQuestionNotFound when it is missing.
func getQuestion(ctx context.Context, tx dal.Getter, req QuestionRequest) (*dbo4askmic.QuestionDbo, record.Record, error) {
	q := new(dbo4askmic.QuestionDbo)
	rec := record.NewRecordWithData(dal4askmic.NewQuestionKey(req.Show, req.QuestionID), q)
	return q, rec, mustGet(ctx, tx, rec, ErrQuestionNotFound)
}

// getControls reads C, before or after End.
func getControls(ctx context.Context, tx dal.Getter, show dal4askmic.ShowRef) (*dbo4askmic.ControlsDbo, record.Record, error) {
	c := new(dbo4askmic.ControlsDbo)
	rec := record.NewRecordWithData(dal4askmic.NewControlsKey(show), c)
	if err := mustGet(ctx, tx, rec, ErrShowNotFound); err != nil {
		return nil, nil, err
	}
	return c, rec, nil
}

// getRunningControls reads C and refuses after End (ErrShowEnded), then, when
// submissions are closed, refuses a cancelled show (refuseCancelled). The
// cancel closes submissions in its transaction, and closed is final, so a
// show whose submissions are open or paused is not cancelled and pays no
// read more.
func getRunningControls(ctx context.Context, tx dal.Getter, show dal4askmic.ShowRef) (*dbo4askmic.ControlsDbo, record.Record, error) {
	c, rec, err := getControls(ctx, tx, show)
	if err != nil {
		return nil, nil, err
	}
	if c.Ended() {
		return nil, nil, ErrShowEnded
	}
	if c.Submissions == dbo4askmic.SubmissionsClosed {
		if err := refuseCancelled(ctx, tx, show); err != nil {
			return nil, nil, err
		}
	}
	return c, rec, nil
}

// refuseCancelled reads S and refuses a cancelled show (ErrInvalidState):
// the coordinator's ruling of 2026-11-15 (docs/slice8-plan.md), the staff
// steps that read running controls are refused on a cancelled show and write
// nothing (hide is not: the owner's T4b). Closed submissions on C do not tell
// a cancel from a host's close, so the show is read: 1 read more, only then.
func refuseCancelled(ctx context.Context, tx dal.Getter, show dal4askmic.ShowRef) error {
	s := new(dbo4askmic.ShowDbo)
	if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askmic.NewShowKey(show), s), ErrShowNotFound); err != nil {
		return err
	}
	if s.State == dbo4askmic.ShowStateCancelled {
		return fmt.Errorf("%w: the show was cancelled", ErrInvalidState)
	}
	return nil
}

func getOpen(ctx context.Context, tx dal.Getter, show dal4askmic.ShowRef) (*dbo4askmic.OpenDbo, record.Record, error) {
	o := new(dbo4askmic.OpenDbo)
	rec := record.NewRecordWithData(dal4askmic.NewOpenKey(show), o)
	if err := mustGet(ctx, tx, rec, ErrShowNotFound); err != nil {
		return nil, nil, err
	}
	return o, rec, nil
}

// ApproveQuestion is T3 (roles: moderator or above). It appends the entry to
// open, and when open then holds 100 entries the same transaction writes them
// as closed page k. It bumps. A question no longer pending (a retry, or a
// question its author removed) returns with its status, writing nothing.
func (f *Facade) ApproveQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askmic.QuestionDbo, error) {
	call, err := f.staffPreamble(ctx, caller, req, levelModerator)
	if err != nil {
		return nil, err
	}
	var result *dbo4askmic.QuestionDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := call.recheck(); err != nil {
			return err
		}
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		if q.Status != dbo4askmic.QuestionPending {
			return nil // no longer pending: its status is the answer
		}
		if err := call.admit(actionToken(req.Show, "approve", req.QuestionID)); err != nil {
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
		if o.NextNumber > const4askmic.ApprovedQuestionsPerShow {
			return ErrListFull
		}
		now := f.clock()
		number := o.NextNumber
		q.Status, q.Number = dbo4askmic.QuestionApproved, &number
		q.Decided = &dbo4askmic.Decided{By: caller.UserID, At: now, Action: dbo4askmic.ActionApprove}
		delete(author.Pending, req.QuestionID)
		pUpdates := append([]update.Update{update.DeleteByFieldPath(dbo4askmic.FieldPending, req.QuestionID)},
			setMine(author, req.QuestionID, dbo4askmic.QuestionApproved)...)
		entry := dbo4askmic.Entry{ID: req.QuestionID, N: number, Text: q.Text, Name: q.Author.DisplayName, At: &now}
		qVideo, err := f.approveVideo(ctx, tx, req, q, &entry)
		if err != nil {
			return err
		}
		o.NextNumber++
		o.Entries = append(o.Entries, entry)
		openUpdates, err := bump(ctx, tx, o, now, false)
		if err != nil {
			return err
		}
		if len(o.Entries) == const4askmic.EntriesPerPage {
			k := o.Page
			page := &dbo4askmic.PageDbo{Entries: o.Entries, ChangedAt: o.V}
			if err := tx.Insert(ctx, record.NewRecordWithData(dal4askmic.NewPageKey(req.Show, k), page)); err != nil {
				return err
			}
			o.SetPageChangedAt(strconv.Itoa(k), o.V)
			o.Entries = []dbo4askmic.Entry{}
			o.Page = k + 1
			openUpdates = append(openUpdates,
				set(o.V, dbo4askmic.FieldPageChangedAt, strconv.Itoa(k)),
				set(o.Page, dbo4askmic.FieldPage))
		}
		openUpdates = append(openUpdates, set(o.NextNumber, dbo4askmic.FieldNextNumber), set(o.Entries, dbo4askmic.FieldEntries))
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		if err := write(ctx, tx, qRec.Key(), append([]update.Update{
			set(q.Status, dbo4askmic.FieldStatus), set(q.Number, dbo4askmic.FieldNumber), set(q.Decided, dbo4askmic.FieldDecided)}, qVideo...)...); err != nil {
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
func (f *Facade) RejectQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askmic.QuestionDbo, error) {
	call, err := f.staffPreamble(ctx, caller, req, levelModerator)
	if err != nil {
		return nil, err
	}
	var result *dbo4askmic.QuestionDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := call.recheck(); err != nil {
			return err
		}
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		if q.Status != dbo4askmic.QuestionPending {
			return nil
		}
		if err := call.admit(actionToken(req.Show, "reject", req.QuestionID)); err != nil {
			return err
		}
		if _, _, err := getRunningControls(ctx, tx, req.Show); err != nil {
			return err
		}
		author, pRec, err := getAuthor(ctx, tx, req.Show, q.Author.UserID)
		if err != nil {
			return err
		}
		q.Status = dbo4askmic.QuestionRejected
		q.Decided = &dbo4askmic.Decided{By: caller.UserID, At: f.clock(), Action: dbo4askmic.ActionReject}
		delete(author.Pending, req.QuestionID)
		pUpdates := append([]update.Update{update.DeleteByFieldPath(dbo4askmic.FieldPending, req.QuestionID)},
			setMine(author, req.QuestionID, dbo4askmic.QuestionRejected)...)
		s, err := videoShowOf(ctx, tx, req.Show, q)
		if err != nil {
			return err
		}
		qVideo, err := f.freeVideo(ctx, tx, req.Show, q, s, videoFree{held: true, waiting: true, purge: true})
		if err != nil {
			return err
		}
		if err := write(ctx, tx, qRec.Key(), append([]update.Update{set(q.Status, dbo4askmic.FieldStatus), set(q.Decided, dbo4askmic.FieldDecided)}, qVideo...)...); err != nil {
			return err
		}
		return write(ctx, tx, pRec.Key(), pUpdates...)
	})
	if err != nil {
		return nil, err
	}
	return result, f.purgeAfter(ctx, req.Show, req.QuestionID, result)
}

// closedPageOf reads page-k when the question sits on a closed page.
func closedPageOf(ctx context.Context, tx dal.Getter, show dal4askmic.ShowRef, o *dbo4askmic.OpenDbo, q *dbo4askmic.QuestionDbo) (*dbo4askmic.PageDbo, record.Record, int, error) {
	if q.Number == nil || pageOf(*q.Number) >= o.Page {
		return nil, nil, 0, nil
	}
	k := pageOf(*q.Number)
	page := new(dbo4askmic.PageDbo)
	rec := record.NewRecordWithData(dal4askmic.NewPageKey(show, k), page)
	if err := tx.Get(ctx, rec); err != nil {
		return nil, nil, 0, err
	}
	return page, rec, k, nil
}

// stripEntry rewrites the entry for q in entries; it reports whether that
// changed the entry. Stripping an entry already stripped (a repeated
// removal) changes nothing public, so the caller does not bump.
func stripEntry(entries []dbo4askmic.Entry, q string, strip func(*dbo4askmic.Entry)) bool {
	for i := range entries {
		if entries[i].ID == q {
			before := entries[i]
			strip(&entries[i])
			return entries[i] != before
		}
	}
	return false
}

func hideEntry(e *dbo4askmic.Entry) {
	*e = dbo4askmic.Entry{ID: e.ID, N: e.N, Hidden: true}
}

func removeEntryText(e *dbo4askmic.Entry) {
	e.Text, e.Name = dbo4askmic.RemovedText, ""
	e.Src, e.AI, e.Clip, e.Sec = "", "", "", 0 // V11: the clip and the AI's text leave with the text
}

// stripText is the shared part of T4b and T4c, after every read: it strips
// q's entry in open or in its closed page and, when that changed the public
// entry, bumps with removedAt = the new v (rule S1) and sets the page's changedAt
// and open.pageChangedAt[k] to it, in the step's transaction. It returns
// open's updates for the caller to add its own to; none when nothing public
// changed. stampFields are the step's other public fields for the stamp, in
// the same single bump.
func stripText(ctx context.Context, tx dal.ReadwriteTransaction, q string, o *dbo4askmic.OpenDbo,
	page *dbo4askmic.PageDbo, pageRec record.Record, k int, strip func(*dbo4askmic.Entry), now time.Time, stampFields ...update.Update) ([]update.Update, error) {
	inOpen := stripEntry(o.Entries, q, strip)
	inPage := page != nil && stripEntry(page.Entries, q, strip)
	if !inOpen && !inPage {
		return nil, nil
	}
	openUpdates, err := bump(ctx, tx, o, now, true, stampFields...)
	if err != nil {
		return nil, err
	}
	if inOpen {
		openUpdates = append(openUpdates, set(o.Entries, dbo4askmic.FieldEntries))
	}
	if inPage {
		page.ChangedAt = o.V
		o.SetPageChangedAt(strconv.Itoa(k), o.V)
		openUpdates = append(openUpdates, set(o.V, dbo4askmic.FieldPageChangedAt, strconv.Itoa(k)))
		if err := write(ctx, tx, pageRec.Key(), set(page.Entries, dbo4askmic.FieldEntries), set(page.ChangedAt, dbo4askmic.FieldChangedAt)); err != nil {
			return nil, err
		}
	}
	return openUpdates, nil
}

// HideQuestion is T4b (roles), extended as approved 2026-11-15: a moderator
// hides a question in any public state, approved, on air (presenting) or
// answered (finished). A waiting question is not public: there the action is
// reject (ErrInvalidState), as for a rejected or withdrawn question, which
// was never public. The place and number stay; text and name leave
// open or the closed page in this transaction, which also sets removedAt.
// The question record keeps its text for moderation. Hiding the question on
// air takes it off air in the same transaction and the same single bump:
// C.current and O.current and the stamp's current are cleared and C.rev goes
// up. Hide also works after End, before and after the count (the owner,
// 2026-11-15; the sheet's update is pending): it bumps and strips as during
// the show, so the public page drops the text within the same bound, and it
// changes nothing else: not the show record (its usage), not the stamp's
// state or submissions, not the controls' closed submissions and voting. A
// hidden question still counts as asked and approved, and its votes count,
// so the count gives the same usage whether or not it was hidden.
func (f *Facade) HideQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askmic.QuestionDbo, error) {
	call, err := f.staffPreamble(ctx, caller, req, levelModerator)
	if err != nil {
		return nil, err
	}
	var result *dbo4askmic.QuestionDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := call.recheck(); err != nil {
			return err
		}
		q, qRec, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		result = q
		switch q.Status {
		case dbo4askmic.QuestionHidden:
			return nil
		case dbo4askmic.QuestionApproved, dbo4askmic.QuestionPresenting, dbo4askmic.QuestionFinished:
		default:
			return ErrInvalidState
		}
		if err := call.admit(actionToken(req.Show, "hide", req.QuestionID)); err != nil {
			return err
		}
		// Also after End and on a cancelled show: the owner, T4b (2026-11-15),
		// "a moderator can hide anything at any time" (docs/slice8-plan.md).
		c, cRec, err := getControls(ctx, tx, req.Show)
		if err != nil {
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
		s, err := videoShowOf(ctx, tx, req.Show, q)
		if err != nil {
			return err
		}
		now := f.clock()
		onAir := dbo4askmic.Value(c.Current) == req.QuestionID
		var stampFields []update.Update
		if onAir {
			c.Current, o.Current = nil, nil
			c.Rev++
			stampFields = append(stampFields, set(o.Current, dbo4askmic.FieldCurrent))
		}
		q.Status = dbo4askmic.QuestionHidden
		q.Decided = &dbo4askmic.Decided{By: caller.UserID, At: now, Action: dbo4askmic.ActionHide}
		pUpdates := setMine(author, req.QuestionID, dbo4askmic.QuestionHidden)
		o.SetStatusOf(req.QuestionID, dbo4askmic.StatusOfHidden)
		openUpdates, err := stripText(ctx, tx, req.QuestionID, o, page, pageRec, k, hideEntry, now, stampFields...)
		if err != nil {
			return err
		}
		if len(openUpdates) == 0 { // a public question's entry always has text
			return fmt.Errorf("askmic: public question %s has no public entry", req.QuestionID)
		}
		openUpdates = append(openUpdates, set(dbo4askmic.StatusOfHidden, dbo4askmic.FieldStatusOf, req.QuestionID))
		purge := s != nil && s.State == dbo4askmic.ShowStateEnded && s.Usage != nil
		qVideo, err := f.freeVideo(ctx, tx, req.Show, q, s, videoFree{held: true, purge: purge})
		if err != nil {
			return err
		}
		if onAir {
			openUpdates = append(openUpdates, set(o.Current, dbo4askmic.FieldCurrent))
		}
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		if onAir {
			if err := write(ctx, tx, cRec.Key(), set(c.Current, dbo4askmic.FieldCurrent), set(c.Rev, dbo4askmic.FieldRev)); err != nil {
				return err
			}
		}
		if err := write(ctx, tx, qRec.Key(), append([]update.Update{set(q.Status, dbo4askmic.FieldStatus), set(q.Decided, dbo4askmic.FieldDecided)}, qVideo...)...); err != nil {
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
//   - Waiting: the question becomes withdrawn (the owner, 2026-11-15; before
//     that it became rejected), decided by its author, so it leaves the
//     moderation queue, cannot be approved, and frees its waiting place
//     (mine.q = withdrawn). Its waiting text is erased from the person
//     record in the same transaction (the owner, 2026-11-15: erase at
//     once); mine.q keeps only the fact, so the own list shows the entry
//     as withdrawn, without text (docs/slice3-plan.md, D). Nothing public
//     changes: no bump.
//   - Withdrawn, rejected or hidden: only the question record changes; no
//     bump. A repeat answers withdrawn again.
//   - Approved, presenting or finished: the entry's text and name are
//     replaced in open or its closed page, in this transaction, which bumps
//     and sets removedAt.
func (f *Facade) RemoveOwnQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askmic.QuestionDbo, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	// Removal has no retry lookup, so the limiter token names this call: the
	// same removal requested again in the same second is refused. The
	// transaction's own retries pass through the call's admission.
	token := actionToken(req.Show, "remove", req.QuestionID, strconv.FormatUint(f.calls.Add(1), 10))
	var result *dbo4askmic.QuestionDbo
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
		s, err := videoShowOf(ctx, tx, req.Show, q)
		if err != nil {
			return err
		}
		now := f.clock()
		var openUpdates []update.Update
		var oRec record.Record
		switch q.Status {
		case dbo4askmic.QuestionApproved, dbo4askmic.QuestionPresenting, dbo4askmic.QuestionFinished:
			var o *dbo4askmic.OpenDbo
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
		held := q.Status == dbo4askmic.QuestionPending || q.Status == dbo4askmic.QuestionApproved ||
			q.Status == dbo4askmic.QuestionPresenting || q.Status == dbo4askmic.QuestionFinished
		qVideo, err := f.freeVideo(ctx, tx, req.Show, q, s, videoFree{held: held, waiting: q.Status == dbo4askmic.QuestionPending, purge: true, dropAI: true})
		if err != nil {
			return err
		}
		q.Text, q.Author.DisplayName = dbo4askmic.RemovedText, ""
		qUpdates := append([]update.Update{set(q.Text, dbo4askmic.FieldText), set("", dbo4askmic.FieldAuthor, dbo4askmic.FieldDisplayName)}, qVideo...)
		wasWaiting := q.Status == dbo4askmic.QuestionPending
		if wasWaiting {
			q.Status = dbo4askmic.QuestionWithdrawn
			q.Decided = &dbo4askmic.Decided{By: caller.UserID, At: now, Action: dbo4askmic.ActionReject}
			qUpdates = append(qUpdates, set(q.Status, dbo4askmic.FieldStatus), set(q.Decided, dbo4askmic.FieldDecided))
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
			return write(ctx, tx, dal4askmic.NewPersonKey(req.Show, caller.UserID),
				update.DeleteByFieldPath(dbo4askmic.FieldPending, req.QuestionID),
				set(dbo4askmic.QuestionWithdrawn, dbo4askmic.FieldMine, req.QuestionID))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, f.purgeAfter(ctx, req.Show, req.QuestionID, result)
}
