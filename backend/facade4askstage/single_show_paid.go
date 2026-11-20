package facade4askstage

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/strongo/logus"
)

// SingleShowPayment is delivered only by the registered Paymentus worker. The
// amount and currency are from its frozen primary payment, not a browser return.
type SingleShowPayment struct {
	ChargeID, EventID, Consumer, Mode, SpaceID, ProductKey, Currency string
	Seq, AmountMinor                                                 int64
	// Attempt is the show charge's attempt its product key names.
	Attempt int
}

type SingleShowPaidDecision struct {
	Answer, CancelKey, Reason string
}

// PaidShowEntryReader distinguishes an absent original happening from an
// unrelated or malformed record. The calendar's ordinary display reader hides
// both. Only affirmative absence can produce a refund for a deleted show.
type PaidShowEntryReader interface {
	ShowEntryForPayment(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef) (*calendariusmodels.HappeningBrief, error)
}

// TestSingleShowPaidReceiver returns the settlement callback for a single Space
// in the host's dedicated local Firestore runtime. Register it only on the
// server-side Paymentus TEST worker, alongside the original charge preparation.
func (f *Facade) TestSingleShowPaidReceiver(space coretypes.SpaceID) (func(context.Context, SingleShowPayment) (SingleShowPaidDecision, error), error) {
	if _, ok := f.showEntries.(PaidShowEntryReader); checkSpaceID(space) != nil || !ok {
		return nil, ErrInvalidState
	}
	return func(ctx context.Context, e SingleShowPayment) (SingleShowPaidDecision, error) {
		if e.SpaceID != string(space) {
			return SingleShowPaidDecision{Answer: "retry_later"}, ErrInvalidState
		}
		return f.applyTestSingleShowPayment(ctx, e)
	}, nil
}

// applyTestSingleShowPayment publishes from a committed TEST charge or returns
// its durable cancellation decision. A transaction error never acknowledges payment.
func (f *Facade) applyTestSingleShowPayment(ctx context.Context, e SingleShowPayment) (SingleShowPaidDecision, error) {
	retry := SingleShowPaidDecision{Answer: "retry_later"}
	show, err := e.originalShow()
	if err != nil || e.Currency != "EUR" || e.AmountMinor <= 0 {
		return retry, ErrBadRequest
	}
	for range const4askstage.ShowCodeTries {
		var decision SingleShowPaidDecision
		var first *FirstPurchaseStep
		err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			var err error
			first = nil
			if decision, err = f.applyPaidTx(ctx, tx, show, e, &first); err != nil {
				return err
			}
			return first.Write(ctx, tx) // after every other write
		})
		if record.IsAlreadyExists(err) {
			continue
		}
		if err != nil {
			return retry, err
		}
		first.AfterCommit(ctx)
		return decision, nil
	}
	return retry, ErrTryAgain
}

// SingleShowChargeKey returns the commercial key shared by original charge preparation and feedback.
func SingleShowChargeKey(show dal4askstage.ShowRef) (string, error) {
	if validateShow(show) != nil || !validShowID(show.ShowID) {
		return "", ErrBadRequest
	}
	return "show:" + string(show.SpaceID) + ":" + show.ShowID + ":pay", nil
}

// SingleShowChargeKeyAt is the product key of the show's charge attempt: the
// original key for 0, then "<key>:<attempt>". A discounted charge has one
// checkout; when it lapses the next checkout is a new charge (attempt+1).
func SingleShowChargeKeyAt(show dal4askstage.ShowRef, attempt int) (string, error) {
	key, err := SingleShowChargeKey(show)
	if err != nil || attempt < 0 {
		return "", ErrBadRequest
	}
	if attempt > 0 {
		key += ":" + strconv.Itoa(attempt)
	}
	return key, nil
}

// singleShowChargeKeyOf is the key of a show's charge, its attempt's.
func singleShowChargeKeyOf(show dal4askstage.ShowRef, c *dbo4askstage.ShowCharge) (string, error) {
	attempt := 0
	if c != nil {
		attempt = c.Attempt
	}
	return SingleShowChargeKeyAt(show, attempt)
}

func (e *SingleShowPayment) originalShow() (dal4askstage.ShowRef, error) {
	rest := strings.TrimPrefix(e.ProductKey, "show:"+e.SpaceID+":")
	at := max(strings.LastIndex(rest, ":pay"), 0)
	show := dal4askstage.ShowRef{SpaceID: coretypes.SpaceID(e.SpaceID), ShowID: rest[:at]}
	attempt := 0
	if n := strings.TrimPrefix(rest[at:], ":pay"); n != "" {
		attempt, _ = strconv.Atoi(strings.TrimPrefix(n, ":"))
	}
	key, err := SingleShowChargeKeyAt(show, attempt)
	e.Attempt = attempt
	if err != nil || e.ProductKey != key ||
		e.Mode != "test" || e.Consumer != SingleShowChargeConsumer || e.ChargeID == "" || e.Seq <= 0 ||
		e.EventID != e.ChargeID+":"+strconv.FormatInt(e.Seq, 10) {
		return dal4askstage.ShowRef{}, ErrBadRequest
	}
	return show, nil
}

