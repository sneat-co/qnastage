package api4qnastage

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/stretchr/testify/require"
)

type boardCreditProbe struct {
	buyer                   p.CreditBuyer
	target                  p.CreditTarget
	order, request, release string
	units                   int64
	customOffer             *p.CreditOffer
}

func (c *boardCreditProbe) CreditOffer() p.CreditOffer {
	if c.customOffer != nil {
		return *c.customOffer
	}
	return p.CreditOffer{Units: 50, AmountMinor: 500, Currency: "EUR"}
}
func (c *boardCreditProbe) CheckoutCredits(_ context.Context, b p.CreditBuyer, t p.CreditTarget, r string, o p.CreditOffer) (p.AudienceCreditCheckout, error) {
	c.buyer, c.target, c.request = b, t, r
	if o != c.CreditOffer() {
		return p.AudienceCreditCheckout{}, facade4qnastage.ErrBadRequest
	}
	return p.AudienceCreditCheckout{OrderID: "lot1", URL: "https://checkout.example.test"}, nil
}
func (c *boardCreditProbe) CreditStatus(_ context.Context, b p.CreditBuyer, t p.CreditTarget, id string) (p.AudienceCreditLot, error) {
	c.buyer, c.target, c.order = b, t, id
	return p.AudienceCreditLot{OrderID: id, State: "pending"}, nil
}
func (c *boardCreditProbe) CreditStatusByRequest(_ context.Context, b p.CreditBuyer, t p.CreditTarget, req string) (p.AudienceCreditLot, error) {
	c.buyer, c.target, c.request = b, t, req
	return p.AudienceCreditLot{OrderID: "original", State: "pending"}, nil
}
func (c *boardCreditProbe) ListCredits(_ context.Context, b p.CreditBuyer, t p.CreditTarget, cursor string) (p.AudienceCreditPage, error) {
	c.buyer, c.target, c.request = b, t, cursor
	return p.AudienceCreditPage{Lots: []p.AudienceCreditLot{}}, nil
}
func (c *boardCreditProbe) ReserveCredits(_ context.Context, b p.CreditBuyer, t p.CreditTarget, id, request string, n int64) (p.AudienceCreditLot, error) {
	c.buyer, c.target, c.order, c.request, c.units = b, t, id, request, n
	return p.AudienceCreditLot{OrderID: id, ReservationState: "reserved", RequestID: request, Units: n}, nil
}
func (c *boardCreditProbe) ReleaseCredits(_ context.Context, b p.CreditBuyer, t p.CreditTarget, id, request string, n int64, release string) (p.AudienceCreditLot, error) {
	c.buyer, c.target, c.order, c.request, c.units, c.release = b, t, id, request, n, release
	return p.AudienceCreditLot{OrderID: id, ReservationState: "released", RequestID: request, Units: n}, nil
}

