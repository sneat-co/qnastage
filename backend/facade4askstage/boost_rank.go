package facade4askstage

import (
	"context"
	"math"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

// QuestionBoostRanking uses the same physical transaction as the board's
// visibility and free vote counts. Only the configured TEST shows use it.
type QuestionBoostRanking func(context.Context, dal.ReadTransaction, []p.CreditTarget) ([]int64, error)

type BoostRanking struct {
	Available bool               `json:"available"`
	Scores    map[string]float64 `json:"scores,omitempty"`
}

func (f *Facade) boostRank(ctx context.Context, tx dal.ReadTransaction, show dal4askstage.ShowRef, open *dbo4askstage.OpenDbo, votes map[string]int) *BoostRanking {
	const pilotLimit = 32
	result := new(BoostRanking)
	if open.Page < 0 || open.Page > pilotLimit {
		return result
	}
	var targets []p.CreditTarget
	appendVisible := func(entries []dbo4askstage.Entry) {
		for _, e := range entries {
			if !e.Hidden && open.StatusOf[e.ID] == "" && dbo4askstage.Value(open.Current) != e.ID && hasBoostText(e.Text) {
				targets = append(targets, creditTarget(show, e.ID))
			}
		}
	}
	appendVisible(open.Entries)
	for k := 0; k < open.Page && len(targets) <= pilotLimit; k++ {
		page := new(dbo4askstage.PageDbo)
		if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewPageKey(show, k), page)); err != nil {
			return result
		}
		appendVisible(page.Entries)
	}
	if len(targets) > pilotLimit {
		return result
	}
	if len(targets) > 0 {
		sums, err := f.boostRanking(ctx, tx, targets)
		if err != nil || len(sums) != len(targets) {
			return result
		}
		scores := make(map[string]float64, len(targets))
		for i, t := range targets {
			n := sums[i]
			_, duplicate := scores[t.SubjectID]
			if !validQuestionID(t.SubjectID) || duplicate || n < 0 || n > 1<<53-1 || votes[t.SubjectID] < 0 {
				return result
			}
			scores[t.SubjectID] = float64(votes[t.SubjectID]) + math.Sqrt(float64(n))
		}
		result.Scores = scores
	}
	result.Available = true
	return result
}
