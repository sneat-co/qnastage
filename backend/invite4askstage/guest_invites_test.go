// Copyright 2026 Sneat.co
package invite4askstage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

var testShow = dal4askstage.ShowRef{SpaceID: "sp1", ShowID: "sh1"}

func genuine() *dbo4invitus.InviteDbo {
	return &dbo4invitus.InviteDbo{
		InviteBase: dbo4invitus.InviteBase{Type: dbo4invitus.InviteTypeMass},
		FromUserID: "inviter",
		Status:     dbo4invitus.InviteStatusPending,
		Pin:        "pin123",
		Limit:      1,
		TargetType: dbo4invitus.TargetTypeAskStageGuest,
		TargetIDs:  []string{"sp1", "sh1", "inviter"},
	}
}

func seamGet(t *testing.T, inv *dbo4invitus.InviteDbo, err error) {
	t.Helper()
	old := guestGetInvite
	t.Cleanup(func() { guestGetInvite = old })
	guestGetInvite = func(context.Context, string) (*dbo4invitus.InviteDbo, error) { return inv, err }
}

func seamClaim(t *testing.T, fn func(facade.ContextWithUser, facade4invitus.ClaimInviteRequest) (facade4invitus.InviteEntry, error)) {
	t.Helper()
	old := guestClaimInvite
	t.Cleanup(func() { guestClaimInvite = old })
	guestClaimInvite = fn
}

func seamSetStatus(t *testing.T, fn func(context.Context, string, dbo4invitus.InviteStatus, dbo4invitus.InviteStatus, ...facade4invitus.InviteFieldArg) (facade4invitus.InviteEntry, error)) {
	t.Helper()
	old := guestSetInviteStatus
	t.Cleanup(func() { guestSetInviteStatus = old })
	guestSetInviteStatus = fn
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("no entropy") }

