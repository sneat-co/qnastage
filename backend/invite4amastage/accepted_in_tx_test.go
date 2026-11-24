// Copyright 2026 Sneat.co
package invite4amastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

func accepted() *dbo4invitus.InviteDbo {
	inv := genuine()
	inv.AcceptedCount, inv.AcceptedByUserIDs = 1, []string{"guest"}
	return inv
}

// AcceptedInTx re-reads the invite through the supplied transaction.
func TestAcceptedInTxReadsThroughTx(t *testing.T) {
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	g := GuestInvites{}
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		inv := accepted()
		inv.From = dbo4invitus.InviteFrom{InviteContact: dbo4invitus.InviteContact{UserID: "inviter"}}
		inv.Channel = "link"
		inv.CreatedAt = time.Now()
		inv.Created = dbmodels.CreatedInfo{Client: guestClientInfo()}
		return tx.Set(ctx, record.NewRecordWithData(facade4invitus.NewInviteKey("mi_ok"), inv))
	})
	if err != nil {
		t.Fatal(err)
	}
	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		if err := g.AcceptedInTx(ctx, tx, testShow, "mi_ok", "guest"); err != nil {
			return err
		}
		if err := g.AcceptedInTx(ctx, tx, testShow, "mi_missing", "guest"); !errors.Is(err, f.ErrGuestInviteClosed) {
			t.Errorf("missing: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAcceptedInTx(t *testing.T) {
	ctx := context.Background()
	g := GuestInvites{}
	boom := errors.New("boom")
	for name, tc := range map[string]struct {
		inv            *dbo4invitus.InviteDbo
		err            error
		show           dal4amastage.ShowRef
		inviteID, user string
		want           error
	}{
		"accepted":     {inv: accepted()},
		"no user":      {inv: accepted(), user: "-", want: f.ErrGuestInviteClosed},
		"not mass id":  {inv: accepted(), inviteID: "pi_x", want: f.ErrGuestInviteClosed},
		"read fault":   {err: boom, want: boom},
		"not found":    {err: record.ErrRecordNotFound, want: f.ErrGuestInviteClosed},
		"not genuine":  {inv: func() *dbo4invitus.InviteDbo { i := accepted(); i.Limit = 2; return i }(), want: f.ErrGuestInviteClosed},
		"other space":  {inv: accepted(), show: dal4amastage.ShowRef{SpaceID: "sp2", ShowID: "sh1"}, want: f.ErrGuestInviteClosed},
		"other show":   {inv: accepted(), show: dal4amastage.ShowRef{SpaceID: "sp1", ShowID: "sh2"}, want: f.ErrGuestInviteClosed},
		"revoked":      {inv: func() *dbo4invitus.InviteDbo { i := accepted(); i.Status = dbo4invitus.InviteStatusRevoked; return i }(), want: f.ErrGuestInviteClosed},
		"pending":      {inv: genuine(), want: f.ErrGuestInviteClosed},
		"someone else": {inv: accepted(), user: "other", want: f.ErrGuestInviteClosed},
	} {
		t.Run(name, func(t *testing.T) {
			old := guestGetInviteInTx
			t.Cleanup(func() { guestGetInviteInTx = old })
			guestGetInviteInTx = func(context.Context, dal.ReadSession, string) (*dbo4invitus.InviteDbo, error) { return tc.inv, tc.err }
			show, id, user := testShow, "mi_x", "guest"
			if tc.show != (dal4amastage.ShowRef{}) {
				show = tc.show
			}
			if tc.inviteID != "" {
				id = tc.inviteID
			}
			if tc.user == "-" {
				user = ""
			} else if tc.user != "" {
				user = tc.user
			}
			err := g.AcceptedInTx(ctx, nil, show, id, user)
			if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}
