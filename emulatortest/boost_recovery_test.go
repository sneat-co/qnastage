//go:build emulator

package emulatortest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

type countingSettlement struct {
	shows   []dal4amastage.ShowRef
	settled []string
}

func (s *countingSettlement) Shows(context.Context) ([]dal4amastage.ShowRef, error) {
	return s.shows, nil
}

func (s *countingSettlement) Settle(_ context.Context, t p.CreditTarget) error {
	s.settled = append(s.settled, t.SubjectID)
	return nil
}

// Recovery's due-marker query (equality + document order + cursor) runs on
// Firestore itself, pages past one batch, and never settles a take twice.
func TestTakeRecoverySettlesOnlyDueTakesOnFirestore(t *testing.T) {
	ctx := t.Context()
	db := emulatorDB(t)
	show := showOf("boost-recovery")
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	var due []string
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for n := 0; n < 80; n++ {
			id := fmt.Sprintf("q_%018d", n)
			q := &dbo4amastage.QuestionDbo{Text: "Original?", Status: dbo4amastage.QuestionFinished}
			if n%4 != 3 { // every fourth question has no take
				q.LiveTake, q.SettlementDue = &dbo4amastage.QuestionLiveTake{At: at, By: "host"}, n%4 != 2
			}
			if q.SettlementDue {
				due = append(due, id)
			}
			if err := tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewQuestionKey(show, id), q)); err != nil {
				return err
			}
		}
		return nil
	}))
	settlement := &countingSettlement{shows: []dal4amastage.ShowRef{show}}
	facade := f.NewFacade(db, f.Options{QuestionTakeSettlement: settlement, QuestionBoostRankShows: []dal4amastage.ShowRef{show}})
	require.NoError(t, facade.RecoverQuestionTakes(ctx))
	require.Equal(t, due, settlement.settled)
	require.Greater(t, len(due), 32)
	require.NoError(t, facade.RecoverQuestionTakes(ctx))
	require.Len(t, settlement.settled, len(due), "a settled take was settled again")
}