func TestMint(t *testing.T) {
	ctx := context.Background()
	g := GuestInvites{}

	t.Run("bad input", func(t *testing.T) {
		if _, err := g.Mint(ctx, testShow, "", "req"); !errors.Is(err, f.ErrBadRequest) {
			t.Fatalf("got %v", err)
		}
		if _, err := g.Mint(ctx, testShow, "inviter", ""); !errors.Is(err, f.ErrBadRequest) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("entropy error", func(t *testing.T) {
		old := guestPinEntropy
		t.Cleanup(func() { guestPinEntropy = old })
		guestPinEntropy = errReader{}
		if _, err := g.Mint(ctx, testShow, "inviter", "req"); err == nil || err.Error() != "no entropy" {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("create error", func(t *testing.T) {
		old := guestCreateInvite
		t.Cleanup(func() { guestCreateInvite = old })
		boom := errors.New("boom")
		guestCreateInvite = func(facade.ContextWithUser, string, facade4invitus.CreateMassInviteRequest, func() dbmodels.RemoteClientInfo) (facade4invitus.CreateInviteResponse, error) {
			return facade4invitus.CreateInviteResponse{}, boom
		}
		if _, err := g.Mint(ctx, testShow, "inviter", "req"); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("success", func(t *testing.T) {
		old := guestCreateInvite
		t.Cleanup(func() { guestCreateInvite = old })
		var ids []string
		var got facade4invitus.CreateMassInviteRequest
		var userID string
		guestCreateInvite = func(ctx facade.ContextWithUser, id string, r facade4invitus.CreateMassInviteRequest, remote func() dbmodels.RemoteClientInfo) (facade4invitus.CreateInviteResponse, error) {
			ids = append(ids, id)
			got = r
			userID = ctx.User().GetUserID()
			if remote().HostOrApp != "askstage" {
				t.Errorf("remote %+v", remote())
			}
			return facade4invitus.CreateInviteResponse{Invite: facade4invitus.NewInviteEntryWithDbo(id, &r.Invite)}, nil
		}
		rec, err := g.Mint(ctx, testShow, "inviter", "req")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = g.Mint(ctx, testShow, "inviter", "req"); err != nil {
			t.Fatal(err)
		}
		if _, err = g.Mint(ctx, testShow, "inviter", "other"); err != nil {
			t.Fatal(err)
		}
		if ids[0] != ids[1] || ids[0] == ids[2] {
			t.Errorf("ids not deterministic per request: %v", ids)
		}
		if !strings.HasPrefix(ids[0], "mi_") || len(ids[0]) != 3+32 {
			t.Errorf("bad id %q", ids[0])
		}
		if rec.InviteID != ids[0] || rec.Status != f.GuestInvitePending || rec.InviterUID != "inviter" || rec.Show != testShow || len(rec.Pin) != 10 {
			t.Errorf("record %+v", rec)
		}
		inv := got.Invite
		if inv.Type != dbo4invitus.InviteTypeMass || inv.Channel != "link" || inv.Limit != 1 ||
			inv.Status != dbo4invitus.InviteStatusPending || inv.TargetType != dbo4invitus.TargetTypeAskStageGuest ||
			strings.Join(inv.TargetIDs, ",") != "sp1,sh1,inviter" || inv.FromUserID != "inviter" || inv.From.UserID != "inviter" {
			t.Errorf("envelope %+v", inv)
		}
		if userID != "inviter" {
			t.Errorf("user %q", userID)
		}
	})
}

func TestList(t *testing.T) {
	ctx := context.Background()
	old := guestListInvites
	t.Cleanup(func() { guestListInvites = old })

	guestListInvites = func(context.Context, string, string, int) ([]facade4invitus.InviteEntry, error) {
		return nil, errors.New("db")
	}
	if _, err := (GuestInvites{}).List(ctx, testShow); err == nil {
		t.Fatal("expected error")
	}

	otherShow := genuine()
	otherShow.TargetIDs = []string{"sp1", "sh2", "inviter"}
	otherSpace := genuine()
	otherSpace.TargetIDs = []string{"sp2", "sh1", "inviter"}
	bad := genuine()
	bad.Limit = 5
	guestListInvites = func(_ context.Context, tt, id string, limit int) ([]facade4invitus.InviteEntry, error) {
		if tt != dbo4invitus.TargetTypeAskStageGuest || id != "sh1" || limit != guestListLimit {
			t.Errorf("args %s %s %d", tt, id, limit)
		}
		return []facade4invitus.InviteEntry{
			facade4invitus.NewInviteEntryWithDbo("mi_a", genuine()),
			facade4invitus.NewInviteEntryWithDbo("mi_b", bad),
			facade4invitus.NewInviteEntryWithDbo("mi_c", otherShow),
			facade4invitus.NewInviteEntryWithDbo("mi_d", otherSpace),
		}, nil
	}
	out, err := (GuestInvites{}).List(ctx, testShow)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].InviteID != "mi_a" {
		t.Fatalf("got %+v", out)
	}
}

func TestLoad(t *testing.T) {
	ctx := context.Background()
	if _, err := load(ctx, "xx_1"); !errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("got %v", err)
	}
	seamGet(t, nil, fmt.Errorf("w: %w", record.ErrRecordNotFound))
	if _, err := load(ctx, "mi_1"); !errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("got %v", err)
	}
	boom := errors.New("boom")
	seamGet(t, nil, boom)
	if _, err := load(ctx, "mi_1"); !errors.Is(err, boom) || errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("got %v", err)
	}
	bad := genuine()
	bad.TargetType = "other"
	seamGet(t, bad, nil)
	if _, err := load(ctx, "mi_1"); !errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("got %v", err)
	}
	seamGet(t, genuine(), nil)
	if inv, err := load(ctx, "mi_1"); err != nil || inv == nil {
		t.Fatalf("got %v %v", inv, err)
	}
}

func TestRevoke(t *testing.T) {
	ctx := context.Background()
	g := GuestInvites{}

	if err := g.Revoke(ctx, testShow, "bad"); !errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("got %v", err)
	}

	seamGet(t, genuine(), nil)
	if err := g.Revoke(ctx, dal4askstage.ShowRef{SpaceID: "sp1", ShowID: "zzz"}, "mi_1"); !errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("other show: %v", err)
	}
	if err := g.Revoke(ctx, dal4askstage.ShowRef{SpaceID: "zzz", ShowID: "sh1"}, "mi_1"); !errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("other space: %v", err)
	}

	calls := 0
	seamSetStatus(t, func(_ context.Context, id string, cur, next dbo4invitus.InviteStatus, _ ...facade4invitus.InviteFieldArg) (facade4invitus.InviteEntry, error) {
		calls++
		if id != "mi_1" || cur != "" || next != dbo4invitus.InviteStatusRevoked {
			t.Errorf("args %s %q %q", id, cur, next)
		}
		return facade4invitus.InviteEntry{}, nil
	})
	revoked := genuine()
	revoked.Status = dbo4invitus.InviteStatusRevoked
	seamGet(t, revoked, nil)
	if err := g.Revoke(ctx, testShow, "mi_1"); err != nil || calls != 0 {
		t.Fatalf("no-op: %v %d", err, calls)
	}

	seamGet(t, genuine(), nil)
	boom := errors.New("boom")
	seamSetStatus(t, func(context.Context, string, dbo4invitus.InviteStatus, dbo4invitus.InviteStatus, ...facade4invitus.InviteFieldArg) (facade4invitus.InviteEntry, error) {
		return facade4invitus.InviteEntry{}, boom
	})
	if err := g.Revoke(ctx, testShow, "mi_1"); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}

	seamSetStatus(t, func(context.Context, string, dbo4invitus.InviteStatus, dbo4invitus.InviteStatus, ...facade4invitus.InviteFieldArg) (facade4invitus.InviteEntry, error) {
		calls++
		return facade4invitus.InviteEntry{}, nil
	})
	if err := g.Revoke(ctx, testShow, "mi_1"); err != nil || calls != 1 {
		t.Fatalf("success: %v %d", err, calls)
	}
}

