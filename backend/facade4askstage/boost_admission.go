package facade4askstage

import (
	"context"
	"errors"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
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
func CheckBoostAdmission(ctx context.Context, tx dal.ReadTransaction, enrolled []dal4askstage.ShowRef, viewer string, target p.CreditTarget, release bool) error {
	if viewer == "" {
		return ErrUnauthenticated
	}
	show := dal4askstage.ShowRef{SpaceID: coretypes.SpaceID(target.SpaceID), ShowID: target.ServiceID}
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
	eligible := q.QuestionStatus == dbo4askstage.QuestionApproved || q.QuestionStatus == dbo4askstage.QuestionPresenting
	if !eligible || !q.HasOriginalText ||
		(q.ShowState != dbo4askstage.ShowStateScheduled && q.ShowState != dbo4askstage.ShowStateLive) {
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
