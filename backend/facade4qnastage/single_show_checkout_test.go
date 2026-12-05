package facade4qnastage

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/stretchr/testify/require"
)

// Unit seam implements only the product port. The separate physical fixture
// supplies Paymentus's real native runner and wire adapter.
type directPrepareStub struct {
	db                                      dal.TransactionCoordinator
	prepared                                *p.DirectChargePrepared
	prepareErr, openErr                     error
	beforePrepare, afterPrepare, duringOpen func()
	opens, prepares                         int
	result                                  p.DirectChargeOpenResult
}

func copyDirectOriginal(q p.DirectChargeOriginalRequest) p.DirectChargeOriginalRequest {
	q.ProductRefs = maps.Clone(q.ProductRefs)
	return q
}

func (s *directPrepareStub) PrepareTestCharge(ctx context.Context, actor string, q p.DirectChargeOriginalRequest, product p.DirectChargePrepareProduct) (p.DirectChargePrepared, error) {
	s.prepares++
	if s.beforePrepare != nil {
		s.beforePrepare()
	}
	if s.prepareErr != nil {
		return p.DirectChargePrepared{}, s.prepareErr
	}
	if s.prepared != nil && s.prepared.Original.ProductKey == q.ProductKey && !reflect.DeepEqual(s.prepared.Original, q) {
		return p.DirectChargePrepared{}, showpurchase.ErrConflict
	}
	// A charge per product key: the original key's, then each attempt's.
	id := "dc_unit_original"
	if _, n, ok := strings.Cut(q.ProductKey, ":pay:"); ok {
		id += "_" + n
	}
	prepared := p.DirectChargePrepared{ChargeID: id, Original: copyDirectOriginal(q)}
	err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return product(ctx, tx, prepared) })
	if err != nil {
		return p.DirectChargePrepared{}, err
	}
	s.prepared = &prepared
	if s.afterPrepare != nil {
		s.afterPrepare()
	}
	return prepared, nil
}

func (s *directPrepareStub) OpenPreparedTestCharge(_ context.Context, actor, id string, q p.DirectChargeOriginalRequest) (p.DirectChargeOpenResult, error) {
	s.opens++
	if s.prepared == nil || actor != s.prepared.Original.PayerUserID || id != s.prepared.ChargeID || !reflect.DeepEqual(s.prepared.Original, q) {
		return p.DirectChargeOpenResult{}, showpurchase.ErrConflict
	}
	if s.duringOpen != nil {
		s.duringOpen()
	}
	return s.result, s.openErr
}

func unitSingleTerms() SingleShowCheckoutTerms {
	return SingleShowCheckoutTerms{Version: "test-show-terms-3ecb874e", RefundTerms: "test-show-refunds-3ecb874e",
		Text:       "LOCAL TEST ONLY. One individually charged video show at the displayed fixed EUR price. No live purchase or production legal approval.",
		RefundText: "LOCAL TEST ONLY. The original show charge is returned in full if not delivered, cancelled before live, not started within 24 hours, its calendar entry deleted, or paid late after cancellation. A full return ends the show.",
		TermsURL:   "https://github.com/sneat-co/backstage/blob/3ecb874eb2f4d8bf9b43f142416d32d6accd5ded/docs/qnastage/STORAGE_SHEETS.md#sheet-b--the-show-record-and-the-charge"}
}

func newDirectCheckout(t *testing.T) (*paidShowFixture, *directPrepareStub, OpenSingleShowCheckoutRequest) {
	t.Helper()
	v := newPaidPlan(t)
	port := &directPrepareStub{db: v.db, result: p.DirectChargeOpenResult{ChargeID: "dc_unit_original", State: "awaiting_payment", URL: "https://checkout.stripe.com/c/pay/cs_test_original"}}
	v.f.singleShowCheckout = &SingleShowCheckoutConfig{Preparation: port, TaxCode: "txcd_10000000", Terms: unitSingleTerms()}
	v.f.singleShowAudience = singleTierEvidence{tier: "0"}
	s := v.readShow()
	s.Code = "rc8zf4"
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	quote, err := v.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.NoError(t, err)
	return v, port, OpenSingleShowCheckoutRequest{ShowRequest: testReq, Channel: quote.Channel, Tier: quote.Tier, PriceCents: quote.PriceCents, Currency: quote.Currency, QuoteRevision: quote.QuoteRevision, Terms: SingleShowConsent{Withdrawal: showpurchase.WithdrawalConsent{Accepted: true, Version: showpurchase.WithdrawalConsentVersion}, Accepted: true, Version: quote.Terms.Version, RefundTerms: quote.Terms.RefundTerms}}
}