func TestResolve(t *testing.T) {
	ctx := context.Background()
	g := GuestInvites{}
	if _, err := g.Resolve(ctx, "bad", "p"); !errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("got %v", err)
	}
	seamGet(t, genuine(), nil)
	if _, err := g.Resolve(ctx, "mi_1", "wrong"); !errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("got %v", err)
	}
	rec, err := g.Resolve(ctx, "mi_1", "pin123")
	if err != nil || rec.InviteID != "mi_1" || rec.Pin != "pin123" || rec.Show != testShow {
		t.Fatalf("got %+v %v", rec, err)
	}
}

func TestClaim(t *testing.T) {
	ctx := context.Background()
	g := GuestInvites{}

	if _, err := g.Claim(ctx, "mi_1", "p", "", true); !errors.Is(err, f.ErrUnauthenticated) {
		t.Fatalf("got %v", err)
	}
	if _, err := g.Claim(ctx, "bad", "p", "u", true); !errors.Is(err, f.ErrGuestInviteInvalid) {
		t.Fatalf("got %v", err)
	}
	seamGet(t, genuine(), nil)

	var gotReq facade4invitus.ClaimInviteRequest
	var gotUser string
	accepted := genuine()
	accepted.AcceptedByUserIDs = []string{"u"}
	seamClaim(t, func(c facade.ContextWithUser, r facade4invitus.ClaimInviteRequest) (facade4invitus.InviteEntry, error) {
		gotReq = r
		gotUser = c.User().GetUserID()
		return facade4invitus.NewInviteEntryWithDbo("mi_1", accepted), nil
	})
	rec, err := g.Claim(ctx, "mi_1", "pin123", "u", true)
	if err != nil || rec.Status != f.GuestInviteAccepted || rec.ClaimedBy != "u" {
		t.Fatalf("got %+v %v", rec, err)
	}
	if gotReq.Operation != facade4invitus.InviteClaimOperationAccept || gotReq.InviteID != "mi_1" || gotReq.Pin != "pin123" || gotUser != "u" {
		t.Errorf("req %+v user %q", gotReq, gotUser)
	}
	if _, err = g.Claim(ctx, "mi_1", "pin123", "u", false); err != nil {
		t.Fatal(err)
	}
	if gotReq.Operation != facade4invitus.InviteClaimOperationDecline {
		t.Errorf("op %v", gotReq.Operation)
	}

	boom := errors.New("boom")
	cases := []struct {
		name string
		in   error
		want error
	}{
		{"pin", fmt.Errorf("x: %w", facade4invitus.ErrInvitePinDoesNotMatch), f.ErrGuestInviteInvalid},
		{"not found", record.ErrRecordNotFound, f.ErrGuestInviteInvalid},
		{"limit", facade4invitus.ErrInviteLimitReached, f.ErrGuestInviteClosed},
		{"revoked", facade4invitus.ErrInviteIsRevoked, f.ErrGuestInviteClosed},
		{"expired", facade4invitus.ErrInviteExpired, f.ErrGuestInviteClosed},
		{"claimed by another", facade4invitus.ErrInviteClaimedByAnother, f.ErrGuestInviteClosed},
		{"already accepted", facade4invitus.ErrInviteAlreadyAccepted, f.ErrGuestInviteClosed},
		{"other", boom, boom},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			seamClaim(t, func(facade.ContextWithUser, facade4invitus.ClaimInviteRequest) (facade4invitus.InviteEntry, error) {
				return facade4invitus.InviteEntry{}, tc.in
			})
			_, err := g.Claim(ctx, "mi_1", "p", "u", true)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v", err)
			}
			if tc.name == "other" && (errors.Is(err, f.ErrGuestInviteInvalid) || errors.Is(err, f.ErrGuestInviteClosed)) {
				t.Errorf("must be wrapped, not mapped: %v", err)
			}
		})
	}
}

