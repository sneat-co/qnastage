package facade4askstage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	d "github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

func TestPilotAudienceConfirmation(t *testing.T) {
	e := planEnv(t)
	ctx := t.Context()
	ref := ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}
	channel := d.ShowChannel{Platform: "twitch", Handle: "@pilot"}
	fresh := func() *d.ShowDbo {
		return &d.ShowDbo{Kind: d.ShowKind, CreatedBy: organiser.UserID, Channel: &channel, State: d.ShowStatePlanning, Level: &d.ShowLevel{Kind: d.LevelVideo}}
	}
	req := ConfirmShowAudienceRequest{ShowRequest: ref, Channel: channel, Subscribers: new(int64(0))}
	check := func(ctx context.Context, tx dal.ReadTransaction, uid string, staffSpace coretypes.SpaceID, role string) error {
		require.NotNil(t, tx)
		require.Equal(t, coretypes.SpaceID("askstage"), staffSpace)
		require.NotEqual(t, testShow.SpaceID, staffSpace)
		require.Equal(t, "audience_verifier", role)
		if uid != organiser.UserID {
			return ErrForbidden
		}
		return nil
	}
	confirm := func() error { return e.f.ConfirmShowAudience(ctx, organiser, req) }
	require.ErrorIs(t, confirm(), ErrForbidden)
	e.f.requireAudienceOperator = check
	require.ErrorIs(t, confirm(), ErrShowNotFound)
	require.ErrorIs(t, e.f.ConfirmShowAudience(ctx, Caller{UserID: "outsider"}, req), ErrForbidden)
	e.f.requireAudienceOperator = func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID, string) error { return errFault }
	require.ErrorIs(t, confirm(), errFault)
	e.f.requireAudienceOperator = check
	for _, id := range []string{"", "bad/uid", "__reserved__"} {
		require.ErrorIs(t, e.f.ConfirmShowAudience(ctx, Caller{UserID: id}, req), ErrForbidden)
	}
	bad := req
	bad.SpaceID = "Bad Space"
	require.ErrorIs(t, e.f.ConfirmShowAudience(ctx, organiser, bad), ErrBadRequest)
	for _, mutate := range []func(*ConfirmShowAudienceRequest){
		func(r *ConfirmShowAudienceRequest) { r.ShowID = "bad" },
		func(r *ConfirmShowAudienceRequest) { r.Subscribers = nil },
		func(r *ConfirmShowAudienceRequest) { r.Subscribers = new(int64(-1)) },
		func(r *ConfirmShowAudienceRequest) { r.Channel.Platform = "" },
		func(r *ConfirmShowAudienceRequest) { r.Channel.Handle = " " },
	} {
		bad = req
		mutate(&bad)
		require.ErrorIs(t, e.f.ConfirmShowAudience(ctx, organiser, bad), ErrBadRequest)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*d.ShowDbo)
		err    error
	}{
		{"wrong kind", func(s *d.ShowDbo) { s.Kind = "" }, ErrInvalidState},
		{"text", func(s *d.ShowDbo) { s.Level.Kind = d.LevelText }, ErrInvalidState},
		{"scheduled", func(s *d.ShowDbo) { s.State = d.ShowStateScheduled }, ErrInvalidState},
		{"published", func(s *d.ShowDbo) { s.PublishedAt = new(e.clock.now()) }, ErrInvalidState},
		{"charged", func(s *d.ShowDbo) { s.Charge = new(d.ShowCharge) }, ErrInvalidState},
		{"booked", func(s *d.ShowDbo) { s.PurchaseID = "in_original" }, ErrInvalidState},
		{"no channel", func(s *d.ShowDbo) { s.Channel = nil }, ErrStale},
		{"replaced handle", func(s *d.ShowDbo) { s.Channel = &d.ShowChannel{Platform: channel.Platform, Handle: "@other"} }, ErrStale},
		{"replaced platform", func(s *d.ShowDbo) { s.Channel = &d.ShowChannel{Platform: "youtube", Handle: channel.Handle} }, ErrStale},
		{"incomplete evidence", func(s *d.ShowDbo) { s.Level.ConfirmedBy = new(organiser.UserID) }, ErrStale},
		{"future replay", func(s *d.ShowDbo) {
			s.Level = &d.ShowLevel{Kind: d.LevelVideo, Source: "confirmed", Subscribers: new(int64(0)), Band: "up to 999", ConfirmedBy: new(organiser.UserID), ConfirmedAt: new(e.clock.now().Add(time.Hour))}
		}, ErrStale},
		{"already read", func(s *d.ShowDbo) { s.Level.Source = "read" }, ErrStale},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fresh()
			tc.mutate(s)
			putShow(t, e.db, testShow, s)
			require.ErrorIs(t, confirm(), tc.err)
			require.Equal(t, s.Level, readRecord[d.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow)).Level)
		})
	}
	putShow(t, e.db, testShow, fresh())
	e.f.now = func() time.Time { return time.Time{} }
	require.ErrorIs(t, confirm(), ErrInvalidState)
	e.f.now = e.clock.now
	require.NoError(t, confirm())
	stored := func() *d.ShowLevel { return readRecord[d.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow)).Level }
	first := stored()
	require.Equal(t, "confirmed", first.Source)
	require.Equal(t, "up to 999", first.Band)
	require.EqualValues(t, 0, *first.Subscribers)
	require.Equal(t, organiser.UserID, *first.ConfirmedBy)
	require.True(t, first.ConfirmedAt.Equal(e.clock.now()))
	require.NoError(t, confirm())
	bad = req
	bad.Subscribers = new(int64(1000))
	require.ErrorIs(t, e.f.ConfirmShowAudience(ctx, organiser, bad), ErrStale)
	require.Equal(t, first, stored())
	// A changed kind invalidates the previous decision even after toggling back.
	for _, kind := range []string{d.LevelText, d.LevelVideo} {
		_, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ref, Level: &kind})
		require.NoError(t, err)
		require.Equal(t, &d.ShowLevel{Kind: kind}, stored())
	}
	require.NoError(t, e.f.ConfirmShowAudience(ctx, organiser, bad))
	require.Equal(t, "1,000–9,999", stored().Band)
}

