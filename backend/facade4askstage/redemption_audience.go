package facade4askstage

import (
	"context"
	"errors"
	"time"

	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
)

// RedemptionAudience obtains the actual show's audience before reserving a unit.
// Provider calls run outside Firestore retries. The transaction rereads the show
// and binds the sample to the exact locator before allowing the reservation.
type RedemptionAudience struct {
	Resolver s.PurchaseAudienceResolver
	MaxAge   time.Duration
}

// Ready reports whether a new paid customer can verify the audience at delivery.
func (r *RedemptionAudience) Ready() bool {
	return r != nil && r.Resolver != nil && r.MaxAge > 0
}

type redemptionLookup struct{ channel s.ChannelLocator }

func (*redemptionLookup) Error() string { return "show audience lookup required" }

type redemptionSample struct {
	channel  s.ChannelLocator
	audience s.VerifiedAudience
	err      error
}

func (r *RedemptionAudience) measure(ctx context.Context, show dal4askstage.ShowRef, caller Caller, channel s.ChannelLocator) *redemptionSample {
	scope := s.Scope{SpaceID: string(show.SpaceID), PayerUserID: caller.UserID}
	a, err := r.Resolver.ResolvePurchaseAudience(ctx, scope, channel)
	return &redemptionSample{channel: channel, audience: a, err: err}
}
func (r *RedemptionAudience) apply(show *dbo4askstage.ShowDbo, sample *redemptionSample, now time.Time) error {
	if !r.Ready() {
		return s.ErrRedemptionAudienceUnavailable
	}
	if show.Channel == nil {
		return s.ErrRedemptionAudienceUnverified
	}
	locator := s.ChannelLocator{Platform: show.Channel.Platform, Handle: show.Channel.Handle}
	if !locator.Valid() {
		return s.ErrRedemptionAudienceUnverified
	}
	if sample == nil {
		return &redemptionLookup{channel: locator}
	}
	if sample.channel != locator {
		return ErrStale
	}
	if sample.err != nil {
		// A current, server-owned manual review of this show's locator also
		// supports private counts and providers without an automatic reader.
		if validManualAssessment(show.Level, now, r.MaxAge) {
			return nil
		}
		if errors.Is(sample.err, s.ErrAudienceUnverified) || errors.Is(sample.err, s.ErrInvalid) {
			return s.ErrRedemptionAudienceUnverified
		}
		return s.ErrRedemptionAudienceUnavailable
	}
	a := sample.audience
	if a.CheckFresh(locator, now, r.MaxAge) != nil {
		return s.ErrRedemptionAudienceUnverified
	}
	level := *show.Level
	level.Band, _ = const4askstage.AudienceBand(a.Subscribers)
	level.Subscribers, level.Source = &a.Subscribers, a.Source
	level.ReadAt, level.ConfirmedAt, level.ConfirmedBy = time.Time{}, nil, nil
	if a.Source == "read" {
		level.ReadAt = a.MeasuredAt
	} else {
		level.ConfirmedAt, level.ConfirmedBy = &a.MeasuredAt, &a.OperatorID
	}
	show.Level = &level
	return nil
}

func validManualAssessment(level *dbo4askstage.ShowLevel, now time.Time, maxAge time.Duration) bool {
	if level.Source != "confirmed" || level.ConfirmedAt == nil || level.ConfirmedAt.IsZero() || level.ConfirmedAt.After(now) || !now.Before(level.ConfirmedAt.Add(maxAge)) || level.Subscribers == nil || level.ConfirmedBy == nil || !callInID.MatchString(*level.ConfirmedBy) {
		return false
	}
	band, tier := const4askstage.AudienceBand(*level.Subscribers)
	return tier != "" && level.Band == band
}
