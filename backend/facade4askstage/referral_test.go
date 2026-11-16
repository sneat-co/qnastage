package facade4askstage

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
	"github.com/sneat-co/askstage/backend/dbo4askstage"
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
	show              dal4askstage.ShowRef
	prepareErr        error
	writeErr          error
	stagedWrite       record.Record
}

func (r *fakeReferrals) PrepareFirstShowReferral(ctx context.Context, tx dal.ReadSession, userID string, codes ReferralCodes, _ time.Time) (ReferralWriter, error) {
	r.prepared++
	r.userID, r.codes = userID, codes
	r.showAtPrepare = tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(r.show), new(dbo4askstage.ShowDbo)))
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
	req.ReferralCodes = ReferralCodes{refCode(1), refCode(2)}
	if _, created, err := f.CreateShow(context.Background(), organiser, req); err != nil || !created {
		t.Fatalf("CreateShow: %v, %v", err, created)
	}
	if port.prepared != 1 || port.written != 1 || port.userID != organiser.UserID || len(port.codes) != 2 {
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
	var ten ReferralCodes
	for i := 0; i < MaxReferralCodes; i++ {
		ten = append(ten, refCode(i))
	}
	if err := ten.Validate(); err != nil {
		t.Fatalf("%d codes must be valid: %v", MaxReferralCodes, err)
	}
	noSource := refCode(1)
	noSource.Source = ""
	if err := (ReferralCodes{noSource}).Validate(); err != nil {
		t.Fatalf("a code without a source is valid: %v", err)
	}
	for name, tc := range map[string]struct {
		codes ReferralCodes
		want  string
	}{
		"eleven":    {append(append(ReferralCodes(nil), ten...), refCode(10)), "at most"},
		"bad code":  {ReferralCodes{{Code: "mi_short", At: refCode(1).At}}, "not a referral code"},
		"with pin":  {ReferralCodes{{Code: "mi_" + strings.Repeat("a", 28) + "&pin", At: refCode(1).At}}, "not a referral code"},
		"source":    {ReferralCodes{{Code: refCode(1).Code, Source: "Bad!", At: refCode(1).At}}, "source"},
		"no time":   {ReferralCodes{{Code: refCode(1).Code}}, "at is required"},
		"duplicate": {ReferralCodes{refCode(1), refCode(1)}, "duplicate"},
	} {
		err := tc.codes.Validate()
		if !errors.Is(err, ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want a bad request naming %q, got %v", name, tc.want, err)
		}
	}
	// create_show checks them with the rest of the content.
	req := createReq(testRequestID)
	req.ReferralCodes = ReferralCodes{{Code: "bad"}}
	if err := req.validate(); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("invalid referral codes must fail create_show: %v", err)
	}
}
