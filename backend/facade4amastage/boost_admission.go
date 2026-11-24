package facade4amastage

import (
	"context"
	"errors"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ErrBoostAccountRequired requires the same original verified user.
var ErrBoostAccountRequired = errors.New("boosts require the current signed-in account")

// CheckBoostAdmission runs on the same transaction that Paymentus uses for
// the viewer's original lot and reservation. A viewer needs no organizer role.
// enrolled is the host's boost enrolment (the same list as
// Options.QuestionBoostRankShows): a reservation for any other show is refused.
// A release is not gated by enrolment, so reserved credits can always return.
func CheckBoostAdmission(ctx context.Context, tx dal.ReadTransaction, enrolled []dal4amastage.ShowRef, viewer string, target p.CreditTarget, release bool) error {
	if viewer == "" {
		return ErrUnauthenticated
	}
	show := dal4amastage.ShowRef{SpaceID: coretypes.SpaceID(target.SpaceID), ShowID: target.ServiceID}
	if !release && !slices.Contains(enrolled, show) {
		return ErrInvalidState
	}
	q, err := ReadBoostQuestion(ctx, tx, show, target.SubjectID)
	if err != nil {
		return err
	}
	if q.LiveTake != nil {
		return ErrInvalidState
	}
	if release {
		return nil
	}
	eligible := q.QuestionStatus == dbo4amastage.QuestionApproved || q.QuestionStatus == dbo4amastage.QuestionPresenting
	if !eligible || !q.HasOriginalText ||
		(q.ShowState != dbo4amastage.ShowStateScheduled && q.ShowState != dbo4amastage.ShowStateLive) {
		return ErrInvalidState
	}
	return nil
}

// BoostTarget resolves the public code and binds the original signed buyer.
// expectedUser is a precondition for actions started before an account switch.
func (f *Facade) BoostTarget(ctx context.Context, c Caller, expectedUser, code, question string) (p.CreditBuyer, p.CreditTarget, error) {
	var buyer p.CreditBuyer
	var target p.CreditTarget
	if !c.FullSignIn || c.UserID == "" || expectedUser != c.UserID {
		return buyer, target, ErrBoostAccountRequired
	}
	if err := checkQuestionID(question); err != nil {
		return buyer, target, err
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return buyer, target, err
	}
	return p.CreditBuyer{SpaceID: string(show.SpaceID), ViewerID: c.UserID}, creditTarget(show, question), nil
}

// BoostHiddenQuestion is a question the host hid, with the credit target a
// reservation on it would carry. Target is never sent to a client.
type BoostHiddenQuestion struct {
	ID     string         `json:"id"`
	N      int            `json:"n"`
	Target p.CreditTarget `json:"-"`
}

// BoostHiddenQuestions binds the signed buyer as BoostTarget does and lists
// the show's hidden questions. The public lists leave hidden entries out; the
// caller keeps only those on which this buyer holds credits, so nothing about
// a hidden question reaches a viewer who has no reservation on it.
func (f *Facade) BoostHiddenQuestions(ctx context.Context, c Caller, expectedUser, code string) (p.CreditBuyer, []BoostHiddenQuestion, error) {
	var buyer p.CreditBuyer
	if !c.FullSignIn || c.UserID == "" || expectedUser != c.UserID {
		return buyer, nil, ErrBoostAccountRequired
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return buyer, nil, err
	}
	hidden := []BoostHiddenQuestion{}
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		hidden = hidden[:0] // a retried transaction answers from its last attempt alone
		o := new(dbo4amastage.OpenDbo)
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4amastage.NewOpenKey(show), o), ErrShowNotFound); err != nil {
			return err
		}
		entries := slices.Clone(o.Entries)
		for k := 0; k < o.Page; k++ {
			page := new(dbo4amastage.PageDbo)
			if err := tx.Get(ctx, record.NewRecordWithData(dal4amastage.NewPageKey(show, k), page)); err != nil {
				return err
			}
			entries = append(entries, page.Entries...)
		}
		for _, e := range entries {
			if e.Hidden {
				hidden = append(hidden, BoostHiddenQuestion{ID: e.ID, N: e.N, Target: creditTarget(show, e.ID)})
			}
		}
		return nil
	})
	if err != nil {
		return buyer, nil, err
	}
	return p.CreditBuyer{SpaceID: string(show.SpaceID), ViewerID: c.UserID}, hidden, nil
}
