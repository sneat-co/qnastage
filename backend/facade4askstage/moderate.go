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
func getQuestion(ctx context.Context, tx dal.Getter, req QuestionRequest) (*dbo4askstage.QuestionDbo, record.Record, error) {
	q := new(dbo4askstage.QuestionDbo)
	rec := record.NewRecordWithData(dal4askstage.NewQuestionKey(req.Show, req.QuestionID), q)
	return q, rec, mustGet(ctx, tx, rec, ErrQuestionNotFound)
}

// getControls reads C, before or after End.
func getControls(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef) (*dbo4askstage.ControlsDbo, record.Record, error) {
	c := new(dbo4askstage.ControlsDbo)
	rec := record.NewRecordWithData(dal4askstage.NewControlsKey(show), c)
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
func getRunningControls(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef) (*dbo4askstage.ControlsDbo, record.Record, error) {
	c, rec, err := getControls(ctx, tx, show)
	if err != nil {
		return nil, nil, err
	}
	if c.Ended() {
		return nil, nil, ErrShowEnded
	}
	if c.Submissions == dbo4askstage.SubmissionsClosed {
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
func refuseCancelled(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef) error {
	s := new(dbo4askstage.ShowDbo)
	if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound); err != nil {
		return err
	}
	if s.State == dbo4askstage.ShowStateCancelled {
		return fmt.Errorf("%w: the show was cancelled", ErrInvalidState)
	}
	return nil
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
	call, err := f.staffPreamble(ctx, caller, req, levelModerator)
	if err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := call.recheck(); err != nil {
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
		entry := dbo4askstage.Entry{ID: req.QuestionID, N: number, Text: q.Text, Name: q.Author.DisplayName, At: &now}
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
		if err := write(ctx, tx, qRec.Key(), append([]update.Update{
			set(q.Status, dbo4askstage.FieldStatus), set(q.Number, dbo4askstage.FieldNumber), set(q.Decided, dbo4askstage.FieldDecided)}, qVideo...)...); err != nil {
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
	call, err := f.staffPreamble(ctx, caller, req, levelModerator)
	if err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := call.recheck(); err != nil {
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
		q.Status = dbo4askstage.QuestionRejected
		q.Decided = &dbo4askstage.Decided{By: caller.UserID, At: f.clock(), Action: dbo4askstage.ActionReject}
		delete(author.Pending, req.QuestionID)
		pUpdates := append([]update.Update{update.DeleteByFieldPath(dbo4askstage.FieldPending, req.QuestionID)},
			setMine(author, req.QuestionID, dbo4askstage.QuestionRejected)...)
		s, err := videoShowOf(ctx, tx, req.Show, q)
		if err != nil {
			return err
		}
		qVideo, err := f.freeVideo(ctx, tx, req.Show, q, s, videoFree{held: true, waiting: true, purge: true})
		if err != nil {
			return err
		}
		if err := write(ctx, tx, qRec.Key(), append([]update.Update{set(q.Status, dbo4askstage.FieldStatus), set(q.Decided, dbo4askstage.FieldDecided)}, qVideo...)...); err != nil {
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
	e.Src, e.AI, e.Clip, e.Sec = "", "", "", 0 // V11: the clip and the AI's text leave with the text
}

// stripText is the shared part of T4b and T4c, after every read: it strips
// q's entry in open or in its closed page and, when that changed the public
// entry, bumps with removedAt = the new v (rule S1) and sets the page's changedAt
// and open.pageChangedAt[k] to it, in the step's transaction. It returns
// open's updates for the caller to add its own to; none when nothing public
// changed. stampFields are the step's other public fields for the stamp, in
// the same single bump.
func stripText(ctx context.Context, tx dal.ReadwriteTransaction, q string, o *dbo4askstage.OpenDbo,
	page *dbo4askstage.PageDbo, pageRec record.Record, k int, strip func(*dbo4askstage.Entry), now time.Time, stampFields ...update.Update) ([]update.Update, error) {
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
func (f *Facade) HideQuestion(ctx context.Context, caller Caller, req QuestionRequest) (*dbo4askstage.QuestionDbo, error) {
	call, err := f.staffPreamble(ctx, caller, req, levelModerator)
	if err != nil {
		return nil, err
	}
	var result *dbo4askstage.QuestionDbo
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
		case dbo4askstage.QuestionHidden:
			return nil
		case dbo4askstage.QuestionApproved, dbo4askstage.QuestionPresenting, dbo4askstage.QuestionFinished:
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
		onAir := dbo4askstage.Value(c.Current) == req.QuestionID
		var stampFields []update.Update
		if onAir {
			c.Current, o.Current = nil, nil
			c.Rev++
			stampFields = append(stampFields, set(o.Current, dbo4askstage.FieldCurrent))
		}
		q.Status = dbo4askstage.QuestionHidden
		q.Decided = &dbo4askstage.Decided{By: caller.UserID, At: now, Action: dbo4askstage.ActionHide}
		pUpdates := setMine(author, req.QuestionID, dbo4askstage.QuestionHidden)
		o.SetStatusOf(req.QuestionID, dbo4askstage.StatusOfHidden)
		openUpdates, err := stripText(ctx, tx, req.QuestionID, o, page, pageRec, k, hideEntry, now, stampFields...)
		if err != nil {
			return err
		}
		if len(openUpdates) == 0 { // a public question's entry always has text
			return fmt.Errorf("askstage: public question %s has no public entry", req.QuestionID)
		}
		openUpdates = append(openUpdates, set(dbo4askstage.StatusOfHidden, dbo4askstage.FieldStatusOf, req.QuestionID))
		purge := f.video != nil && f.video.RetryMarkedClips && s != nil && s.State == dbo4askstage.ShowStateEnded && s.Usage != nil
		qVideo, err := f.freeVideo(ctx, tx, req.Show, q, s, videoFree{held: true, purge: purge})
		if err != nil {
			return err
		}
		if onAir {
			openUpdates = append(openUpdates, set(o.Current, dbo4askstage.FieldCurrent))
		}
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		if onAir {
			if err := write(ctx, tx, cRec.Key(), set(c.Current, dbo4askstage.FieldCurrent), set(c.Rev, dbo4askstage.FieldRev)); err != nil {
				return err
			}
		}
		if err := write(ctx, tx, qRec.Key(), append([]update.Update{set(q.Status, dbo4askstage.FieldStatus), set(q.Decided, dbo4askstage.FieldDecided)}, qVideo...)...); err != nil {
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
	token := actionToken(req.Show, "remove", req.QuestionID, strconv.FormatUint(f.calls.Add(1), 10))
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
		s, err := videoShowOf(ctx, tx, req.Show, q)
		if err != nil {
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
		held := q.Status == dbo4askstage.QuestionPending || q.Status == dbo4askstage.QuestionApproved ||
			q.Status == dbo4askstage.QuestionPresenting || q.Status == dbo4askstage.QuestionFinished
		qVideo, err := f.freeVideo(ctx, tx, req.Show, q, s, videoFree{held: held, waiting: q.Status == dbo4askstage.QuestionPending, purge: true, dropAI: true})
		if err != nil {
			return err
		}
		q.Text, q.Author.DisplayName = dbo4askstage.RemovedText, ""
		qUpdates := append([]update.Update{set(q.Text, dbo4askstage.FieldText), set("", dbo4askstage.FieldAuthor, dbo4askstage.FieldDisplayName)}, qVideo...)
		wasWaiting := q.Status == dbo4askstage.QuestionPending
		if wasWaiting {
			q.Status = dbo4askstage.QuestionWithdrawn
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
				update.DeleteByFieldPath(dbo4askstage.FieldPending, req.QuestionID),
				set(dbo4askstage.QuestionWithdrawn, dbo4askstage.FieldMine, req.QuestionID))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, f.purgeAfter(ctx, req.Show, req.QuestionID, result)
}