func TestSignedAudienceCredits(t *testing.T) {
	e := newEnv(t)
	id := e.submit(uidViewerA, "original", "Original question?")
	body := func(who string, input any) string {
		b, err := json.Marshal(map[string]any{"code": e.code, "questionID": id, "expectedUserID": who, "input": input})
		require.NoError(t, err)
		return string(b)
	}
	o := options(e.clock, 2)
	empty := struct{}{}
	require.Equal(t, 404, e.do(http.MethodPost, "question_boost_offer", uidOutsider, body(uidOutsider, empty)).Code)
	c := new(boardCreditProbe)
	o.TestAudienceCredits = c
	o.EnableQuestionLiveTakes = true
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	e.api = New(db, o)
	require.Equal(t, 404, e.do(http.MethodPost, "question_boost_offer", uidOutsider, body(uidOutsider, empty)).Code)
	o.FullSignIn = func(t *sneatauth.Token) bool { return t.UID == uidOutsider }
	e.api = New(db, o)
	for _, x := range []struct {
		caller, expected string
		code             int
	}{{"", uidOutsider, 401}, {uidViewerA, uidViewerA, 403}, {uidOutsider, uidViewerA, 403}} {
		require.Equal(t, x.code, e.do(http.MethodPost, "question_boost_lots", x.caller, body(x.expected, empty)).Code)
	}
	require.Empty(t, c.buyer)
	require.Equal(t, 403, e.do(http.MethodPost, "take_question_live", uidOutsider, `{"code":"`+e.code+`","questionID":"`+id+`"}`).Code)
	do := func(path string, input any) string {
		w := e.must(http.MethodPost, path, uidOutsider, body(uidOutsider, input))
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		return w.Body.String()
	}
	// An unenrolled show offers release only and checks out and reserves
	// nothing; reads and a release still answer.
	require.JSONEq(t, `{"units":0,"amountMinor":0,"currency":"","available":false,"releaseOnly":true}`, do("question_boost_offer", empty))
	for _, x := range []struct {
		path  string
		input any
	}{{"checkout_question_credits", boostPurchase{RequestID: "unenrolled", Offer: c.CreditOffer()}}, {"reserve_question_boost", boostReserve{"lot1", "r0", 1}}} {
		require.Equal(t, 409, e.do(http.MethodPost, x.path, uidOutsider, body(uidOutsider, x.input)).Code, x.path)
	}
	require.Empty(t, c.request)
	do("question_boost_lots", boostList{})
	do("release_question_boost", boostRelease{"lot1", "r0", 1, "release0"})
	require.Equal(t, "release0", c.release)
	o.QuestionBoostRankShows = []dal4qnastage.ShowRef{testShow}
	e.api = New(db, o)
	require.Contains(t, do("question_boost_offer", empty), `"amountMinor":500`)
	for _, small := range []p.CreditOffer{{Units: 13, AmountMinor: 130, Currency: "EUR"}, {Units: 50, AmountMinor: 499, Currency: "EUR"}, {Units: 60, AmountMinor: 600, Currency: "USD"}} {
		c.customOffer = &small
		require.Contains(t, do("question_boost_offer", empty), `"available":false`)
		require.Equal(t, 400, e.do(http.MethodPost, "checkout_question_credits", uidOutsider, body(uidOutsider, boostPurchase{RequestID: "rejectme", Offer: small})).Code)
	}
	c.customOffer = nil
	do("checkout_question_credits", boostPurchase{RequestID: "purchase1", Offer: c.CreditOffer()})
	require.Equal(t, "purchase1", c.request)
	do("question_boost_status", boostOrder{OrderID: "lot1"})
	do("question_boost_status", boostOrder{RequestID: "originalrequest"})
	require.Equal(t, "originalrequest", c.request)
	require.Equal(t, 400, e.do(http.MethodPost, "question_boost_status", uidOutsider, body(uidOutsider, boostOrder{OrderID: "o", RequestID: "r"})).Code)
	do("question_boost_lots", boostList{"cursor2"})
	require.Equal(t, "cursor2", c.request)
	do("reserve_question_boost", boostReserve{"lot1", "r1", 3})
	do("release_question_boost", boostRelease{"lot1", "r1", 3, "release1"})
	require.Equal(t, p.CreditBuyer{SpaceID: string(testShow.SpaceID), ViewerID: uidOutsider}, c.buyer)
	require.Equal(t, p.CreditTarget{SpaceID: string(testShow.SpaceID), ServiceID: testShow.ShowID, SubjectID: id}, c.target)
	require.Equal(t, "release1", c.release)
	require.Equal(t, int64(3), c.units)
	require.Equal(t, 400, e.do(http.MethodPost, "reserve_question_boost", uidOutsider, body(uidOutsider, map[string]any{"payer": "other"})).Code)
	id = "bad"
	require.Equal(t, 400, e.do(http.MethodPost, "question_boost_offer", uidOutsider, body(uidOutsider, empty)).Code)
}

func TestPublicBoardBoostTotalsAreNoStore(t *testing.T) {
	e := newEnv(t)
	id := e.approved("rankme")
	o := options(e.clock, 2)
	o.QuestionBoostRankShows = []dal4qnastage.ShowRef{testShow}
	o.QuestionBoostRanking = func(_ context.Context, tx dal.ReadTransaction, targets []p.CreditTarget) ([]int64, error) {
		require.NotNil(t, tx)
		require.Equal(t, []p.CreditTarget{{SpaceID: string(testShow.SpaceID), ServiceID: testShow.ShowID, SubjectID: id}}, targets)
		return []int64{9}, nil
	}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	response := e.must(http.MethodGet, "board/"+e.code+"/live", "", "")
	require.Contains(t, response.Body.String(), `"boostRanking":{"available":true,"scores":{"`+id+`":3}}`)
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	require.Empty(t, response.Header().Get("CDN-Cache-Control"))
}
