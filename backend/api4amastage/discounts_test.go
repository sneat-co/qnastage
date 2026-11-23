package api4amastage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	s "github.com/sneat-co/amastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

// studioDiscounts answers the Studio routes from memory.
type studioDiscounts struct {
	f.FirstDiscounts
	created   time.Time
	revokeErr error
	remote    dbmodels.RemoteClientInfo
	list      *discount4invitus.AMAStageDiscounts
}

func (d *studioDiscounts) MintVoucher(_ facade.ContextWithUser, _ string, remote func() dbmodels.RemoteClientInfo) (facade4invitus.InviteEntry, error) {
	d.remote = remote()
	return facade4invitus.InviteEntry{}, nil
}
func (d *studioDiscounts) CreateDiscountCode(_ facade.ContextWithUser, _, source string, _ func() dbmodels.RemoteClientInfo) (facade4invitus.InviteEntry, error) {
	entry := facade4invitus.NewMassInviteEntryWithDbo("ABCDEFGH", &dbo4invitus.InviteDbo{Status: dbo4invitus.InviteStatusPending, CreatedAt: d.created})
	return entry, nil
}
func (d *studioDiscounts) RevokeDiscount(facade.ContextWithUser, string, string) (facade4invitus.InviteEntry, error) {
	return facade4invitus.InviteEntry{}, d.revokeErr
}
func (d *studioDiscounts) ListAMAStageDiscounts(context.Context, string) (discount4invitus.AMAStageDiscounts, error) {
	if d.list != nil {
		return *d.list, nil
	}
	return discount4invitus.AMAStageDiscounts{Voucher: discount4invitus.VoucherSummary{Month: "2026-11", State: discount4invitus.VoucherLeft, ID: "ABCDEFGHJK"}, Codes: []discount4invitus.DiscountCodeSummary{}}, nil
}

type noChannels struct{ f.ChannelDiscounts }

func TestStudioDiscountRoutes(t *testing.T) {
	e := newEnv(t)
	o := options(e.clock, 3)
	require.Equal(t, 404, e.do(http.MethodGet, PathListDiscounts, uidOwner, "").Code) // off without the ports
	d := &studioDiscounts{}
	o.FirstDiscounts, o.ChannelDiscounts = d, noChannels{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)

	require.Equal(t, 401, e.do(http.MethodGet, PathListDiscounts, "", "").Code)
	list := e.must(http.MethodGet, PathListDiscounts, uidOwner, "")
	require.JSONEq(t, `{"voucher":{"month":"2026-11","state":"left","id":"ABCDEFGHJK","expires":"0001-01-01T00:00:00Z"},"codes":[]}`, list.Body.String())
	voucher := e.must(http.MethodPost, PathCreateVoucher, uidOwner, `{}`)
	var v discount4invitus.VoucherSummary
	require.NoError(t, json.Unmarshal(voucher.Body.Bytes(), &v))
	require.Equal(t, discount4invitus.VoucherLeft, v.State)
	require.NotEmpty(t, d.remote.HostOrApp)
	require.Equal(t, 400, e.do(http.MethodPost, PathCreateDiscountCode, uidOwner, `{"source":"Bad Tag"}`).Code)
	code := e.must(http.MethodPost, PathCreateDiscountCode, uidOwner, `{"source":"youtube"}`)
	require.Contains(t, code.Body.String(), `"id":"ABCDEFGH"`)
	require.JSONEq(t, `{"id":"ABCDEFGH","revoked":true}`, e.must(http.MethodPost, PathRevokeDiscount, uidOwner, `{"id":"ABCDEFGH"}`).Body.String())
	require.Equal(t, 404, e.do(http.MethodPost, PathRevokeDiscount, uidOwner, `{"id":"bad"}`).Code)
	d.revokeErr = discount4invitus.ErrDiscountInUse
	w := e.do(http.MethodPost, PathRevokeDiscount, uidOwner, `{"id":"ABCDEFGHJK"}`)
	require.Equal(t, 409, w.Code)
	require.Contains(t, w.Body.String(), "discount_in_use")
	require.Equal(t, http.StatusServiceUnavailable, classify(f.ErrDiscountsUnavailable).Status)
}

func TestPackQuoteTakesDiscountCodes(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{s.Summary{PurchaseID: "in_fixture", Plan: "pack5", Tier: "0", TotalUnits: 5, PeriodStart: start, PeriodEnd: start.Add(time.Hour)}, s.Quote{}}
	o.PurchaseAudienceCheckout = newTestAudienceCheckout(t, o.ShowPurchases)
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	w := e.must(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, fmt.Sprintf(`{"spaceID":%q,"plan":"pack5","requestID":"r1","channel":{"platform":"youtube","handle":"@test"},"discountCodes":["ABCDEFGH"]}`, spaceID))
	var q s.AudienceQuote
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &q))
	require.Nil(t, q.Discount) // this checkout cannot hold a discount
	require.Equal(t, 400, e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, fmt.Sprintf(`{"spaceID":%q,"plan":"pack5","requestID":"r2","channel":{"platform":"youtube","handle":"@test"},"discountCodes":["A","B","C"]}`, spaceID)).Code)
}

// discountsScenario pins the Studio discount routes the UI calls.
func discountsScenario(t *testing.T) []recorded {
	e := newEnv(t)
	o := options(e.clock, 3)
	created := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	// A November voucher expires at the end of December (end of next UTC month).
	o.FirstDiscounts = &studioDiscounts{created: created, list: &discount4invitus.AMAStageDiscounts{
		Voucher: discount4invitus.VoucherSummary{Month: "2026-11", State: discount4invitus.VoucherLeft, ID: "ABCDEFGHJK", Expires: discount4invitus.VoucherExpires(created)},
		Codes:   []discount4invitus.DiscountCodeSummary{{ID: "ABCDEFGH", Source: "youtube", Status: dbo4invitus.InviteStatusPending, ReservedCount: 1, AcceptedCount: 3, CreatedAt: created}},
	}}
	o.ChannelDiscounts = noChannels{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	return []recorded{
		{"list_discounts", e.must(http.MethodGet, PathListDiscounts, uidOwner, "")},
		{"create_voucher", e.must(http.MethodPost, PathCreateVoucher, uidOwner, `{}`)},
		{"create_discount_code", e.must(http.MethodPost, PathCreateDiscountCode, uidOwner, `{"source":"youtube"}`)},
		{"revoke_discount", e.must(http.MethodPost, PathRevokeDiscount, uidOwner, `{"id":"ABCDEFGH"}`)},
	}
}
