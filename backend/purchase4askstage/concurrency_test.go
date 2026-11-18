package purchase4askstage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"sync/atomic"
	"testing"
	"time"
)

type caseKey struct{}
type contentionAuthority struct {
	FundingAuthority
	checked  chan struct{}
	resume   chan struct{}
	attempts atomic.Int32
	fence    *record.Key
}
type testFundingState struct{ Restricted bool }

func (a *contentionAuthority) CheckFunding(ctx context.Context, tx dal.ReadTransaction, _ s.Scope, _, _, _ string) error {
	var state testFundingState
	if err := tx.Get(ctx, record.NewRecordWithData(a.fence, &state)); err != nil {
		return err
	}
	if state.Restricted {
		return s.ErrConflict
	}
	if slow, _ := ctx.Value(caseKey{}).(bool); slow && a.attempts.Add(1) == 1 {
		close(a.checked)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-a.resume:
		}
	}
	return nil
}
func (*contentionAuthority) AudienceTier(context.Context, dal.ReadTransaction, dal4askstage.ShowRef, *dbo4askstage.ShowDbo) (string, error) {
	return "0", nil
}
func (*contentionAuthority) Delivered(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef) (bool, error) {
	return true, nil
}

func TestBookingRetriesAgainstFundingFenceAndLastGrant(t *testing.T) {
	for _, stage := range []string{"last available show", "reversal during reservation"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			db := sneatcoretesting.NewInMemoryTestDB()
			auth := &contentionAuthority{checked: make(chan struct{}), resume: make(chan struct{}), fence: record.NewKeyWithID("testFunding", "only")}
			at := time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)
			store, err := NewStore(db, auth, func() time.Time { return at })
			require.NoError(t, err)
			booking, err := store.ShowReservations(auth)
			require.NoError(t, err)
			offer, err := s.SelectOffer("pack5", "0")
			require.NoError(t, err)
			scope := s.Scope{SpaceID: "spacealpha", PayerUserID: "payer"}
			var book s.Book
			require.NoError(t, book.ApplySettlement(s.Settlement{OrderID: "order", ID: "invoice", PaymentID: "payment", Scope: scope, Offer: offer, PaidAt: at, Start: at, End: at.AddDate(1, 0, 0)}))
			for _, id := range []string{"used1", "used2", "used3", "used4"} {
				_, err := book.Reserve(scope, id, "0", at, at)
				require.NoError(t, err)
				require.NoError(t, book.Finish(scope, "invoice", id, true))
			}
			slow, fast := dal4askstage.ShowRef{SpaceID: "spacealpha", ShowID: "showSlow"}, dal4askstage.ShowRef{SpaceID: "spacealpha", ShowID: "showFast"}
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				for _, show := range []dal4askstage.ShowRef{slow, fast} {
					if err := tx.Insert(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(show), &dbo4askstage.ShowDbo{State: dbo4askstage.ShowStatePlanning})); err != nil {
						return err
					}
				}
				if err := tx.Insert(ctx, record.NewRecordWithData(auth.fence, &testFundingState{})); err != nil {
					return err
				}
				return writeOne(ctx, tx, book[0])
			}))
			var attempts atomic.Int32
			reserve := func(ctx context.Context, show dal4askstage.ShowRef) error {
				return db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					if show == slow {
						attempts.Add(1)
					}
					var stored dbo4askstage.ShowDbo
					if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(show), &stored)); err != nil {
						return err
					}
					return booking.Reserve(ctx, tx, show, f.Caller{UserID: "payer"}, &stored, at, at)
				})
			}
			finished := make(chan error, 1)
			go func() { finished <- reserve(context.WithValue(ctx, caseKey{}, true), slow) }()
			select {
			case <-auth.checked:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if stage == "last available show" {
				err = reserve(ctx, fast)
			} else {
				err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					// Reversal learned of the original payment before the grant existed.
					// Mark both authorities in one transaction after the grant commits.
					if err := store.RestrictTx(ctx, tx, scope, "order", "invoice", "payment"); err != nil {
						return err
					}
					return tx.Set(ctx, record.NewRecordWithData(auth.fence, &testFundingState{Restricted: true}))
				})
			}
			close(auth.resume)
			require.NoError(t, err)
			select {
			case err = <-finished:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			require.True(t, errors.Is(err, s.ErrConflict), "%v", err)
			require.GreaterOrEqual(t, attempts.Load(), int32(2))
			fresh, err := store.Read(ctx, scope)
			require.NoError(t, err)
			require.Len(t, fresh, 1)
			summary := fresh[0].Summary(at)
			if stage == "last available show" {
				require.Equal(t, 1, summary.Reserved)
			} else {
				require.True(t, summary.Restricted)
				require.Zero(t, summary.Reserved)
			}
			require.Equal(t, 4, summary.Delivered)
			var loser dbo4askstage.ShowDbo
			require.NoError(t, db.Get(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(slow), &loser)))
			require.Empty(t, loser.PurchaseID)
		})
	}
}
