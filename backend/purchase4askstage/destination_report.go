package purchase4askstage

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	d "github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// FinalDestinationReader reads a previously authenticated, immutable observation
// for the original broadcast, using the supplied transaction. The observer binds
// each original output to its actual receiver. It must independently certify
// continuous media receipt within each span. Instance uptime, two positive
// samples or an archive's container duration cannot establish such a span.
type FinalDestinationReader func(context.Context, dal.ReadTransaction, dal4askstage.ShowRef) (FinalDestinationReport, error)

type FinalDestinationReport struct {
	Show                      dal4askstage.ShowRef
	StampID, ProviderStreamID string
	LiveAt, EndedAt           time.Time
	Sealed                    bool
	Destinations              []DestinationReceipt
}

type DestinationReceipt struct {
	Label string
	// OriginalID comes from the original output assignment. ReceiverID comes
	// from independent receipt evidence. Neither contains ingest credentials.
	OriginalID, ReceiverID string
	// Complete certifies both received and absent time over the whole window.
	Complete bool
	Received []ReceivedSpan
}

type ReceivedSpan struct{ Start, End time.Time }

// DestinationReservations is the host binding for purchased video shows.
// End and the existing sweep both use ResolveEnded. Until a qualified observer
// supplies the exact sealed report, neither can irreversibly resolve a booking.
func (store *Store) DestinationReservations(read FinalDestinationReader, maxAudienceAge time.Duration) (f.PurchasedShows, error) {
	if read == nil || maxAudienceAge <= 0 {
		return nil, ErrShowEvidencePending
	}
	bookings, err := store.ShowReservations(RecordedShowEvidence{
		Now: store.now, MaxAudienceAge: maxAudienceAge, VerifyFinalMeasurement: read.VerifyFinalMeasurement,
	})
	if err != nil {
		return nil, err
	}
	return destinationReservations{bookings, store.db, read}, nil
}

type destinationReservations struct {
	f.PurchasedShows
	db   dal.DB
	read FinalDestinationReader
}

func (r destinationReservations) ResolveEnded(ctx context.Context, ref dal4askstage.ShowRef) error {
	err := r.PurchasedShows.ResolveEnded(ctx, ref)
	if !errors.Is(err, ErrShowEvidencePending) {
		return err
	}
	if err = r.read.Project(ctx, r.db, ref); err != nil {
		return err
	}
	// Revalidate the exact report before changing the purchase. A crash after
	// projection or concurrent close is recovered by the same entry point.
	return r.PurchasedShows.ResolveEnded(ctx, ref)
}

// Project writes only the two approved D12 fields. Source and show are read on
// each retry. The same sealed source is required again when the booking settles.
func (read FinalDestinationReader) Project(ctx context.Context, db dal.DB, ref dal4askstage.ShowRef) error {
	if read == nil || db == nil || coretypes.ValidateSpaceID(ref.SpaceID) != nil || !validID(ref.ShowID) {
		return ErrShowEvidencePending
	}
	return db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		show, err := readMeasuredShow(ctx, tx, ref)
		if err != nil {
			return err
		}
		intervals, quality, err := read.projection(ctx, tx, ref, show)
		if err != nil || sameMeasurement(show.Stream, intervals, quality) {
			return err
		}
		return tx.Update(ctx, dal4askstage.NewShowKey(ref), []update.Update{
			update.ByFieldPath([]string{"stream", "intervals"}, intervals),
			update.ByFieldPath([]string{"stream", "measurement"}, quality),
		})
	})
}

// VerifyFinalMeasurement supplies the transaction-bound RecordedShowEvidence
// verifier. A missing, incomplete or differently scoped observation cannot
// silently turn an unmeasured show into a refundable one.
func (read FinalDestinationReader) VerifyFinalMeasurement(ctx context.Context, tx dal.ReadTransaction, ref dal4askstage.ShowRef, show *d.ShowDbo) error {
	intervals, quality, err := read.projection(ctx, tx, ref, show)
	if err != nil {
		return err
	}
	if !sameMeasurement(show.Stream, intervals, quality) {
		return ErrShowEvidencePending
	}
	return nil
}

func sameMeasurement(stream *d.ShowStream, intervals []d.StreamInterval, quality string) bool {
	return stream.Measurement == quality && stream.Intervals != nil && slices.EqualFunc(stream.Intervals, intervals, func(a, b d.StreamInterval) bool {
		return a.Start.Equal(b.Start) && a.Stop != nil && a.Stop.Equal(*b.Stop) && a.ConfirmedAt == nil
	})
}

