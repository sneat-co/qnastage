package facade4amastage

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/amastage/backend/showclock4amastage"
	"github.com/sneat-co/amastage/backend/showpurchase"
)

func (v *paidShowFixture) sweepDue(want sweepOutcome, wantErrValue error) {
	v.t.Helper()
	s := v.stored()
	if s.SweepAt == nil {
		v.t.Fatal("expected a scheduled sweep")
	}
	v.clock.t = *s.SweepAt
	outcome, err := v.f.sweepShow(v.t.Context(), v.show, s.State)
	wantErr(v.t, err, wantErrValue)
	if outcome != want {
		v.t.Fatalf("sweep outcome %v, want %v", outcome, want)
	}
}

func TestPaidShowSweepNoStart(t *testing.T) {
	v := newPaidPlan(t)
	v.publish()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	outcome, err := v.f.sweepShow(ctx, v.show, dbo4amastage.ShowStateScheduled)
	wantErr(t, err, context.Canceled)
	if outcome != sweepNothing {
		t.Fatal(outcome)
	}
	v.sweepDue(sweepCancelled, nil)
	b := v.booking()
	if !b.Released || len(b.Book[0].Uses) != 0 || v.calendar.entry(t.Context(), v.show).Canceled.Reason != CancelReasonNoStart {
		t.Fatal("no-start sweep must cancel the entry and release its reserved unit", b)
	}
}

func TestPaidShowSweepTerminalRecovery(t *testing.T) {
	v := newPaidPlan(t)
	v.publish()
	v.start()
	b := v.booking()
	b.Book[0].Restricted = true
	v.setRecord(reservationKey(v.show), b)
	v.store.bindingErr = errFault
	v.sweepDue(sweepNothing, errFault)
	if s := v.stored(); s.State != dbo4amastage.ShowStateLive || !s.SweepAt.Equal(v.clock.now().Add(sweepRetryAfter)) {
		t.Fatal(s)
	}
	v.store.bindingErr = nil
	v.room.err = errFault
	v.sweepDue(sweepNothing, errFault)
	if s := v.stored(); s.State != dbo4amastage.ShowStateEnded || s.SweepAt == nil || v.store.evidenceReads != 0 {
		t.Fatal("cleanup fault must preserve the pending reservation until retry", s)
	}
	v.room.err = nil
	v.store.evidenceErr = errFault
	v.sweepDue(sweepNothing, errFault)
	if s := v.stored(); !s.SweepAt.Equal(v.clock.now().Add(sweepRetryAfter)) || s.Usage != nil {
		t.Fatal(s)
	}
	v.store.evidenceErr = nil
	v.store.delivered = true
	v.sweepDue(sweepCounted, nil)
	b = v.booking()
	if s := v.stored(); s.SweepAt != nil || s.Usage == nil || b.Released || !b.Book[0].Uses[0].Delivered {
		t.Fatal(s, b)
	}
}

func TestPaidShowSweepEndsThenCounts(t *testing.T) {
	v := newPaidPlan(t)
	v.publish()
	v.start()
	v.sweepDue(sweepEnded, nil)
	b := v.booking()
	if !b.Released || len(b.Book[0].Uses) != 0 || v.stored().Usage != nil {
		t.Fatal(b)
	}
	v.sweepDue(sweepCounted, nil)
	if s := v.stored(); s.SweepAt != nil || s.Usage == nil || v.store.evidenceReads != 1 {
		t.Fatal(s)
	}
}

// Interleave a change after CountUsage commits but before the sweep clears
// its marker. The backing database still owns both transaction boundaries.
type beforePaidWrite struct {
	dal.TransactionCoordinator
	before func(dal.ReadwriteTransaction) dal.ReadwriteTransaction
}

func (c beforePaidWrite) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return c.TransactionCoordinator.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, c.before(tx))
	}, options...)
}

type missingCountTx struct{ dal.ReadwriteTransaction }

func (tx missingCountTx) Get(ctx context.Context, r record.Record) error {
	if err := tx.ReadwriteTransaction.Get(ctx, r); err != nil {
		return err
	}
	if s, ok := r.Data().(*dbo4amastage.ShowDbo); ok {
		s.Usage = nil
	}
	return nil
}

func TestPaidShowSweepChecksFinalCount(t *testing.T) {
	for _, tc := range []struct {
		name      string
		hideCount bool
		want      error
	}{
		{"final read error", false, errFault}, {"usage disappears", true, ErrInvalidState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := newPaidPlan(t)
			v.publish()
			v.start()
			v.sweepDue(sweepEnded, nil)
			// Count independently, as a concurrent worker can. For this paid
			// show the count alone must leave the sweep marker in place.
			v.clock.t = *v.stored().SweepAt
			_, err := v.f.CountUsage(t.Context(), v.show)
			wantErr(t, err, nil)
			if v.stored().SweepAt == nil {
				t.Fatal("count prematurely cleared paid retry marker")
			}
			// ResolveEnded uses its owning coordinator. The remaining facade
			// writes in this sweep are the state check and the final recheck.
			writes := 0
			v.f.db = beforePaidWrite{v.db, func(tx dal.ReadwriteTransaction) dal.ReadwriteTransaction {
				writes++
				if writes != 2 {
					return tx
				}
				if tc.hideCount {
					return missingCountTx{tx}
				}
				return faultyTx{ReadwriteTransaction: tx, d: &faultyDB{failAt: 1}}
			}}
			v.sweepDue(sweepNothing, tc.want)
			if s := v.stored(); s.SweepAt == nil || !s.SweepAt.Equal(v.clock.now().Add(sweepRetryAfter)) {
				t.Fatal("failed recheck must retry", s)
			}
			v.f.db = v.db
			v.sweepDue(sweepCounted, nil)
		})
	}
}

func TestPaidShowVideoRevalidation(t *testing.T) {
	v := newPaidPlan(t)
	v.publish()
	v.start()
	expected := showclock4amastage.ShowClock{Planned: friStart, LiveAt: friStart}
	v.f.videoSynchronizer = videoSyncFunc(func(context.Context, dal4amastage.ShowRef, string) error { return nil })
	wantErr(t, v.f.SyncVideoStream(t.Context(), v.show), nil)
	b := v.booking()
	b.Book[0].Restricted = true
	v.setRecord(reservationKey(v.show), b)
	_, _, err := v.f.videoDispatchSnapshot(t.Context(), organiser, v.show, expected)
	wantErr(t, err, showpurchase.ErrConflict)
	wantErr(t, v.f.SyncVideoStream(t.Context(), v.show), showpurchase.ErrConflict)
	if v.stream.stops != 1 {
		t.Fatal("revoked booking must stop the running stream")
	}
	v.f.purchasedShows = nil
	_, _, err = v.f.videoDispatchSnapshot(t.Context(), organiser, v.show, expected)
	wantErr(t, err, ErrInvalidState)
	wantErr(t, v.f.SyncVideoStream(t.Context(), v.show), ErrInvalidState)
	if v.stream.stops != 2 {
		t.Fatal(v.stream.stops)
	}
}