func TestGuestStatus(t *testing.T) {
	mk := func(fn func(*dbo4invitus.InviteDbo)) *dbo4invitus.InviteDbo {
		inv := genuine()
		fn(inv)
		return inv
	}
	cases := []struct {
		name string
		inv  *dbo4invitus.InviteDbo
		want string
	}{
		{"revoked", mk(func(v *dbo4invitus.InviteDbo) { v.Status = dbo4invitus.InviteStatusRevoked }), f.GuestInviteRevoked},
		{"expired status", mk(func(v *dbo4invitus.InviteDbo) { v.Status = dbo4invitus.InviteStatusExpired }), f.GuestInviteExpired},
		{"past expires", mk(func(v *dbo4invitus.InviteDbo) { v.Expires = time.Now().Add(-time.Hour) }), f.GuestInviteExpired},
		{"future expires", mk(func(v *dbo4invitus.InviteDbo) { v.Expires = time.Now().Add(time.Hour) }), f.GuestInvitePending},
		{"declined", mk(func(v *dbo4invitus.InviteDbo) { v.DeclinedByUserIDs = []string{"u"} }), f.GuestInviteDeclined},
		{"accepted by ids", mk(func(v *dbo4invitus.InviteDbo) { v.AcceptedByUserIDs = []string{"u"} }), f.GuestInviteAccepted},
		{"accepted count", mk(func(v *dbo4invitus.InviteDbo) { v.AcceptedCount = 1 }), f.GuestInviteAccepted},
		{"pending", genuine(), f.GuestInvitePending},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := guestStatus(tc.inv); got != tc.want {
				t.Errorf("got %s want %s", got, tc.want)
			}
		})
	}
}

func TestGuestRecordClaimedBy(t *testing.T) {
	inv := genuine()
	if r := guestRecord("mi_1", inv); r.ClaimedBy != "" {
		t.Errorf("pending %q", r.ClaimedBy)
	}
	inv.AcceptedByUserIDs = []string{"a"}
	inv.DeclinedByUserIDs = []string{"d"}
	if r := guestRecord("mi_1", inv); r.ClaimedBy != "a" {
		t.Errorf("accepted %q", r.ClaimedBy)
	}
	inv.AcceptedByUserIDs = nil
	if r := guestRecord("mi_1", inv); r.ClaimedBy != "d" {
		t.Errorf("declined %q", r.ClaimedBy)
	}
}

func TestGuestGetInviteDefault(t *testing.T) {
	ctx := facade.WithSneatDB(context.Background(), sneatcoretesting.NewMemoryDB())
	if _, err := guestGetInvite(ctx, "mi_missing"); err == nil || !record.IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
	boom := errors.New("no db")
	ctx = facade.WithSneatDBProvider(context.Background(), func(context.Context) (dal.DB, error) { return nil, boom })
	if _, err := guestGetInvite(ctx, "mi_x"); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}
