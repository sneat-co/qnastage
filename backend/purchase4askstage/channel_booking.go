package purchase4askstage

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
)

// ChannelBookingAuthority reads both original and current identities in the
// show transaction. Neither provider network calls nor client assertions
// belong in these reads. An unbound order means a positively identified legacy
// purchase. A missing or contradictory expected binding must return an error.
type ChannelBookingAuthority interface {
	OriginalPurchaseChannel(context.Context, dal.ReadTransaction, s.Scope, string) (s.ChannelIdentity, bool, error)
	ShowChannel(context.Context, dal.ReadTransaction, dal4askstage.ShowRef, *dbo4askstage.ShowDbo) (s.ChannelIdentity, error)
}

// ChannelBookingEvidence keeps original prices for a verified channel. Legacy
// grants continue to use the contemporaneous verified tier.
type ChannelBookingEvidence struct {
	ShowEvidence
	Channels ChannelBookingAuthority
}

func (e *ChannelBookingEvidence) matches(ctx context.Context, tx dal.ReadTransaction, show dal4askstage.ShowRef, stored *dbo4askstage.ShowDbo, p *s.Purchase) (bool, error) {
	original, bound, err := e.Channels.OriginalPurchaseChannel(ctx, tx, p.Scope, p.OrderID)
	if err != nil {
		return false, err
	}
	if !bound {
		if original != (s.ChannelIdentity{}) {
			return false, s.ErrConflict
		}
		tier, err := e.AudienceTier(ctx, tx, show, stored)
		return p.Offer.Tier == tier, err
	}
	if !original.Valid() {
		return false, s.ErrConflict
	}
	current, err := e.Channels.ShowChannel(ctx, tx, show, stored)
	if err != nil {
		return false, err
	}
	if !current.Valid() {
		return false, ErrShowEvidencePending
	}
	return current == original, nil
}
