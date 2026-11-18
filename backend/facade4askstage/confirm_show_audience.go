package facade4askstage

import (
	"context"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// AudienceOperatorCheck requires the authenticated person to hold the pilot operator
// permission for this show. Implementations check trusted authority in the supplied
// read transaction. A buyer's Space or show role does not confer this permission.
type AudienceOperatorCheck func(context.Context, dal.ReadTransaction, string, dal4askstage.ShowRef) error

type ConfirmShowAudienceRequest struct {
	ShowRequest
	Channel dbo4askstage.ShowChannel
	// Nil distinguishes an omitted count from a confirmed zero.
	Subscribers *int64
}

// ConfirmShowAudience records the first manual assessment of an unbooked video
// plan. A replay of the same assessment retains the original verifier and time.
func (f *Facade) ConfirmShowAudience(ctx context.Context, caller Caller, req ConfirmShowAudienceRequest) error {
	if f.requireAudienceOperator == nil || !callInID.MatchString(caller.UserID) ||
		strings.HasPrefix(caller.UserID, "__") && strings.HasSuffix(caller.UserID, "__") {
		return ErrForbidden
	}
	if err := checkSpaceID(req.SpaceID); err != nil {
		return err
	}
	if !validShowID(req.ShowID) || req.Subscribers == nil || *req.Subscribers < 0 ||
		!within(req.Channel.Platform, const4askstage.ChannelFieldMaxBytes) || !within(req.Channel.Handle, const4askstage.ChannelFieldMaxBytes) ||
		strings.TrimSpace(req.Channel.Platform) == "" || strings.TrimSpace(req.Channel.Handle) == "" {
		return ErrBadRequest
	}
	ref := dal4askstage.ShowRef{SpaceID: req.SpaceID, ShowID: req.ShowID}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := f.requireAudienceOperator(ctx, tx, caller.UserID, ref); err != nil {
			return err
		}
		var show dbo4askstage.ShowDbo
		key := dal4askstage.NewShowKey(ref)
		if err := mustGet(ctx, tx, record.NewRecordWithData(key, &show), ErrShowNotFound); err != nil {
			return err
		}
		if show.Kind != dbo4askstage.ShowKind || show.State != dbo4askstage.ShowStatePlanning ||
			show.LevelKind() != dbo4askstage.LevelVideo || show.Charge != nil || show.PurchaseID != "" || show.PublishedAt != nil {
			return ErrInvalidState
		}
		if show.Channel == nil || *show.Channel != req.Channel {
			return ErrStale
		}
		level := show.Level
		band, _ := const4askstage.AudienceBand(*req.Subscribers)
		now := f.now().UTC()
		if now.IsZero() {
			return ErrInvalidState
		}
		if level.Source != "" {
			if level.Source == "confirmed" && level.Subscribers != nil && *level.Subscribers == *req.Subscribers &&
				level.Band == band && level.ConfirmedBy != nil && *level.ConfirmedBy == caller.UserID &&
				level.ConfirmedAt != nil && !level.ConfirmedAt.IsZero() && !level.ConfirmedAt.After(now) {
				return nil
			}
			return ErrStale
		}
		if level.Subscribers != nil || level.Band != "" || !level.ReadAt.IsZero() || level.ConfirmedAt != nil || level.ConfirmedBy != nil {
			return ErrStale
		}
		level.Source, level.Subscribers, level.Band = "confirmed", req.Subscribers, band
		level.ConfirmedBy, level.ConfirmedAt = &caller.UserID, &now
		return tx.Update(ctx, key, []update.Update{set(level, dbo4askstage.FieldLevel)})
	})
}
