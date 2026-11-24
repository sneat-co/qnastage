package purchase4qnastage

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	d "github.com/sneat-co/qnastage/backend/dal4qnastage"
	b "github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// RenewalWorker processes only paid periods ending within the configured review
// window in explicitly enrolled Spaces. Paymentus owns financial admission,
// duplicate dispatch and signed payment reconciliation.
type RenewalWorker struct {
	notify  func(context.Context, s.Scope, s.RenewalQuote) error
	store   *Store
	reviews *s.Renewals
	spaces  []coretypes.SpaceID
	keys    *s.QuoteKeys
	mode    string
	account string
	window  time.Duration
	asPayer func(context.Context, string) context.Context
	submit  func(context.Context, s.RenewalSuccessor) error
}

func NewRenewalWorker(store *Store, reviews *s.Renewals, spaces []coretypes.SpaceID, keys *s.QuoteKeys, account string, window time.Duration, asPayer func(context.Context, string) context.Context, submit func(context.Context, s.RenewalSuccessor) error) (*RenewalWorker, error) {
	if store == nil || reviews == nil || len(spaces) == 0 || keys == nil || account == "" || window <= 0 || asPayer == nil || submit == nil {
		return nil, s.ErrInvalid
	}
	allowed := slices.Clone(spaces)
	slices.Sort(allowed)
	for _, id := range allowed {
		if coretypes.ValidateSpaceID(id) != nil {
			return nil, s.ErrInvalid
		}
	}
	return &RenewalWorker{store: store, reviews: reviews, spaces: slices.Compact(allowed), keys: keys, mode: "test", account: account, window: window, asPayer: asPayer, submit: submit}, nil
}

// WithMode sets the provider mode ("test" or "live") of the rail that admits
// successors, the mode their references are sealed for. It is "test" unless
// set: the bounded rail admits only TEST orders today.
func (w RenewalWorker) WithMode(mode string) *RenewalWorker {
	w.mode = mode
	return &w
}

// WithPriceChangeNotice binds an idempotent delivery to the buyer. A failed
// delivery is retried on the next sweep while the same revision awaits consent.
func (w RenewalWorker) WithPriceChangeNotice(notify func(context.Context, s.Scope, s.RenewalQuote) error) *RenewalWorker {
	w.notify = notify
	return &w
}

func (w *RenewalWorker) Run(ctx context.Context) error {
	now := w.store.now()
	var issues []error
	for _, space := range w.spaces {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(issues, err)...)
		}
		periods, err := w.store.endingPeriods(ctx, space, now, now.Add(w.window))
		if err != nil {
			issues = append(issues, err)
		}
		for _, p := range periods {
			payer := w.asPayer(ctx, p.Scope.PayerUserID)
			child, quote, e := w.reviews.PrepareReviewedSuccessor(payer, p.Scope, p.ID, w.keys, w.mode, w.account)
			if errors.Is(e, s.ErrRenewalNeedsAcceptance) {
				if w.notify != nil && quote.CurrentAmountMinor != quote.AmountMinor {
					if err := w.notify(payer, p.Scope, quote); err != nil {
						issues = append(issues, err)
					}
				}
				continue
			}
			if errors.Is(e, s.ErrRenewalTooEarly) {
				continue
			}
			if e == nil {
				e = w.submit(payer, child)
			}
			if e != nil {
				issues = append(issues, e)
			}
		}
	}
	return errors.Join(issues...)
}

func (store *Store) endingPeriods(ctx context.Context, space coretypes.SpaceID, now, through time.Time) ([]s.Purchase, error) {
	var eligible []s.Purchase
	var partial error
	err := store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		q := dal.From(d.NewPurchasesRef(space)).NewQuery().WhereField("periodEnd", dal.GreaterThen, now).WhereField("periodEnd", dal.LessOrEqual, through).SelectIntoRecord(newPurchaseRecord)
		rows, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
		if err != nil {
			return err
		}
		eligible = nil
		var errorsOnRows []error
		for _, row := range rows {
			id, ok := row.Key().ID.(string)
			if !ok || !validID(id) || !row.Key().Equal(purchaseKey(string(space), id)) {
				errorsOnRows = append(errorsOnRows, s.ErrInvalid)
				continue
			}
			p, err := toPurchase(string(space), id, row.Data().(*b.PurchaseDbo))
			if err != nil {
				errorsOnRows = append(errorsOnRows, err)
				continue
			}
			if p.RenewalReference != nil && p.Renewing && !p.Closed && !p.Restricted && p.Pending == nil && p.StoppedAt == nil && p.Covers(now) && !p.End.After(through) {
				eligible = append(eligible, p)
			}
		}
		partial = errors.Join(errorsOnRows...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return eligible, partial
}

// CanReview reports whether this host can process the Space's accepted renewals.
func (w *RenewalWorker) CanReview(space string) bool {
	return slices.Contains(w.spaces, coretypes.SpaceID(space))
}
func (w *RenewalWorker) Review(ctx context.Context, scope s.Scope, id string) (s.RenewalQuote, error) {
	if !w.CanReview(scope.SpaceID) {
		return s.RenewalQuote{}, s.ErrRenewalUnavailable
	}
	return w.reviews.Review(ctx, scope, id)
}
func (w *RenewalWorker) Accept(ctx context.Context, scope s.Scope, id, revision string) (s.RenewalQuote, error) {
	if !w.CanReview(scope.SpaceID) {
		return s.RenewalQuote{}, s.ErrRenewalUnavailable
	}
	return w.reviews.Accept(ctx, scope, id, revision)
}