func (read FinalDestinationReader) projection(ctx context.Context, tx dal.ReadTransaction, ref dal4askstage.ShowRef, show *d.ShowDbo) ([]d.StreamInterval, string, error) {
	if read == nil || tx == nil || show == nil || show.State != d.ShowStateEnded || show.LevelKind() != d.LevelVideo ||
		show.LiveAt == nil || show.LiveAt.IsZero() || show.EndedAt == nil || show.EndedAt.Before(*show.LiveAt) ||
		show.StampID == "" || show.Stream == nil || show.Stream.ProviderStreamID == nil || *show.Stream.ProviderStreamID == "" || len(show.Stream.Destinations) == 0 {
		return nil, "", ErrShowEvidencePending
	}
	report, err := read(ctx, tx, ref)
	if err != nil {
		return nil, "", err
	}
	if !report.Sealed || ref != report.Show || report.StampID != show.StampID || report.ProviderStreamID != *show.Stream.ProviderStreamID ||
		!report.LiveAt.Equal(*show.LiveAt) || !report.EndedAt.Equal(*show.EndedAt) || len(report.Destinations) != len(show.Stream.Destinations) {
		return nil, "", ErrShowEvidencePending
	}
	labels := make(map[string]bool, len(report.Destinations))
	for _, output := range show.Stream.Destinations {
		labels[output.Label] = true
	}
	seen := make(map[string]bool)
	spans := make([]ReceivedSpan, 0)
	quality := "complete"
	// B6 routes an incomplete show history to an operator for a negative
	// decision, even if later observations corroborate some received spans.
	if show.Stream.Measurement == "incomplete" {
		quality = "incomplete"
	}
	for _, dest := range report.Destinations {
		if dest.Label == "" || !labels[dest.Label] || dest.OriginalID == "" || dest.OriginalID != dest.ReceiverID || seen[dest.ReceiverID] {
			return nil, "", ErrShowEvidencePending
		}
		delete(labels, dest.Label)
		seen[dest.ReceiverID] = true
		if !dest.Complete {
			quality = "incomplete"
		}
		for _, span := range dest.Received {
			// Firestore stores timestamps with microsecond precision. Refuse
			// unrepresentable bounds rather than rounding across the threshold.
			if !span.Start.Before(span.End) || span.Start.Before(report.LiveAt) || span.End.After(report.EndedAt) ||
				span.Start.Nanosecond()%1000 != 0 || span.End.Nanosecond()%1000 != 0 {
				return nil, "", ErrShowEvidencePending
			}
			spans = append(spans, span)
		}
	}
	slices.SortFunc(spans, func(a, b ReceivedSpan) int { return a.Start.Compare(b.Start) })
	intervals := make([]d.StreamInterval, 0)
	for _, span := range spans {
		end := span.End.UTC()
		if n := len(intervals); n > 0 && !span.Start.After(*intervals[n-1].Stop) {
			if end.After(*intervals[n-1].Stop) {
				intervals[n-1].Stop = &end
			}
			continue
		}
		if len(intervals) == 50 {
			quality = "incomplete"
			break
		}
		intervals = append(intervals, d.StreamInterval{Start: span.Start.UTC(), Stop: &end})
	}
	return intervals, quality, nil
}

// SingleShowDelivery evaluates the same sealed report in the decision
// transaction used for an individual paid show. Incomplete evidence with
// fewer than ten confirmed minutes must go to human review.
func (read FinalDestinationReader) SingleShowDelivery(ctx context.Context, tx dal.ReadTransaction, ref dal4askstage.ShowRef, show *d.ShowDbo) (f.SingleShowMeasurement, error) {
	intervals, quality, err := read.projection(ctx, tx, ref, show)
	if err != nil {
		return f.SingleShowMeasurement{}, err
	}
	measured := *show
	stream := *show.Stream
	stream.Intervals, stream.Measurement = intervals, quality
	measured.Stream = &stream
	held, err := measuredDelivery(&measured)
	result := f.SingleShowMeasurement{Intervals: intervals, Quality: quality}
	if errors.Is(err, errIncompleteMeasurement) {
		result.Decision = f.SingleShowMeasurementIncomplete
		return result, nil
	}
	if err != nil {
		return f.SingleShowMeasurement{}, err
	}
	if held {
		result.Decision = f.SingleShowDelivered
		return result, nil
	}
	result.Decision = f.SingleShowUndelivered
	return result, nil
}
