package facade4askstage

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	d "github.com/sneat-co/askstage/backend/dbo4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

type redemptionResolver func(context.Context, s.Scope, s.ChannelLocator) (s.VerifiedAudience, error)

func (r redemptionResolver) ResolvePurchaseAudience(ctx context.Context, scope s.Scope, locator s.ChannelLocator) (s.VerifiedAudience, error) {
	return r(ctx, scope, locator)
}

type sizeBooking struct{ *reservationStore }

func (b sizeBooking) ReadForPublish(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, _ Caller, doc *d.ShowDbo) (Booking, error) {
	book, err := readReservation(ctx, tx, show)
	if err != nil {
		return Booking{}, err
	}
	_, book.Tier = const4askstage.AudienceBand(*doc.Level.Subscribers)
	return book, nil
}
func TestPublishChecksActualChannelOnceAtRedemption(t *testing.T) {
	v := newPaidPlan(t)
	r, err := NewShowReservations(v.db, sizeBooking{v.store})
	require.NoError(t, err)
	v.f.purchasedShows = r
	calls := 0
	count := int64(10000)
	var resolverErr error
	v.f.redemptionAudience = &RedemptionAudience{MaxAge: time.Minute, Resolver: redemptionResolver(func(_ context.Context, scope s.Scope, channel s.ChannelLocator) (s.VerifiedAudience, error) {
		calls++
		require.Equal(t, organiser.UserID, scope.PayerUserID)
		require.Equal(t, string(v.show.SpaceID), scope.SpaceID)
		require.Equal(t, "studio_q", channel.Handle)
		return s.VerifiedAudience{Platform: "youtube", Handle: channel.Handle, ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Source: "read", MeasuredAt: v.clock.now(), Subscribers: count}, resolverErr
	})}
	publish := func() error { _, err := v.f.PublishShow(t.Context(), organiser, v.req().ShowRequest); return err }
	_, err = v.f.PublishShow(t.Context(), Caller{UserID: "foreign"}, v.req().ShowRequest)
	require.Error(t, err)
	require.Zero(t, calls)
	require.ErrorIs(t, publish(), s.ErrRedemptionAudienceExceedsBand)
	require.Empty(t, v.booking().Book[0].Uses)
	resolverErr = s.ErrAudienceUnavailable
	require.ErrorIs(t, publish(), s.ErrRedemptionAudienceUnavailable)
	resolverErr = s.ErrAudienceUnverified
	require.ErrorIs(t, publish(), s.ErrRedemptionAudienceUnverified)
	require.Empty(t, v.booking().Book[0].Uses)
	count, resolverErr = 90, nil
	v.publish()
	chosen := v.booking()
	require.Equal(t, "1", chosen.Book[0].Offer.Tier)
	require.Len(t, chosen.Book[0].Uses, 1)
	require.Equal(t, int64(90), *v.readShow().Level.Subscribers)
	count = 99999999
	resolverErr = s.ErrAudienceUnavailable
	v.publish()
	v.start()
	require.Equal(t, 4, calls)
	require.Len(t, v.booking().Book[0].Uses, 1)
}
func TestPaidPublishRequiresVerifierBeforeFirstBookingOnly(t *testing.T) {
	v := newPaidPlan(t)
	reader := v.f.redemptionAudience
	v.f.redemptionAudience = nil
	_, err := v.f.PublishShow(t.Context(), organiser, v.req().ShowRequest)
	require.ErrorIs(t, err, s.ErrRedemptionAudienceUnavailable)
	require.Empty(t, v.booking().Book[0].Uses)
	v.f.redemptionAudience = reader
	v.publish()
	v.f.redemptionAudience = nil
	v.publish()
	v.start()
	require.Len(t, v.booking().Book[0].Uses, 1)
}
func TestRedemptionRebindAndFreshManualEvidence(t *testing.T) {
	now := time.Now().UTC()
	locator := s.ChannelLocator{Platform: "youtube", Handle: "@creator"}
	doc := &d.ShowDbo{Level: &d.ShowLevel{Kind: d.LevelVideo}, Channel: &d.ShowChannel{Platform: locator.Platform, Handle: locator.Handle}}
	r := &RedemptionAudience{MaxAge: time.Minute}
	require.ErrorIs(t, r.apply(doc, nil, now), s.ErrRedemptionAudienceUnavailable)
	r.Resolver = redemptionResolver(func(context.Context, s.Scope, s.ChannelLocator) (s.VerifiedAudience, error) {
		panic("unexpected lookup")
	})
	doc.Channel = nil
	require.ErrorIs(t, r.apply(doc, nil, now), s.ErrRedemptionAudienceUnverified)
	doc.Channel = &d.ShowChannel{}
	require.ErrorIs(t, r.apply(doc, nil, now), s.ErrRedemptionAudienceUnverified)
	doc.Channel = &d.ShowChannel{Platform: "youtube", Handle: "@changed"}
	sample := &redemptionSample{channel: locator}
	require.ErrorIs(t, r.apply(doc, sample, now), ErrStale)
	doc.Channel.Handle = locator.Handle
	require.ErrorContains(t, r.apply(doc, nil, now), "show audience lookup required")
	require.ErrorIs(t, r.apply(doc, sample, now), s.ErrRedemptionAudienceUnverified)
	sample.audience = s.VerifiedAudience{Platform: "youtube", Handle: locator.Handle, ChannelID: "UCbbbbbbbbbbbbbbbbbbbbbb", Subscribers: 100, MeasuredAt: now, Source: "confirmed", OperatorID: "operator"}
	require.NoError(t, r.apply(doc, sample, now))
	require.Equal(t, "operator", *doc.Level.ConfirmedBy)
	sample.err = s.ErrAudienceUnavailable
	require.NoError(t, r.apply(doc, sample, now))
	require.ErrorIs(t, r.apply(doc, sample, now.Add(time.Minute)), s.ErrRedemptionAudienceUnavailable)
	doc.Level.Band = "wrong"
	require.ErrorIs(t, r.apply(doc, sample, now), s.ErrRedemptionAudienceUnavailable)
}