// first receives the settlement's first-purchase step: a verified payment
// of a non-demo show consumes its discount claim and marks the payer's first
// purchase. It is read here, before any write; the caller writes it last.
func (f *Facade) applyPaidTx(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, e SingleShowPayment, first **FirstPurchaseStep) (SingleShowPaidDecision, error) {
	var zero SingleShowPaidDecision
	s, err := readShow(ctx, tx, show)
	if err != nil {
		return zero, err
	}
	if s.Kind == dbo4askstage.ShowKind && s.Charge != nil && s.Charge.ID != e.ChargeID && e.Attempt < s.Charge.Attempt {
		// An earlier attempt's charge was paid after the show moved to a new
		// one, which happens only after Paymentus proved that checkout unpaid
		// (or its hold ended): the show is settled by its current charge
		// alone, so this payment is refunded in full through the product's
		// cancellation, never funding the show twice. Deterministic, so a
		// replay answers the same.
		logus.Errorf(ctx, "askstage: payment incident: charge %s (attempt %d) of %s/%s was paid after the show moved to attempt %d; refunded", e.ChargeID, e.Attempt, show.SpaceID, show.ShowID, s.Charge.Attempt)
		return SingleShowPaidDecision{Answer: "refund_owed", CancelKey: singleShowCancelKey, Reason: CancelReasonSupersededAttempt}, nil
	}
	if s.Kind != dbo4askstage.ShowKind || s.LevelKind() != dbo4askstage.LevelVideo || s.PurchaseID != "" ||
		s.Charge == nil || s.Charge.ID != e.ChargeID || s.Level.Currency != e.Currency || s.PaidMinor() != e.AmountMinor {
		return zero, ErrInvalidState
	}
	accepted := SingleShowPaidDecision{Answer: "accepted"}
	// A later host cancellation has its own refund request. A replay of an
	// accepted payment must still acknowledge its original publication.
	if s.Charge.LastSeq >= e.Seq {
		switch s.Charge.State {
		case "paid":
			return accepted, nil
		case "cancelled":
			return storedCancelDecision(s.Refund)
		default:
			return zero, ErrInvalidState
		}
	}
	eligibleCharge := s.Charge.State == "checkout" || s.Charge.State == "expired" || (s.Charge.State == "cancelled" && s.State == dbo4askstage.ShowStateCancelled)
	if s.Charge.LastSeq != e.Seq-1 || !eligibleCharge {
		return zero, ErrInvalidState
	}
	s.Charge.LastSeq = e.Seq
	if !s.IsDemo() && s.Terms != nil {
		if *first, err = f.discounts.PrepareFirstPurchaseTx(ctx, tx, s.Terms.By, s.Charge.DiscountCode, s.Charge.ID, f.clock()); err != nil {
			return zero, err
		}
	}
	key := dal4askstage.NewShowKey(show)
	if s.State == dbo4askstage.ShowStateCancelled {
		if s.Refund == nil && s.LiveAt == nil {
			s.Refund = &dbo4askstage.ShowRefund{Reason: CancelReasonCancelledBeforeLive, State: "toDeclare", At: f.clock().UTC()}
		}
		owed, err := storedCancelDecision(s.Refund)
		if err != nil {
			return zero, err
		}
		s.Charge.State = "cancelled"
		return owed, write(ctx, tx, key, set(s.Charge, "charge"), set(s.Refund, "refund"))
	}
	if s.Refund != nil {
		return zero, ErrInvalidState
	}
	reader, ok := f.showEntries.(PaidShowEntryReader)
	if !ok {
		return zero, ErrCalendarUnavailable
	}
	s.Charge.State = "paid"
	paid := set(s.Charge, "charge")
	entry, err := reader.ShowEntryForPayment(ctx, tx, show)
	if err != nil && !errors.Is(err, ErrShowEntryNotFound) {
		return zero, err
	}
	if entry != nil && entry.ID != show.ShowID {
		return zero, ErrCalendarUnavailable
	}
	if s.State != dbo4askstage.ShowStatePlanning && s.State != dbo4askstage.ShowStateScheduled && s.State != dbo4askstage.ShowStateLive && s.State != dbo4askstage.ShowStateEnded {
		return zero, ErrInvalidState
	}
	now := f.clock().UTC()
	missing := errors.Is(err, ErrShowEntryNotFound)
	if missing != (entry == nil) {
		return zero, ErrCalendarUnavailable
	}
	reason := ""
	switch {
	case s.LiveAt != nil:
		if missing || entry.Canceled || (s.State != dbo4askstage.ShowStateLive && s.State != dbo4askstage.ShowStateEnded) {
			return zero, ErrInvalidState
		}
		if err := verifyPaidShowCode(ctx, tx, show, s); err != nil {
			return zero, err
		}
		return accepted, write(ctx, tx, key, paid)
	case s.State == dbo4askstage.ShowStateLive || s.State == dbo4askstage.ShowStateEnded:
		return zero, ErrInvalidState
	case missing:
		reason = "happening_deleted"
	case entry.Canceled:
		reason = CancelReasonCancelledBeforeLive
	case entry.Start.IsZero():
		return zero, ErrCalendarUnavailable
	case !now.Before(entry.Start.Add(noStartAfter(s))):
		reason = CancelReasonNoStart
	}
	if reason != "" {
		return f.cancelUnstartedPaid(ctx, tx, show, s, reason, now)
	}
	if err := verifyPaidShowCode(ctx, tx, show, s); err != nil {
		return zero, err
	}
	if s.State == dbo4askstage.ShowStatePlanning {
		return accepted, f.scheduleShow(ctx, tx, show, s, entry.Start, now, paid)
	}
	due := entry.Start.UTC().Add(noStartAfter(s))
	if s.SweepAt == nil {
		return zero, ErrInvalidState
	}
	if !s.SweepAt.Equal(due) {
		return accepted, write(ctx, tx, key, paid, set(due, dbo4askstage.FieldSweepAt), set(s.Moves.Count+1, "moves", "count"))
	}
	return accepted, write(ctx, tx, key, paid)
}

