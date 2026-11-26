package admin4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type assignmentProbe struct {
	payer, admin string
	at           time.Time
}

func (p *assignmentProbe) Assign(_ context.Context, payer, admin string, offer AssignedPrivatePackOffer, at time.Time) (AssignedPrivatePackOffer, error) {
	p.payer, p.admin, p.at = payer, admin, at
	return offer, nil
}

func TestAssignPrivatePackOfferConfirmsVerifiedEmail(t *testing.T) {
	const email = "buyer@example.com"
	const id = "9a557ce7-641a-446e-9968-f9d593a75853"
	probe := new(assignmentProbe)
	users := &fakeUsers{
		byEmail: map[string]string{email: "buyer"},
		people:  map[string]UserFacts{"buyer": {UserID: "buyer", EmailVerified: true}},
	}
	cfg := Config{Users: users, PrivatePackOffers: probe, Now: func() time.Time { return t0 }}
	svc := NewService(nil, cfg)
	ctx := t.Context()
	req := AssignPrivatePackOfferRequest{Email: " Buyer@Example.com ", UserID: "buyer", Plan: "pack5", PaidMinor: 100, RequestID: id}
	for _, plan := range []string{"pack1", "pack5", "pack10"} {
		req.Plan = plan
		offer, err := svc.AssignPrivatePackOffer(ctx, "buyer", req)
		require.NoError(t, err)
		require.Equal(t, AssignedPrivatePackOffer{ID: id, Plan: plan, PaidMinor: 100}, offer)
		require.Equal(t, &assignmentProbe{payer: "buyer", admin: "buyer", at: t0}, probe)
	}

	_, err := NewService(nil, Config{}).AssignPrivatePackOffer(ctx, "buyer", req)
	require.ErrorIs(t, err, ErrUnavailable)
	for _, edit := range []func(*AssignPrivatePackOfferRequest){
		func(r *AssignPrivatePackOfferRequest) { r.Plan = "monthly" },
		func(r *AssignPrivatePackOfferRequest) { r.RequestID = "invalid" },
		func(r *AssignPrivatePackOfferRequest) { r.PaidMinor = 49 },
		func(r *AssignPrivatePackOfferRequest) { r.PaidMinor = 10_000_000 },
		func(r *AssignPrivatePackOfferRequest) { r.UserID = "different" },
		func(r *AssignPrivatePackOfferRequest) { r.Email = "nobody@example.com" },
	} {
		bad := req
		edit(&bad)
		_, err := svc.AssignPrivatePackOffer(ctx, "buyer", bad)
		require.ErrorIs(t, err, ErrBadRequest)
	}

	users.findErr = errBoom
	_, err = svc.AssignPrivatePackOffer(ctx, "buyer", req)
	require.ErrorIs(t, err, ErrUnavailable)
	users.findErr, users.err = nil, errBoom
	_, err = svc.AssignPrivatePackOffer(ctx, "buyer", req)
	require.ErrorIs(t, err, ErrUnavailable)
	users.err = nil
	users.people["buyer"] = UserFacts{UserID: "buyer", EmailVerified: false}
	_, err = svc.AssignPrivatePackOffer(ctx, "buyer", req)
	require.ErrorIs(t, err, ErrBadRequest)
}
