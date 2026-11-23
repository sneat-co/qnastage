// Copyright 2026 Sneat.co
package api4amastage

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/stretchr/testify/require"
)

// guestHTTPPort is a one-invite Invitus and the admission step.
type guestHTTPPort struct {
	inv      f.GuestInviteRecord
	minted   bool
	admitted string
	stage    *httpStage
}

func (p *guestHTTPPort) Mint(_ context.Context, show dal4amastage.ShowRef, inviter, _ string) (f.GuestInviteRecord, error) {
	p.inv = f.GuestInviteRecord{InviteID: "inv1", Pin: "pin1", Show: show, InviterUID: inviter, Status: f.GuestInvitePending,
		Created: time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)}
	p.minted = true
	return p.inv, nil
}
func (p *guestHTTPPort) List(context.Context, dal4amastage.ShowRef) ([]f.GuestInviteRecord, error) {
	if !p.minted {
		return nil, nil
	}
	return []f.GuestInviteRecord{p.inv}, nil
}
func (p *guestHTTPPort) Revoke(_ context.Context, _ dal4amastage.ShowRef, id string) error {
	if id != p.inv.InviteID {
		return f.ErrGuestInviteInvalid
	}
	p.inv.Status = f.GuestInviteRevoked
	return nil
}
func (p *guestHTTPPort) Resolve(_ context.Context, id, pin string) (f.GuestInviteRecord, error) {
	if !p.minted || id != p.inv.InviteID || pin != p.inv.Pin {
		return f.GuestInviteRecord{}, f.ErrGuestInviteInvalid
	}
	return p.inv, nil
}
func (p *guestHTTPPort) Claim(_ context.Context, id, pin, uid string, accept bool) (f.GuestInviteRecord, error) {
	if _, err := p.Resolve(context.Background(), id, pin); err != nil {
		return p.inv, err
	}
	if p.inv.ClaimedBy == "" {
		p.inv.ClaimedBy, p.inv.Status = uid, f.GuestInviteDeclined
		if accept {
			p.inv.Status = f.GuestInviteAccepted
		}
	}
	return p.inv, nil
}
func (p *guestHTTPPort) AdmitGuest(ctx context.Context, show dal4amastage.ShowRef, _, guest string, stillAccepted func(context.Context, dal.ReadSession) error) error {
	if err := stillAccepted(ctx, nil); err != nil {
		return err
	}
	p.admitted = guest
	return nil
}
func (p *guestHTTPPort) AcceptedInTx(_ context.Context, _ dal.ReadSession, show dal4amastage.ShowRef, id, uid string) error {
	if id != p.inv.InviteID || show != p.inv.Show || p.inv.Status != f.GuestInviteAccepted || p.inv.ClaimedBy != uid {
		return f.ErrGuestInviteClosed
	}
	return nil
}

func guestHTTPEnv(t *testing.T) (*env, *guestHTTPPort) {
	e := newEnv(t)
	p := new(guestHTTPPort)
	o := options(e.clock, 2)
	o.StaffGrants = &viewersHTTPPort{}
	o.GuestInvites, o.GuestAdmission, o.GuestInviteTxReader = p, p, p
	stage := &httpStage{}
	p.stage = stage
	o.CallInTurns, o.GuestRemoval = stage, stage
	o.BroadcastConsentWithdrawal = httpConsent{uidViewerA: true}
	o.FullSignIn = func(tok *sneatauth.Token) bool { return tok.UID != uidOutsider } // the outsider signed in anonymously
	o.CallerBroadcastWording = f.CallerBroadcastNoticeID
	o.CallInConsents = syntheticCallInConsent{}
	o.CallInEntitlements = guestAccess{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	s := e.storedShow(showID)
	s.Level = &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}
	require.NoError(t, e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(testShow), s))
	}))
	return e, p
}

