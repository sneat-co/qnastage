package facade4askstage

import (
	"context"
	"errors"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// TestSingleShowLifecycle admits individual paid shows in one configured TEST Space.
// The financial authority owns the transaction in which the product changes state.
type TestSingleShowLifecycle struct {
	SpaceID      coretypes.SpaceID
	Funding      p.DirectChargeServiceFunding
	Cancellation TestSingleShowCancellation
	Delivery     SingleShowDeliveryReader
}

// TestSingleShowCancellation records a stable cancellation declaration together
// with the product's acknowledgement in the original financial transaction.
type TestSingleShowCancellation interface {
	DeclareTestServiceCancellation(context.Context, p.DirectChargeFundingRequest, p.DirectChargeCancelRequest, func(context.Context, dal.ReadwriteTransaction) error) error
}

type singleShowFundingNeeded struct{ request p.DirectChargeFundingRequest }

func (*singleShowFundingNeeded) Error() string { return "single-show funding transaction required" }

// The ordinary attempt performs the existing organizer checks and identifies the
// original payment before writing. A charged show then repeats all product reads
// and authorization in the transaction opened by the original financial owner.
func (f *Facade) withShowFunding(ctx context.Context, use func(context.Context, dal.ReadwriteTransaction, *p.DirectChargeFundingRequest) error) error {
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return use(ctx, tx, nil)
	})
	var needed *singleShowFundingNeeded
	if !errors.As(err, &needed) {
		return err
	}
	return f.singleShowLifecycle.Funding.WithTestServiceFunding(ctx, needed.request, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return use(ctx, tx, &needed.request)
	})
}

func (f *Facade) singleShowFunding(show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, approved *p.DirectChargeFundingRequest) error {
	q, err := f.singleShowOriginal(show, s)
	if err != nil {
		return err
	}
	if approved == nil {
		return &singleShowFundingNeeded{request: q}
	}
	if *approved != q {
		return ErrVideoNotAvailable
	}
	return nil
}

func (f *Facade) singleShowOriginal(show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) (p.DirectChargeFundingRequest, error) {
	binding := f.singleShowLifecycle
	if binding == nil || binding.Funding == nil || binding.SpaceID != show.SpaceID || f.unpaidVideo(show.SpaceID) ||
		f.roomMemberAccess == nil || s.Kind != dbo4askstage.ShowKind || s.LevelKind() != dbo4askstage.LevelVideo ||
		s.PurchaseID != "" || s.Charge == nil || s.Charge.ID == "" || s.Charge.State != "paid" || s.Charge.LastSeq <= 0 ||
		s.Terms == nil || s.Terms.By == "" || s.Terms.At.IsZero() || s.Terms.Version == "" || s.Terms.RefundTerms == "" ||
		s.Level.Currency != "EUR" || s.Level.PriceMinor <= 0 {
		return p.DirectChargeFundingRequest{}, ErrVideoNotAvailable
	}
	return p.DirectChargeFundingRequest{
		ChargeID: s.Charge.ID, Consumer: SingleShowChargeConsumer, SpaceID: string(show.SpaceID),
		ProductKey: "show:" + string(show.SpaceID) + ":" + show.ShowID + ":pay", PayerUserID: s.Terms.By,
		Currency: s.Level.Currency, Amount: s.Level.PriceMinor,
	}, nil
}