// Verify the original invitation and, on already-published shows, the actual
// publication records before accepting a receipt on their behalf.
func verifyPaidShowCode(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) error {
	claim, err := slugs.Resolve(ctx, tx, showSlugNamespace(), s.Code)
	if err != nil {
		return err
	}
	if claim.Tombstoned || claim.TargetID != showTarget(show) || claim.TargetKind != const4askstage.ShowSlugKind {
		return ErrInvalidState
	}
	if s.State == dbo4askstage.ShowStatePlanning {
		if s.PublishedAt != nil || s.StampID != "" {
			return ErrInvalidState
		}
		return nil
	}
	if s.StampID == "" || s.PublishedAt == nil {
		return ErrInvalidState
	}
	controls, _, err := getControls(ctx, tx, show)
	if err != nil {
		return err
	}
	open, _, err := getOpen(ctx, tx, show)
	if err != nil {
		return err
	}
	if controls.StampID != s.StampID || open.StampID != s.StampID {
		return ErrInvalidState
	}
	var stamp dbo4askstage.StampDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewStampKey(s.StampID), &stamp)); err != nil {
		return err
	}
	if stamp.State != s.State && (s.State != dbo4askstage.ShowStateEnded || stamp.State != dbo4askstage.StampEnding) {
		return ErrInvalidState
	}
	return nil
}

const singleShowCancelKey = "askstage:cancel"

// CancelReasonSupersededAttempt refunds a payment of an earlier charge
// attempt of a show that moved to a new charge.
const CancelReasonSupersededAttempt = "superseded_attempt"

func storedCancelDecision(refund *dbo4askstage.ShowRefund) (SingleShowPaidDecision, error) {
	if refund != nil {
		switch refund.Reason {
		case "not_delivered", CancelReasonCancelledBeforeLive, CancelReasonNoStart, "happening_deleted":
			if refund.State == "toDeclare" || refund.State == "declared" {
				return SingleShowPaidDecision{Answer: "refund_owed", CancelKey: singleShowCancelKey, Reason: refund.Reason}, nil
			}
		}
	}
	return SingleShowPaidDecision{}, ErrInvalidState
}

func (f *Facade) cancelUnstartedPaid(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, reason string, now time.Time) (SingleShowPaidDecision, error) {
	var zero SingleShowPaidDecision
	info, err := slugs.Resolve(ctx, tx, showSlugNamespace(), s.Code)
	if err != nil && !slugs.IsSlugNotFound(err) {
		return zero, err
	}
	retire := err == nil && !info.Tombstoned && info.TargetID == showTarget(show) && info.TargetKind == const4askstage.ShowSlugKind
	cancelCalendar := func() error {
		if reason == CancelReasonNoStart {
			return f.showEntries.CancelShowEntryBySystem(ctx, tx, show, reason)
		}
		return nil
	}
	if s.State == dbo4askstage.ShowStateScheduled {
		if err := verifyPaidShowCode(ctx, tx, show, s); err != nil {
			return zero, err
		}
		if err := cancelScheduled(ctx, tx, show, s, f.clock, cancelCalendar); err != nil {
			return zero, err
		}
	} else if err := absentOK(cancelCalendar()); err != nil {
		return zero, err
	}
	if retire {
		if err := slugs.Release(ctx, tx, showSlugNamespace(), s.Code); err != nil {
			return zero, err
		}
	}
	s.Charge.State = "cancelled"
	refund := &dbo4askstage.ShowRefund{Reason: reason, State: "toDeclare", At: now}
	if err := write(ctx, tx, dal4askstage.NewShowKey(show), set(dbo4askstage.ShowStateCancelled, dbo4askstage.FieldState), set(nil, dbo4askstage.FieldSweepAt), set(s.Charge, "charge"), set(refund, "refund")); err != nil {
		return zero, err
	}
	return storedCancelDecision(refund)
}