func TestCompetingPilotCountsCannotBothConfirm(t *testing.T) {
	e := planEnv(t)
	ctx := t.Context()
	ch := d.ShowChannel{Platform: "twitch", Handle: "@pilot"}
	putShow(t, e.db, testShow, &d.ShowDbo{Kind: d.ShowKind, State: d.ShowStatePlanning, Channel: &ch, Level: &d.ShowLevel{Kind: d.LevelVideo}})
	e.f.requireAudienceOperator = func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID, string) error { return nil }
	type result struct {
		count int64
		actor string
		err   error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	for i, actor := range []string{"operator_a", "operator_b"} {
		go func() {
			<-start
			count := int64(999 + i)
			err := e.f.ConfirmShowAudience(ctx, Caller{UserID: actor}, ConfirmShowAudienceRequest{
				ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}, Channel: ch, Subscribers: &count,
			})
			results <- result{count, actor, err}
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first.err != nil {
		first, second = second, first
	}
	require.NoError(t, first.err)
	require.ErrorIs(t, second.err, ErrStale)
	stored := readRecord[d.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow))
	require.Equal(t, first.count, *stored.Level.Subscribers)
	require.Equal(t, first.actor, *stored.Level.ConfirmedBy)
	// Historical paid planning records retain the evidence bound to the purchase.
	stored.PurchaseID = "original"
	putShow(t, e.db, testShow, stored)
	_, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}, Level: new(d.LevelText)})
	require.ErrorIs(t, err, ErrInvalidState)
	actual := readRecord[d.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow))
	require.Equal(t, stored, actual)
}

// Evidence older than the delivery check accepts can be confirmed again;
// current evidence never is.
func TestExpiredAudienceEvidenceCanBeConfirmedAgain(t *testing.T) {
	e := planEnv(t)
	ctx := t.Context()
	channel := d.ShowChannel{Platform: "twitch", Handle: "@pilot"}
	e.f.requireAudienceOperator = func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID, string) error { return nil }
	maxAge := 24 * time.Hour
	now := e.clock.now()
	old := now.Add(-maxAge)
	req := func(count int64) ConfirmShowAudienceRequest {
		return ConfirmShowAudienceRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}, Channel: channel, Subscribers: &count}
	}
	put := func(level d.ShowLevel) {
		level.Kind = d.LevelVideo
		putShow(t, e.db, testShow, &d.ShowDbo{Kind: d.ShowKind, CreatedBy: organiser.UserID, Channel: &channel, State: d.ShowStatePlanning, Level: &level})
	}
	stored := func() *d.ShowLevel { return readRecord[d.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow)).Level }
	confirmedAt := func(at time.Time) d.ShowLevel {
		return d.ShowLevel{Source: "confirmed", Subscribers: new(int64(500)), Band: "up to 999", ConfirmedBy: new("operator_a"), ConfirmedAt: &at}
	}

	// Without a configured maximum age nothing expires.
	put(confirmedAt(old))
	require.ErrorIs(t, e.f.ConfirmShowAudience(ctx, organiser, req(1500)), ErrStale)

	e.f.redemptionAudience = &RedemptionAudience{MaxAge: maxAge}
	require.NoError(t, e.f.ConfirmShowAudience(ctx, organiser, req(1500)))
	level := stored()
	require.Equal(t, int64(1500), *level.Subscribers)
	require.Equal(t, organiser.UserID, *level.ConfirmedBy)
	require.True(t, now.Equal(*level.ConfirmedAt))

	// The same count by the same operator also refreshes an expired one.
	expired := confirmedAt(old)
	expired.ConfirmedBy, expired.Subscribers, expired.Band = &organiser.UserID, new(int64(1500)), level.Band
	put(expired)
	require.NoError(t, e.f.ConfirmShowAudience(ctx, organiser, req(1500)))
	require.True(t, now.Equal(*stored().ConfirmedAt))

	// An expired read is replaced by a manual assessment.
	put(d.ShowLevel{Source: "read", Subscribers: new(int64(20)), Band: "up to 999", ReadAt: old})
	require.NoError(t, e.f.ConfirmShowAudience(ctx, organiser, req(30)))
	level = stored()
	require.Equal(t, "confirmed", level.Source)
	require.True(t, level.ReadAt.IsZero())

	// Current, future or incomplete evidence is never overwritten.
	for name, l := range map[string]d.ShowLevel{
		"current":    confirmedAt(now.Add(-maxAge + time.Minute)),
		"future":     confirmedAt(now.Add(time.Hour)),
		"incomplete": {Source: "confirmed", Subscribers: new(int64(500)), Band: "up to 999", ConfirmedAt: &old},
		"fresh read": {Source: "read", Subscribers: new(int64(20)), Band: "up to 999", ReadAt: now},
	} {
		put(l)
		require.ErrorIs(t, e.f.ConfirmShowAudience(ctx, organiser, req(1500)), ErrStale, name)
	}
}
