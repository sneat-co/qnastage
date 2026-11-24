package api4qnastage

import (
	"context"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

// The app opens a pack checkout only on the server's answer: the packs are
// named once every LIVE pack port is wired and admission is open, and never
// otherwise. Plans and single shows are never named.
func TestCheckoutPlansNamesPacksOnlyWhenTheVerifiedCheckoutIsOpen(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	o.PurchaseAudienceCheckout = newTestAudienceCheckout(t, o.ShowPurchases)
	answer := func(o f.Options) string {
		e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		r := e.must(http.MethodGet, PathCheckoutPlans, "", "")
		require.Equal(t, "*", r.Header().Get("Access-Control-Allow-Origin"))
		require.Equal(t, "no-store", r.Header().Get("Cache-Control"))
		return r.Body.String()
	}
	require.JSONEq(t, `{"open":["pack1","pack5","pack10"]}`, answer(o))
	for name, change := range map[string]func(*f.Options){
		"admission stopped":    func(o *f.Options) { o.PurchaseAdmission = s.AdmissionPolicy{Stopped: true} },
		"no purchases":         func(o *f.Options) { o.ShowPurchases = nil },
		"no verified checkout": func(o *f.Options) { o.PurchaseAudienceCheckout = nil },
		"no audience check":    func(o *f.Options) { o.RedemptionAudience = nil },
		"no purchased shows":   func(o *f.Options) { o.PurchasedShows = nil },
		"no show room":         func(o *f.Options) { o.ShowRoom = nil },
		"no terminal room":     func(o *f.Options) { o.TerminalRoom = nil },
		"no streamer":          func(o *f.Options) { o.Streamer = nil },
	} {
		closed := o
		change(&closed)
		require.JSONEq(t, `{"open":[]}`, answer(closed), name)
	}
}

type openPlansCheckout struct {
	s.VerifiedCheckout
	plans []string
}

func (c openPlansCheckout) OpenPlans() []string { return c.plans }

type bareVerifiedCheckout struct{ s.VerifiedCheckout }

func TestCheckoutPlansOpensSubscriptionsWhenCheckoutReportsThem(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	o.PurchaseAudienceCheckout = openPlansCheckout{
		VerifiedCheckout: newTestAudienceCheckout(t, o.ShowPurchases),
		plans:            []string{"pack1", "pack5", "pack10", "weekly", "monthly"},
	}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	r := e.must(http.MethodGet, PathCheckoutPlans, "", "")
	require.JSONEq(t, `{"open":["pack1","pack5","pack10","weekly","monthly"]}`, r.Body.String())

	// A VerifiedCheckout without OpenPlans falls back to packs-only.
	o.PurchaseAudienceCheckout = bareVerifiedCheckout{newTestAudienceCheckout(t, o.ShowPurchases)}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	r = e.must(http.MethodGet, PathCheckoutPlans, "", "")
	require.JSONEq(t, `{"open":["pack1","pack5","pack10"]}`, r.Body.String())
}