// The guest invite journey over HTTP: the owner mints and lists; the invited
// person reads, accepts and consents; the owner revokes; refusals map to
// their codes.
func TestGuestInviteRoutes(t *testing.T) {
	e, p := guestHTTPEnv(t)
	create := fmt.Sprintf(`{"code":%q,"requestID":"rq-guest-1"}`, e.code)
	w := e.must(http.MethodPost, PathCreateGuestInvite, uidOwner, create)
	require.JSONEq(t, `{"inviteID":"inv1","pin":"pin1","status":"pending","created":"2026-11-19T10:00:00Z"}`, w.Body.String())
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, PathCreateGuestInvite, uidMember, create).Code)

	w = e.must(http.MethodGet, PathShowGuests+"?code="+e.code, uidOwner, "")
	require.JSONEq(t, `{"invites":[{"inviteID":"inv1","pin":"pin1","status":"pending","created":"2026-11-19T10:00:00Z"}],
		"guests":[{"contactID":"contact1","name":"Ann Viewer","onStage":false,"broadcast":"absent"}],"limit":20,"stageRev":0}`, w.Body.String())
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, PathShowGuests+"?code="+e.code, uidMember, "").Code)

	invite := fmt.Sprintf(`{"code":%q,"inviteID":"inv1","pin":"pin1"}`, e.code)
	w = e.must(http.MethodPost, PathGuestInvite, uidViewerA, invite)
	require.JSONEq(t, `{"status":"pending"}`, w.Body.String())
	w = e.do(http.MethodPost, PathGuestInvite, uidViewerA, fmt.Sprintf(`{"code":%q,"inviteID":"inv1","pin":"nope"}`, e.code))
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Contains(t, w.Body.String(), `"code":"guest_invite_invalid"`)

	w = e.must(http.MethodPost, PathAcceptGuestInvite, uidViewerA, invite)
	require.JSONEq(t, `{"status":"accepted","mine":true}`, w.Body.String())
	require.Equal(t, uidViewerA, p.admitted)
	w = e.must(http.MethodPost, PathDeclineGuestInvite, uidViewerA, invite) // already accepted: the answer stays
	require.JSONEq(t, `{"status":"accepted","mine":true}`, w.Body.String())
	w = e.do(http.MethodPost, PathAcceptGuestInvite, uidViewerB, invite)
	require.Equal(t, http.StatusGone, w.Code)

	consent := fmt.Sprintf(`{"code":%q,"wording":%q}`, e.code, f.CallerBroadcastNoticeID)
	w = e.must(http.MethodPost, PathGiveGuestBroadcastConsent, uidViewerA, consent)
	require.JSONEq(t, `{"consent":"yes"}`, w.Body.String())
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, PathGiveGuestBroadcastConsent, uidViewerB, consent).Code)

	revoke := fmt.Sprintf(`{"code":%q,"inviteID":"inv1"}`, e.code)
	w = e.must(http.MethodPost, PathRevokeGuestInvite, uidOwner, revoke)
	require.JSONEq(t, `{"inviteID":"inv1","status":"revoked"}`, w.Body.String())
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, PathRevokeGuestInvite, uidMember, revoke).Code)
	require.Equal(t, http.StatusGone, e.do(http.MethodPost, PathAcceptGuestInvite, uidViewerA, invite).Code)

	require.Equal(t, http.StatusUnauthorized, e.do(http.MethodPost, PathAcceptGuestInvite, "", invite).Code)
	w = e.do(http.MethodPost, PathAcceptGuestInvite, uidOutsider, invite)
	require.Equal(t, http.StatusForbidden, w.Code)
	require.Contains(t, w.Body.String(), `"code":"full_sign_in_required"`)
	e.update(dal4amastage.NewShowKey(testShow), update.ByFieldName("state", dbo4amastage.ShowStatePlanning))
	w = e.do(http.MethodPost, PathDeclineGuestInvite, uidViewerA, invite)
	require.Equal(t, http.StatusConflict, w.Code)
	require.Contains(t, w.Body.String(), `"code":"guest_invite_not_yet"`)
	require.Equal(t, http.StatusMethodNotAllowed, e.do(http.MethodGet, PathAcceptGuestInvite, uidViewerA, "").Code)
	require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, PathGuestInvite, uidViewerA, `{"code":"x","pin":"p","extra":1}`).Code)
}

// guestScenario records the guest invite routes for the client contract
// (testdata/contract): the owner mints and lists, the invited person reads,
// accepts and consents, a second invite is declined, the owner revokes.
func guestScenario(t *testing.T) []recorded {
	e, _ := guestHTTPEnv(t)
	create := fmt.Sprintf(`{"code":%q,"requestID":"rq-guest-1"}`, e.code)
	created := e.must(http.MethodPost, PathCreateGuestInvite, uidOwner, create)
	listed := e.must(http.MethodGet, PathShowGuests+"?code="+e.code, uidOwner, "")
	invite := fmt.Sprintf(`{"code":%q,"inviteID":"inv1","pin":"pin1"}`, e.code)
	read := e.must(http.MethodPost, PathGuestInvite, uidViewerA, invite)
	accepted := e.must(http.MethodPost, PathAcceptGuestInvite, uidViewerA, invite)
	consented := e.must(http.MethodPost, PathGiveGuestBroadcastConsent, uidViewerA,
		fmt.Sprintf(`{"code":%q,"wording":%q}`, e.code, f.CallerBroadcastNoticeID))
	// A second show env with its own one invite: declined, then revoked.
	d, _ := guestHTTPEnv(t)
	d.must(http.MethodPost, PathCreateGuestInvite, uidOwner, fmt.Sprintf(`{"code":%q,"requestID":"rq-guest-2"}`, d.code))
	declined := d.must(http.MethodPost, PathDeclineGuestInvite, uidViewerB, fmt.Sprintf(`{"code":%q,"inviteID":"inv1","pin":"pin1"}`, d.code))
	revoked := d.must(http.MethodPost, PathRevokeGuestInvite, uidOwner, fmt.Sprintf(`{"code":%q,"inviteID":"inv1"}`, d.code))
	return []recorded{
		{"create_guest_invite", created},
		{"show_guests", listed},
		{"guest_invite", read},
		{"accept_guest_invite", accepted},
		{"give_guest_broadcast_consent", consented},
		{"decline_guest_invite", declined},
		{"revoke_guest_invite", revoked},
	}
}
