package facade4askstage

import (
	"context"
	"encoding/json"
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

func seedClaim(t *testing.T, db dal.DB, by string, at time.Time, paid bool) {
	t.Helper()
	show := fmt.Sprintf("sh_seed%016d", at.Unix())
	c := &dbo4askstage.DemoClaimDbo{By: by, Space: "space-secret", Show: show, At: at, Paid: paid, RTMP: true, LiveSeconds: 600, Participants: 4}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewDemoKey(dal4askstage.DemoID(at, show)), c))
	}); err != nil {
		t.Fatal(err)
	}
}

func claimOf(t *testing.T, v *videoEnv, liveAt time.Time) *dbo4askstage.DemoClaimDbo {
	return readRecord[dbo4askstage.DemoClaimDbo](t, v.db, dal4askstage.NewDemoKey(dal4askstage.DemoID(liveAt, v.show.ShowID)))
}

// AC free-pool-12-per-24h: 12 free demos between 10:00 yesterday and 09:00
// today refuse a 09:30 Go live with 10:00; at 10:01 it succeeds. Paid
// demos do not count.
func TestAC_FreePool12Per24h(t *testing.T) {
	v := newDemoEnv(t)
	today10 := friStart.Add(-5 * time.Minute) // inside the room window
	yesterday := today10.Add(-24 * time.Hour)
	for i := range DemoFreePool {
		seedClaim(t, v.db, fmt.Sprintf("other%d", i), yesterday.Add(time.Duration(i)*time.Minute), false)
	}
	seedClaim(t, v.db, "payer", yesterday.Add(-time.Minute), true)
	seedClaim(t, v.db, "payer", today10.Add(-time.Hour), true)
	v.clock.t = yesterday.Add(24*time.Hour - time.Second)
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq())
	var u *DemoUnavailable
	if !errors.As(err, &u) || !errors.Is(err, ErrDemoPoolFull) || !u.NextAt.Equal(yesterday.Add(24*time.Hour)) {
		t.Fatal(err)
	}
	if s := v.stored(); s.State != dbo4askstage.ShowStateScheduled {
		t.Fatal("a refused go-live wrote the show")
	}
	slots, err := v.f.DemoSlots(t.Context(), organiser)
	if err != nil || slots.Free.Used != DemoFreePool || slots.Free.NextFreeAt == nil || len(slots.Slots) != DemoFreePool+1 {
		t.Fatal(slots, err)
	}
	v.clock.t = today10.Add(time.Second) // the oldest free claim left the window
	p, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq())
	if err != nil || p.State != dbo4askstage.ShowStateLive {
		t.Fatal(p, err)
	}
	c := claimOf(t, v, v.clock.t)
	if c.By != organiser.UserID || c.Paid || c.RTMP || c.Show != v.show.ShowID || string(v.show.SpaceID) != c.Space {
		t.Fatalf("%+v", c)
	}
}

// AC one-free-per-account-30-days.
func TestAC_OneFreePerAccount30Days(t *testing.T) {
	v := newDemoEnv(t)
	nov1 := time.Date(2026, 11, 1, 18, 0, 0, 0, time.UTC)
	seedClaim(t, v.db, organiser.UserID, nov1, false)
	seedClaim(t, v.db, organiser.UserID, nov1.Add(-40*24*time.Hour), false) // outside the window
	seedClaim(t, v.db, organiser.UserID, nov1.Add(time.Hour), true)         // paid: not counted
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
	var u *DemoUnavailable
	if !errors.As(err, &u) || !errors.Is(err, ErrDemoAccountUsed) || !u.NextAt.Equal(nov1.Add(DemoAccountWindow)) {
		t.Fatal(err)
	}
	slots, err := v.f.DemoSlots(t.Context(), organiser)
	if err != nil || slots.Account.Eligible || slots.Account.NextEligibleAt == nil {
		t.Fatal(slots, err)
	}
	if ok, err := freeDemoAvailable(t.Context(), v.db, organiser.UserID, v.clock.t); err != nil || ok {
		t.Fatal(ok, err)
	}
	// on 1 December, with a pool slot, it succeeds
	w := newDemoEnv(t)
	seedClaim(t, w.db, organiser.UserID, friStart.Add(-DemoAccountWindow-time.Second), false)
	if _, err := w.f.StartVideoShow(t.Context(), organiser, w.req()); err != nil {
		t.Fatal(err)
	}
	if c := claimOf(t, w, friStart); !c.RTMP {
		t.Fatalf("%+v", c)
	}
}

// AC claim-at-go-live-only: a demo created, published and cancelled writes
// no claim; the account keeps its free demo.
func TestAC_ClaimAtGoLiveOnly(t *testing.T) {
	v := newDemoEnv(t)
	if _, err := v.f.CancelShow(t.Context(), organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID}); err != nil {
		t.Fatal(err)
	}
	slots, err := v.f.DemoSlots(t.Context(), organiser)
	if err != nil || slots.Free.Used != 0 || !slots.Account.Eligible || len(slots.Slots) != 0 || slots.Free.Limit != DemoFreePool {
		t.Fatal(slots, err)
	}
	if _, err := v.f.DemoSlots(t.Context(), Caller{}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal(err)
	}
}

// AC history-without-names: the slot list carries no user, Space or show
// identifier; the claim is completed after the count.
func TestAC_HistoryWithoutNames(t *testing.T) {
	v := newDemoEnv(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq()); err != nil {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(7 * time.Minute)
	if _, err := v.f.EndShow(t.Context(), hostUser, v.show); err != nil {
		t.Fatal(err)
	}
	v.clock.t = v.clock.t.Add(2 * time.Minute)
	if _, err := v.f.CountUsage(t.Context(), v.show); err != nil {
		t.Fatal(err)
	}
	c := claimOf(t, v, friStart)
	if c.EndedAt == nil || c.LiveSeconds != 420 {
		t.Fatalf("%+v", c)
	}
	seedClaim(t, v.db, "someone", friStart.Add(-time.Hour), false)
	slots, err := v.f.DemoSlots(t.Context(), Caller{UserID: "another"})
	if err != nil || len(slots.Slots) != 2 || slots.Slots[1].LiveSeconds != 420 || slots.Slots[0].Participants != 4 {
		t.Fatal(slots, err)
	}
	raw, _ := json.Marshal(slots)
	for _, id := range []string{organiser.UserID, "someone", string(v.show.SpaceID), v.show.ShowID, "space-secret", "sh_seed"} {
		if strings.Contains(string(raw), id) {
			t.Fatal(id, string(raw))
		}
	}
	// a demo whose claim is missing still counts
	if done, err := demoClaimEnd(t.Context(), nil, v.show, &dbo4askstage.ShowDbo{}, 0); done != nil || err != nil {
		t.Fatal(err)
	}
}

// A storage fault in the pool reads is returned.
func TestDemoPoolReadFault(t *testing.T) {
	if _, err := freeDemoAvailable(t.Context(), faultySession{}, "u", time.Now()); err == nil {
		t.Fatal("fault hidden")
	}
	if _, err := prepareDemoClaim(t.Context(), faultySession{}, testShow, &dbo4askstage.ShowDbo{Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}}, "u", "", time.Now()); err == nil {
		t.Fatal("fault hidden")
	}
}

type faultySession struct{ dal.ReadSession }

func (faultySession) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	return nil, errFault
}