func TestDirectCheckoutFreezesOriginalAndResumes(t *testing.T) {
	v, port, req := newDirectCheckout(t)
	v.clock.t = v.clock.t.In(time.FixedZone("local", 3600)).Add(123 * time.Nanosecond)
	before := v.readShow()
	out, err := v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
	require.NoError(t, err)
	require.Equal(t, port.result.URL, out.URL)
	require.Equal(t, "/studio/show/rc8zf4?show="+req.ShowID+"&singleTier=0&space="+string(req.SpaceID), out.ReturnPath)
	s := v.readShow()
	require.Equal(t, dbo4qnastage.ShowStatePlanning, s.State)
	require.Equal(t, &dbo4qnastage.ShowCharge{ID: out.ChargeID, State: "checkout"}, s.Charge)
	require.Equal(t, int64(1900), s.Level.PriceMinor)
	require.Equal(t, "EUR", s.Level.Currency)
	require.Equal(t, organiser.UserID, s.Terms.By)
	require.Equal(t, 0, s.Terms.At.Nanosecond()%1000)
	require.Equal(t, time.UTC, s.Terms.At.Location())
	require.Equal(t, before.Channel, s.Channel)
	require.Nil(t, s.Refund)
	require.Nil(t, s.PublishedAt)
	require.Equal(t, "test", string(port.prepared.Original.Mode))
	require.Equal(t, string(testReq.SpaceID), port.prepared.Original.SpaceID)
	require.Equal(t, SingleShowChargeConsumer, port.prepared.Original.Consumer)
	require.Equal(t, "txcd_10000000", port.prepared.Original.TaxCode)
	require.Equal(t, s.Terms.By, port.prepared.Original.PayerUserID)
	require.Len(t, port.prepared.Original.ProductRefs["consent"], 64)
	original := copyDirectOriginal(port.prepared.Original)
	v.clock.t = v.clock.t.Add(time.Second)
	retry, err := v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
	require.NoError(t, err)
	require.Equal(t, out, retry)
	require.Equal(t, original, port.prepared.Original)
	require.Equal(t, s, v.readShow())
}

func TestDirectCheckoutExplicitSelectionConsentRefusals(t *testing.T) {
	for _, field := range []string{"consent", "version", "refund version", "channel", "tier", "quote", "price", "currency"} {
		t.Run(field, func(t *testing.T) {
			v, port, req := newDirectCheckout(t)
			switch field {
			case "consent":
				req.Terms.Accepted = false
			case "version":
				req.Terms.Version = "placeholder"
			case "refund version":
				req.Terms.RefundTerms = "other"
			case "channel":
				req.Channel.Handle = "other"
			case "tier":
				req.Tier = "1"
			case "quote":
				req.QuoteRevision = "other"
			case "price":
				req.PriceCents = 1
			case "currency":
				req.Currency = "USD"
			}
			out, err := v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
			require.Error(t, err)
			require.Empty(t, out.URL)
			require.Zero(t, port.prepares)
			require.Zero(t, port.opens)
			require.Nil(t, v.readShow().Charge)
		})
	}
}

func TestDirectCheckoutClosesRacesBeforeAndAfterPreparation(t *testing.T) {
	for _, phase := range []string{"before prepare", "after prepare", "during open"} {
		for _, change := range []string{"membership", "time", "calendar", "channel", "level", "terms", "cancelled", "code"} {
			t.Run(phase+"/"+change, func(t *testing.T) {
				v, port, req := newDirectCheckout(t)
				mutate := func() {
					s := v.readShow()
					switch change {
					case "membership":
						v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
							return RoomMemberAccess{}, nil
						})
					case "time":
						v.clock.t = friStart
					case "calendar":
						v.f.showEntries = briefPort{}
					case "channel":
						s.Channel.Handle = "changed"
					case "level":
						s.Level.Source = "changed"
					case "terms":
						if s.Terms == nil {
							s.Terms = &dbo4qnastage.ShowTerms{Version: "foreign"}
						} else {
							s.Terms.By = "other"
						}
					case "cancelled":
						s.State = dbo4qnastage.ShowStateCancelled
					case "code":
						s.Code = "../bad"
					}
					v.setRecord(dal4qnastage.NewShowKey(v.show), s)
				}
				switch phase {
				case "before prepare":
					port.beforePrepare = mutate
				case "after prepare":
					port.afterPrepare = mutate
				case "during open":
					port.duringOpen = mutate
				}
				out, err := v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
				require.Error(t, err)
				require.Empty(t, out.URL)
				if phase != "during open" {
					require.Zero(t, port.opens)
				}
			})
		}
	}
}

func TestDirectCheckoutRetainsPendingOnLostReplies(t *testing.T) {
	v, port, req := newDirectCheckout(t)
	port.openErr = errors.New("private provider request or lost reply")
	out, err := v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
	require.ErrorIs(t, err, ErrTryAgain)
	require.Empty(t, out.URL)
	s := v.readShow()
	require.NotNil(t, s.Charge)
	require.Equal(t, "checkout", s.Charge.State)
	require.Equal(t, dbo4qnastage.ShowStatePlanning, s.State)
	port.openErr = nil
	out, err = v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
	require.NoError(t, err)
	require.Equal(t, s.Charge.ID, out.ChargeID)
	require.Equal(t, s, v.readShow())
}