func TestRedemptionAbortsConcurrentTargetChangeWithoutSpending(t *testing.T) {
	for _, mutation := range []string{"channel", "level"} {
		t.Run(mutation, func(t *testing.T) {
			v := newPaidPlan(t)
			v.f.redemptionAudience = &RedemptionAudience{MaxAge: time.Minute, Resolver: redemptionResolver(func(_ context.Context, _ s.Scope, old s.ChannelLocator) (s.VerifiedAudience, error) {
				doc := v.readShow()
				if mutation == "channel" {
					doc.Channel.Handle = "@replacement"
				} else {
					doc.Level.Kind = d.LevelText
				}
				v.setRecord(dal4askstage.NewShowKey(v.show), doc)
				return s.VerifiedAudience{Platform: "youtube", Handle: old.Handle, ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Source: "read", MeasuredAt: v.clock.now(), Subscribers: 20}, nil
			})}
			_, err := v.f.PublishShow(t.Context(), organiser, v.req().ShowRequest)
			require.ErrorIs(t, err, ErrStale)
			require.Empty(t, v.booking().Book[0].Uses)
			require.Equal(t, d.ShowStatePlanning, v.readShow().State)
		})
	}
}

func TestConcurrentRedemptionWithLateProviderFailureReturnsOriginalBooking(t *testing.T) {
	v := newPaidPlan(t)
	reservations, err := NewShowReservations(v.db, sizeBooking{v.store})
	require.NoError(t, err)
	v.f.purchasedShows = reservations
	var calls atomic.Int32
	started := make(chan struct{})
	resume := make(chan struct{})
	v.f.redemptionAudience = &RedemptionAudience{MaxAge: time.Minute, Resolver: redemptionResolver(func(ctx context.Context, _ s.Scope, loc s.ChannelLocator) (s.VerifiedAudience, error) {
		if calls.Add(1) == 1 {
			close(started)
			select {
			case <-resume:
				return s.VerifiedAudience{}, s.ErrAudienceUnavailable
			case <-ctx.Done():
				return s.VerifiedAudience{}, ctx.Err()
			}
		}
		return s.VerifiedAudience{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Handle: loc.Handle, Source: "read", MeasuredAt: v.clock.now(), Subscribers: 160}, nil
	})}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { _, e := v.f.PublishShow(ctx, organiser, v.req().ShowRequest); result <- e }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	_, err = v.f.PublishShow(ctx, organiser, v.req().ShowRequest)
	close(resume)
	require.NoError(t, err)
	require.NoError(t, <-result)
	require.Len(t, v.booking().Book[0].Uses, 1)
}
