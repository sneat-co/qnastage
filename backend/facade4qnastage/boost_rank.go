package facade4qnastage

import (
	"context"
	"math"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// QuestionBoostRanking uses the same physical transaction as the board's
// visibility and free vote counts. Only the configured TEST shows use it.
type QuestionBoostRanking func(context.Context, dal.ReadTransaction, []p.CreditTarget) ([]int64, error)

type BoostRanking struct {
	Available bool               `json:"available"`
	Scores    map[string]float64 `json:"scores,omitempty"`
}

func (f *Facade) boostRank(ctx context.Context, tx dal.ReadTransaction, show dal4qnastage.ShowRef, open *dbo4qnastage.OpenDbo, votes map[string]int) *BoostRanking {
	const financeBatch = 32
	result := new(BoostRanking)
	if open.Page < 0 {
		return result
	}
	var targets []p.CreditTarget
	// A question its author removed takes no credits: its score is its votes,
	// from this same snapshot, so the page ranks every row from one version.
	unfunded := map[string]float64{}
	appendVisible := func(entries []dbo4qnastage.Entry) {
		for _, e := range entries {
			if e.Hidden || open.StatusOf[e.ID] != "" || dbo4qnastage.Value(open.Current) == e.ID {
				continue
			}
			if hasBoostText(e.Text) {
				targets = append(targets, creditTarget(show, e.ID))
			} else {
				unfunded[e.ID] = float64(max(0, votes[e.ID]))
			}
		}
	}
	appendVisible(open.Entries)
	for k := 0; k < open.Page; k++ {
		page := new(dbo4qnastage.PageDbo)
		if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewPageKey(show, k), page)); err != nil {
			return result
		}
		appendVisible(page.Entries)
	}
	scores := make(map[string]float64, len(targets)+len(unfunded))
	for batch := range slices.Chunk(targets, financeBatch) {
		sums, err := f.boostRanking(ctx, tx, batch)
		if err != nil || len(sums) != len(batch) {
			return result
		}
		for i, t := range batch {
			n := sums[i]
			_, duplicate := scores[t.SubjectID]
			if !validQuestionID(t.SubjectID) || duplicate || n < 0 || n > 1<<53-1 || votes[t.SubjectID] < 0 {
				return result
			}
			scores[t.SubjectID] = float64(votes[t.SubjectID]) + math.Sqrt(float64(n))
		}
	}
	for id, score := range unfunded {
		if _, funded := scores[id]; !funded {
			scores[id] = score
		}
	}
	result.Scores = scores
	result.Available = true
	return result
}
