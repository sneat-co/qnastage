package facade4askstage

import (
	"context"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/slugs"
)

func TestCreateShow_WritesEveryRecordAtVersionZero(t *testing.T) {
	e := newEnv(t)
	show := e.createShow()

	if show.Kind != dbo4askstage.ShowKind || show.State != dbo4askstage.ShowStateScheduled ||
		show.Settings != (dbo4askstage.ShowSettings{Visibility: "unlisted", CallerSeconds: 120, Counters: 10}) ||
		show.CreatedBy != organiser.UserID || !show.CreatedAt.Equal(e.clock.now()) {
		t.Fatalf("show = %+v", show)
	}
	if !validCode(show.Code) {
		t.Fatalf("code %q is not 6 characters of the Sheet D alphabet", show.Code)
	}
	if len(show.StampID) != 23 || show.StampID[:3] != "st_" {
		t.Fatalf("stampID = %q, want st_ + 20 characters", show.StampID)
	}
	stored := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow))
	if stored.Code != show.Code || stored.StampID != show.StampID {
		t.Fatalf("stored show = %+v", stored)
	}
	c := e.controls()
	if c.Submissions != "open" || c.Voting != "open" || c.Current != nil || c.Rev != 0 || c.EndedAt != nil || c.StampID != show.StampID {
		t.Fatalf("controls = %+v", c)
	}
	o := e.open()
	if o.V != 0 || o.RemovedAt != 0 || o.Current != nil || o.NextNumber != 1 || o.Page != 0 || len(o.Entries) != 0 || o.StampID != show.StampID {
		t.Fatalf("open = %+v", o)
	}
	b := e.stamp()
	if b.V != 0 || b.RemovedAt != 0 || b.State != "scheduled" || b.Submissions != "open" || b.Current != nil || b.Mode != "listen" {
		t.Fatalf("stamp = %+v", b)
	}
	ref, err := e.f.ResolveCode(context.Background(), show.Code)
	if err != nil || ref != testShow {
		t.Fatalf("ResolveCode = %+v, %v", ref, err)
	}
	// Every field of the sheet's show record is stored, null where unset.
	rawShow := raw(t, e.db, dal4askstage.NewShowKey(testShow))
	for _, field := range []string{"kind", "channel", "level", "terms", "settings", "state", "outcome", "charge", "refund", "moves",
		"room", "stream", "callInsAired", "code", "stampID", "sweepAt", "happeningCheckedAt", "usage", "endedAt", "createdBy", "createdAt"} {
		if !strings.Contains(rawShow, `"`+field+`":`) {
			t.Errorf("show record has no %q: %s", field, rawShow)
		}
	}
}

func TestCreateShow_HappeningMustExist(t *testing.T) {
	ctx := context.Background()
	req := CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 1}
	for _, tc := range []struct {
		name string
		port Happenings
		want error
	}{
		{"no port: fail closed", nil, ErrHappeningNotFound},
		{"not found", fakeHappenings{}, ErrHappeningNotFound},
		{"port fails", fakeHappenings{err: errFault}, errFault},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			f := newFacade(e.db, Options{Now: e.clock.now, Happenings: tc.port})
			_, err := f.CreateShow(ctx, organiser, req)
			wantErr(t, err, tc.want)
			if exists(t, e.db, dal4askstage.NewShowKey(testShow)) {
				t.Fatal("a show was created")
			}
		})
	}
}

func TestCreateShow_PollModeWith200Tallies(t *testing.T) {
	e := newEnv(t)
	e.clock.tick()
	if _, err := e.f.CreateShow(context.Background(), organiser, CreateShowRequest{Show: testShow, Counters: 200, CallerSeconds: 60}); err != nil {
		t.Fatal(err)
	}
	if b := e.stamp(); b.Mode != "poll" {
		t.Fatalf("mode = %q, want poll", b.Mode)
	}
}

func TestCreateShow_RetryReturnsTheSameShow(t *testing.T) {
	e := newEnv(t)
	first := e.createShow()
	second := e.createShow()
	if second.Code != first.Code || second.StampID != first.StampID {
		t.Fatalf("retry created another show: %+v vs %+v", second, first)
	}
}

func TestCreateShow_Refusals(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		caller Caller
		req    CreateShowRequest
		want   error
	}{
		{"bad space", organiser, CreateShowRequest{Show: dal4askstage.ShowRef{SpaceID: "Bad Space", HappeningID: "h"}, Counters: 10, CallerSeconds: 1}, ErrBadRequest},
		{"no happening", organiser, CreateShowRequest{Show: dal4askstage.ShowRef{SpaceID: "space1"}, Counters: 10, CallerSeconds: 1}, ErrBadRequest},
		{"tallies", organiser, CreateShowRequest{Show: testShow, Counters: 5, CallerSeconds: 1}, ErrBadRequest},
		{"caller seconds", organiser, CreateShowRequest{Show: testShow, Counters: 10}, ErrBadRequest},
		{"signed out", Caller{}, CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 1}, ErrUnauthenticated},
		{"host is not an organiser", hostUser, CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 1}, ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			_, err := e.f.CreateShow(ctx, tc.caller, tc.req)
			wantErr(t, err, tc.want)
		})
	}
}

