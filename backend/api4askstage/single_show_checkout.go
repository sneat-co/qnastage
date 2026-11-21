package api4askstage

import (
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const PathOpenSingleShowCheckout = "open_single_show_checkout"

type openSingleShowCheckoutBody struct {
	SpaceID       coretypes.SpaceID        `json:"spaceID"`
	ShowID        string                   `json:"showID"`
	Channel       dbo4askstage.ShowChannel `json:"channel"`
	Tier          string                   `json:"tier"`
	PriceCents    int                      `json:"priceCents"`
	Currency      string                   `json:"currency"`
	QuoteRevision string                   `json:"quoteRevision"`
	Terms         f.SingleShowConsent      `json:"terms"`
	Demo          bool                     `json:"demo,omitempty"`
	DiscountCodes []string                 `json:"discountCodes,omitempty"`
}

type singleShowCheckoutQuoteAnswer struct {
	SpaceID        coretypes.SpaceID         `json:"spaceID"`
	ShowID         string                    `json:"showID"`
	Channel        *dbo4askstage.ShowChannel `json:"channel,omitempty"`
	Tier           string                    `json:"tier,omitempty"`
	PriceCents     int                       `json:"priceCents"`
	Currency       string                    `json:"currency"`
	ScheduledStart time.Time                 `json:"scheduledStart"`
	QuoteRevision  string                    `json:"quoteRevision"`
	Terms          f.SingleShowCheckoutTerms `json:"terms"`
	Demo           bool                      `json:"demo,omitempty"`
	// Discount is the first-purchase discount (list priceCents, paidCents
	// charged), or the reason a presented one does not apply.
	Discount *showpurchase.FirstDiscount `json:"discount,omitempty"`
}

// quoteChannel is the quote's verified channel, or nil when there is none: a
// demo has no channel, and its quote must not carry an empty one.
func quoteChannel(c dbo4askstage.ShowChannel) *dbo4askstage.ShowChannel {
	if c.Platform == "" && c.Handle == "" {
		return nil
	}
	return &c
}

type singleShowCheckoutAnswer struct {
	SpaceID    coretypes.SpaceID         `json:"spaceID"`
	ShowID     string                    `json:"showID"`
	ChargeID   string                    `json:"chargeID"`
	State      string                    `json:"state"`
	URL        string                    `json:"url,omitempty"`
	RetryAfter int64                     `json:"retryAfter,omitempty"`
	ReturnPath string                    `json:"returnPath"`
	Terms      f.SingleShowCheckoutTerms `json:"terms"`
}

func (a *API) openSingleShowCheckout(w http.ResponseWriter, r *http.Request, facade *f.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, caller f.Caller, b openSingleShowCheckoutBody) (int, any, error) {
		out, err := facade.OpenSingleShowCheckout(r.Context(), caller, f.OpenSingleShowCheckoutRequest{
			ShowRequest: f.ShowRequest{SpaceID: b.SpaceID, ShowID: b.ShowID}, Channel: b.Channel, Tier: b.Tier, PriceCents: b.PriceCents, Currency: b.Currency, QuoteRevision: b.QuoteRevision, Terms: b.Terms, Demo: b.Demo, DiscountCodes: b.DiscountCodes,
		})
		if err != nil {
			return 0, nil, err
		}
		if out.URL != "" {
			u, parseErr := url.Parse(out.URL)
			if parseErr != nil || u.Scheme != "https" || u.Host != "checkout.stripe.com" || u.User != nil || !isTestCheckoutPath(u) {
				return 0, nil, errPurchasesUnavailable
			}
		}
		return http.StatusOK, singleShowCheckoutAnswer{SpaceID: out.Show.SpaceID, ShowID: out.Show.ShowID, ChargeID: out.ChargeID, State: out.State, URL: out.URL, RetryAfter: int64((out.RetryAfter + time.Second - 1) / time.Second), ReturnPath: out.ReturnPath, Terms: out.Terms}, nil
	})
}

// testCheckoutPath is a Stripe-hosted TEST Checkout Session path,
// /{segment}/pay/cs_test_{id}: Stripe serves both /c/pay/ and /g/pay/
// (observed on API 2026-10-28.endive), so only the segment's shape is fixed.
// Exactly three segments and an alphanumeric ID: no dot segments, encoded
// slashes or extra segments can turn it into another session. LIVE sessions
// (cs_live_) stay refused.
var testCheckoutPath = regexp.MustCompile(`^/[a-z]+/pay/cs_test_[A-Za-z0-9]+$`)

// isTestCheckoutPath judges the escaped path, as the browser will follow it.
func isTestCheckoutPath(u *url.URL) bool { return testCheckoutPath.MatchString(u.EscapedPath()) }
