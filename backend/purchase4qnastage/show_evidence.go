package purchase4qnastage

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
)

// ErrShowEvidencePending leaves the reserved show on its original purchase
// until QnAStage can establish the audience tier or delivery from its own facts.
var ErrShowEvidencePending = errors.New("verified show evidence is unavailable")

var errShowAudiencePending = errors.Join(ErrShowEvidencePending, showpurchase.ErrAudienceUnverified)

// RecordedShowEvidence consumes the server-owned snapshot. The provider
// adapter is responsible for establishing destination health before it records
// any confirmed time. A provider session ID or elapsed room time is insufficient.
type RecordedShowEvidence struct {
	// Now defaults to the server clock.
	Now func() time.Time
	// MaxAudienceAge is the host's allowed age of an audience observation at
	// first booking. Zero disables redemption from stored audience evidence.
	MaxAudienceAge time.Duration
	// VerifyFinalMeasurement must match the observer's sealed result for the
	// supplied show's exact broadcast and final intervals in this transaction.
	// An ended show alone may still be receiving corrections.
	VerifyFinalMeasurement func(context.Context, dal.ReadTransaction, dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo) error
}

var _ ShowEvidence = RecordedShowEvidence{}

func (r RecordedShowEvidence) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r RecordedShowEvidence) AudienceTier(_ context.Context, _ dal.ReadTransaction, _ dal4qnastage.ShowRef, show *dbo4qnastage.ShowDbo) (string, error) {
	if show == nil || show.LevelKind() != dbo4qnastage.LevelVideo || show.Channel == nil || show.Channel.Platform == "" || show.Channel.Handle == "" {
		return "", errShowAudiencePending
	}
	level := show.Level
	if level.Subscribers == nil {
		return "", errShowAudiencePending
	}
	var sampled time.Time
	switch level.Source {
	case "read":
		sampled = level.ReadAt
		if show.Channel.Platform != "youtube" || level.ReadAt.IsZero() || level.ReadAt.After(r.now()) {
			return "", errShowAudiencePending
		}
	case "confirmed":
		if level.ConfirmedBy == nil || !validID(*level.ConfirmedBy) || level.ConfirmedAt == nil || level.ConfirmedAt.IsZero() || level.ConfirmedAt.After(r.now()) {
			return "", errShowAudiencePending
		}
		sampled = *level.ConfirmedAt
	default:
		return "", errShowAudiencePending
	}
	if r.MaxAudienceAge <= 0 || !r.now().Before(sampled.Add(r.MaxAudienceAge)) {
		return "", errShowAudiencePending
	}
	band, tier := const4qnastage.AudienceBand(*level.Subscribers)
	if tier != "" && (strings.EqualFold(level.Band, band) || tier == "5" && level.Band == "10,000,000 and more") {
		return tier, nil
	}
	return "", errShowAudiencePending
}

func (r RecordedShowEvidence) Delivered(ctx context.Context, tx dal.ReadwriteTransaction, ref dal4qnastage.ShowRef) (bool, error) {
	show, err := readMeasuredShow(ctx, tx, ref)
	if err != nil {
		return false, err
	}
	if show.EndedAt != nil && show.EndedAt.After(r.now()) {
		return false, ErrShowEvidencePending
	}
	delivered, err := measuredDelivery(show)
	if err != nil {
		return false, err
	}
	// Both consuming a show and releasing it become permanent. A
	// destination may correct an earlier interval after the host ends the show.
	if r.VerifyFinalMeasurement == nil {
		return false, ErrShowEvidencePending
	}
	if err = r.VerifyFinalMeasurement(ctx, tx, ref, show); err != nil {
		return false, err
	}
	return delivered, nil
}

// The Firestore decoder maps an empty stored array to a nil typed slice.
// Only an explicit array can establish a measured zero. Missing and null leave
// the reservation intact. The raw field is read in the same transaction.
func readMeasuredShow(ctx context.Context, tx dal.ReadTransaction, ref dal4qnastage.ShowRef) (*dbo4qnastage.ShowDbo, error) {
	key := dal4qnastage.NewShowKey(ref)
	show := new(dbo4qnastage.ShowDbo)
	if err := tx.Get(ctx, record.NewRecordWithData(key, show)); err != nil {
		return nil, err
	}
	if show.Stream != nil && show.Stream.Intervals == nil {
		var raw map[string]any
		if err := tx.Get(ctx, record.NewRecordWithData(key, &raw)); err != nil {
			return nil, err
		}
		stream, _ := raw["stream"].(map[string]any)
		if intervals, ok := stream["intervals"].([]any); ok && intervals != nil && len(intervals) == 0 {
			show.Stream.Intervals = []dbo4qnastage.StreamInterval{}
		}
	}
	return show, nil
}

func measuredDelivery(show *dbo4qnastage.ShowDbo) (bool, error) {
	stream := show.Stream
	if show.State != dbo4qnastage.ShowStateEnded || show.LevelKind() != dbo4qnastage.LevelVideo ||
		show.LiveAt == nil || show.LiveAt.IsZero() || show.EndedAt == nil || show.EndedAt.Before(*show.LiveAt) {
		return false, ErrShowEvidencePending
	}
	if stream == nil || stream.Intervals == nil || len(stream.Intervals) > 50 ||
		(stream.Measurement != "complete" && stream.Measurement != "incomplete") {
		return false, ErrShowEvidencePending
	}
	spans := make([]ReceivedSpan, 0, len(stream.Intervals))
	for _, interval := range stream.Intervals {
		end := interval.Stop
		if end == nil {
			end = interval.ConfirmedAt
		}
		if interval.Start.Before(*show.LiveAt) || end == nil || end.IsZero() || end.Before(interval.Start) || end.After(*show.EndedAt) {
			return false, ErrShowEvidencePending
		}
		if interval.ConfirmedAt != nil && (interval.ConfirmedAt.Before(interval.Start) || interval.ConfirmedAt.After(*end)) {
			return false, ErrShowEvidencePending
		}
		spans = append(spans, ReceivedSpan{interval.Start, *end})
	}
	if receivedTenMinutes(spans) {
		return true, nil
	}
	if stream.Measurement != "complete" {
		return false, ErrShowEvidencePending
	}
	return false, nil
}

// Both pack and individual shows use the union of confirmed receiver intervals.
func receivedTenMinutes(spans []ReceivedSpan) bool {
	slices.SortFunc(spans, func(a, b ReceivedSpan) int { return a.Start.Compare(b.Start) })
	var through time.Time
	var elapsed time.Duration
	const threshold = 10 * time.Minute
	for _, s := range spans {
		start := s.Start
		if start.Before(through) {
			start = through
		}
		if s.End.After(start) {
			duration := s.End.Sub(start)
			if duration >= threshold-elapsed {
				return true
			}
			elapsed += duration
			through = s.End
		}
	}
	return false
}