func TestCreateShow_OneActionASecond(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	first := e.createShow()
	// A retry in the same second returns the show: the lookup comes first.
	again, err := e.f.CreateShow(ctx, organiser, CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 1})
	if err != nil || again.Code != first.Code {
		t.Fatalf("retry = %+v, %v", again, err)
	}
	_, err = e.f.CreateShow(ctx, organiser, CreateShowRequest{Show: dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "hpOther"}, Counters: 10, CallerSeconds: 1})
	wantErr(t, err, ErrTooFast)
}

func TestCreateShow_CodeAndStampClashesRetry(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	first := newFacade(e.db, Options{Now: e.clock.now, Random: prefixReader(repeat(0, 26)), Happenings: existingHappening()})
	e.clock.tick()
	a, err := first.CreateShow(ctx, organiser, CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 1})
	if err != nil || a.Code != "222222" {
		t.Fatalf("first show: %+v, %v", a, err)
	}
	other := dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "hpOther"}
	// Attempt 1 clashes on the code, attempt 2 on the stamp ID, attempt 3 is free.
	second := newFacade(e.db, Options{Now: e.clock.now, Random: prefixReader(repeat(0, 26), repeat(1, 6), repeat(0, 20)), Happenings: existingHappening()})
	b, err := second.CreateShow(ctx, organiser, CreateShowRequest{Show: other, Counters: 10, CallerSeconds: 1})
	if err != nil {
		t.Fatal(err)
	}
	if b.Code == "222222" || b.Code == "333333" || b.StampID == a.StampID {
		t.Fatalf("second show reused a clashing code or stamp: %+v", b)
	}
	// Every draw clashes: give up after 5 tries.
	third := newFacade(e.db, Options{Now: e.clock.now, Random: prefixReader(repeat(0, 26*5)), Happenings: existingHappening()})
	_, err = third.CreateShow(ctx, organiser, CreateShowRequest{Show: dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "hpThird"}, Counters: 10, CallerSeconds: 1})
	wantErr(t, err, ErrNoFreeCode)
}

func TestCreateShow_RandomSourceFails(t *testing.T) {
	for _, after := range []int{0, 6} { // fails on the code, then on the stamp ID
		e := newEnv(t)
		f := newFacade(e.db, Options{Now: e.clock.now, Random: &failingReader{after: after}, Happenings: existingHappening()})
		_, err := f.CreateShow(context.Background(), organiser, CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 1})
		wantErr(t, err, errFault)
	}
}

func TestCreateShow_EveryStorageFault(t *testing.T) {
	// With fixed random bytes every run draws the same code and stamp ID, so
	// the snapshot can name the stamp a partial write would leave.
	fixed := repeat(0, 26)
	probe := newEnv(t)
	probe.random = fixed
	probe.f = probe.facade(probe.db)
	shown := probe.createShow()
	everyFault(t, func(e *env) { e.random = fixed }, func(e *env, f *Facade) error {
		_, err := f.CreateShow(context.Background(), organiser, CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 1})
		return err
	}, dal4askstage.NewStampKey(shown.StampID))
	everyFault(t, func(e *env) { e.createShow() }, func(e *env, f *Facade) error {
		_, err := f.CreateShow(context.Background(), organiser, CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 1})
		return err
	})
}

func TestResolveCode(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	for _, code := range []string{"", "abc", "aaaaaa", "999999"} {
		_, err := e.f.ResolveCode(ctx, code)
		wantErr(t, err, ErrShowNotFound)
	}
	claim := func(code, target string) {
		if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := slugs.Claim(ctx, tx, showSlugNamespace(), code, target, "show")
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	claim("bbbbbb", "no-slash")
	if _, err := e.f.ResolveCode(ctx, "bbbbbb"); err == nil {
		t.Fatal("a malformed target resolved")
	}
	if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return slugs.Release(ctx, tx, showSlugNamespace(), show.Code)
	}); err != nil {
		t.Fatal(err)
	}
	_, err := e.f.ResolveCode(ctx, show.Code)
	wantErr(t, err, ErrShowNotFound)

	everyFault(t, func(e *env) { e.createShow() }, func(e *env, f *Facade) error {
		_, err := f.ResolveCode(ctx, "222222")
		if err == ErrShowNotFound {
			return nil
		}
		return err
	})
}