func TestDirectCheckoutQuoteRefusesUnboundAndIneligibleFacts(t *testing.T) {
	for _, name := range []string{"disabled", "no audience", "terms missing", "unsafe terms link", "no membership port", "missing show", "wrong entry", "cancelled entry", "audience unavailable", "invalid audience", "price changed", "closed original", "unsupported product state", "confirmed timestamp"} {
		t.Run(name, func(t *testing.T) {
			v, port, _ := newDirectCheckout(t)
			req := testReq
			s := v.readShow()
			switch name {
			case "disabled":
				v.f.singleShowCheckout = nil
			case "no audience":
				v.f.singleShowAudience = nil
			case "terms missing":
				v.f.singleShowCheckout.Terms.Text = ""
			case "unsafe terms link":
				v.f.singleShowCheckout.Terms.TermsURL = "https://user:pass@example.invalid/"
			case "no membership port":
				v.f.roomMemberAccess = nil
			case "missing show":
				req.ShowID = "sh_aaaaaaaaaaaaaaaaaaaa"
			case "wrong entry":
				v.f.showEntries = briefPort{brief: &calendariusmodels.HappeningBrief{ID: "foreign", Start: friStart}}
			case "cancelled entry":
				v.f.showEntries = briefPort{brief: &calendariusmodels.HappeningBrief{ID: v.show.ShowID, Start: friStart, Canceled: true}}
			case "audience unavailable":
				v.f.singleShowAudience = singleTierEvidence{err: showpurchase.ErrAudienceUnavailable}
			case "invalid audience":
				v.f.singleShowAudience = singleTierEvidence{tier: "6"}
			case "price changed":
				s.Charge = &dbo4qnastage.ShowCharge{ID: "dc_unit_original", State: "checkout"}
				s.Terms = &dbo4qnastage.ShowTerms{Version: unitSingleTerms().Version, RefundTerms: unitSingleTerms().RefundTerms, By: organiser.UserID, At: v.clock.now()}
				s.Level.PriceMinor = 999
				s.Level.Currency = "EUR"
			case "closed original":
				s.Charge = &dbo4qnastage.ShowCharge{ID: "dc_unit_original", State: "cancelled"}
			case "unsupported product state":
				s.Charge = &dbo4qnastage.ShowCharge{ID: "dc_unit_original", State: "awaiting_payment"}
			case "confirmed timestamp":
				at := v.clock.now().Add(123 * time.Nanosecond)
				s.Level.ConfirmedAt = &at
			}
			v.setRecord(dal4qnastage.NewShowKey(v.show), s)
			quote, err := v.f.QuoteSingleShowCheckout(t.Context(), organiser, req, "")
			if name == "confirmed timestamp" {
				require.NoError(t, err)
				require.Len(t, quote.QuoteRevision, 64)
			} else {
				require.Error(t, err)
				require.Equal(t, SingleShowCheckoutQuote{}, quote)
			}
			require.Zero(t, port.opens)
		})
	}
	v, _, _ := newDirectCheckout(t)
	_, err := v.f.QuoteSingleShowCheckout(t.Context(), Caller{}, testReq, "")
	require.ErrorIs(t, err, ErrShowNotFound)
}

func TestDirectCheckoutConcurrentOriginalCannotReplaceFirstConsent(t *testing.T) {
	v, port, req := newDirectCheckout(t)
	// Another first request commits the product binding while this request is
	// entering its native preparation callback. The current request must not
	// overwrite it or issue for a different source ID.
	port.beforePrepare = func() {
		s := v.readShow()
		s.Level.PriceMinor = 1900
		s.Level.Currency = "EUR"
		s.Terms = &dbo4qnastage.ShowTerms{Version: req.Terms.Version, RefundTerms: req.Terms.RefundTerms, By: organiser.UserID, At: v.clock.now().UTC().Truncate(time.Microsecond)}
		s.Charge = &dbo4qnastage.ShowCharge{ID: "dc_other_original", State: "checkout"}
		v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	}
	out, err := v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	require.Empty(t, out.URL)
	require.Zero(t, port.opens)
	require.Equal(t, "dc_other_original", v.readShow().Charge.ID)
	port.beforePrepare = nil
	port.prepareErr = p.ErrDirectChargePreparationClosed
	out, err = v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
	require.ErrorIs(t, err, ErrInvalidState)
	require.Empty(t, out.URL)
}

func TestStoppedAdmissionRefusesDirectQuoteAndOpen(t *testing.T) {
	v, port, req := newDirectCheckout(t)
	stopped := NewFacade(v.db, Options{PurchaseAdmission: showpurchase.AdmissionPolicy{Stopped: true}, SingleShowCheckout: v.f.singleShowCheckout, SingleShowAudience: v.f.singleShowAudience})
	quote, err := stopped.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.ErrorIs(t, err, showpurchase.ErrAdmissionStopped)
	require.Empty(t, quote.QuoteRevision)
	answer, err := stopped.OpenSingleShowCheckout(t.Context(), organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrAdmissionStopped)
	require.Empty(t, answer.URL)
	require.Nil(t, port.prepared)
	require.Zero(t, port.opens)
}
