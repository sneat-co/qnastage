package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

func refCode(i int) ReferralCode {
	return ReferralCode{Code: fmt.Sprintf("mi_%032d", i), Source: "x", At: time.Date(2026, 11, 18, 9, i, 0, 0, time.UTC)}
}

// fakeReferrals records each call. While preparing it reads the new show's
// record: not-found proves the port runs before create_show writes it.
type fakeReferrals struct {
	prepared, written int
	userID            string
	codes             ReferralCodes
	showAtPrepare     error
	show              dal4qnastage.ShowRef
	prepareErr        error
	writeErr          error
	stagedWrite       record.Record
}

func (r *fakeReferrals) PrepareFirstShowReferral(ctx context.Context, tx dal.ReadSession, userID string, codes ReferralCodes, _ time.Time) (ReferralWriter, error) {
	r.prepared++
	r.userID, r.codes = userID, codes
	r.showAtPrepare = tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(r.show), new(dbo4qnastage.ShowDbo)))
	if r.prepareErr != nil {
		return nil, r.prepareErr
	}
	return func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		r.written++
		if r.stagedWrite != nil {
			if err := tx.Insert(ctx, r.stagedWrite); err != nil {
				return err
			}
		}
		return r.writeErr
	}, nil
}

func referralEnv(t *testing.T, port *fakeReferrals) *Facade {
	t.Helper()
	e := planEnv(t)
	f := e.f
	f.referrals = port
	return f
}

func TestCreateShow_FirstShowReachesTheReferralPort(t *testing.T) {
	port := &fakeReferrals{show: testShow}
	f := referralEnv(t, port)
	req := createReq(testRequestID)
	req.ReferralCodes = ReferralCodes{refCode(1), {Code: "invalid code", At: refCode(1).At}, refCode(2)}
	if _, created, err := f.CreateShow(context.Background(), organiser, req); err != nil || !created {
		t.Fatalf("CreateShow: %v, %v", err, created)
	}
	if port.prepared != 1 || port.written != 1 || port.userID != organiser.UserID ||
		len(port.codes) != 3 || port.codes[2] != refCode(2) {
		t.Fatalf("port calls = %+v", port)
	}
	if !record.IsNotFound(port.showAtPrepare) {
		t.Fatalf("the port must run before the show is written, read: %v", port.showAtPrepare)
	}
	// A repeat of the same request makes no show and tells the port nothing.
	if _, created, err := f.CreateShow(context.Background(), organiser, req); err != nil || created {
		t.Fatalf("repeat: %v, created %v", err, created)
	}
	if port.prepared != 1 {
		t.Fatalf("a repeat must not reach the port: %+v", port)
	}
}

func TestCreateShow_RetriesWithoutReferralOnPortFailure(t *testing.T) {
	type stagedData struct{ State string }
	staged := record.NewRecordWithData(
		record.NewKeyWithID("referral_test", "partial"),
		&stagedData{State: "uncommitted"},
	)
	for name, port := range map[string]*fakeReferrals{
		"prepare": {show: testShow, prepareErr: errors.New("read failed")},
		"write":   {show: testShow, writeErr: errors.New("write failed"), stagedWrite: staged},
	} {
		f := referralEnv(t, port)
		req := createReq(testRequestID)
		show, created, err := f.CreateShow(context.Background(), organiser, req)
		if err != nil || !created || show == nil || port.prepared != 1 {
			t.Fatalf("%s: expected one referral attempt and a saved show, got created=%v err=%v calls=%d", name, created, err, port.prepared)
		}
		if again, created, err := f.CreateShow(context.Background(), organiser, req); err != nil || created || again == nil || again.ID != show.ID {
			t.Fatalf("%s: repeat did not return the initial show: created=%v err=%v", name, created, err)
		}
		if port.prepared != 1 {
			t.Fatalf("%s: repeat reached the referral port: %+v", name, port)
		}
		err = f.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
			return tx.Get(ctx, record.NewRecordWithData(staged.Key(), new(stagedData)))
		})
		if !record.IsNotFound(err) {
			t.Fatalf("%s: a staging write survived the aborted transaction: %v", name, err)
		}
	}
}

func TestReferralCodes_Validate(t *testing.T) {
	req := createReq(testRequestID)
	req.ReferralCodes = make(ReferralCodes, MaxReferralCodes)
	if err := req.validate(); err != nil {
		t.Fatalf("expected a bounded list to reach Invitus for per-entry validation: %v", err)
	}
	req.ReferralCodes = append(req.ReferralCodes, refCode(10))
	if err := req.validate(); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected an oversized list to fail before reaching Invitus: %v", err)
	}
}
