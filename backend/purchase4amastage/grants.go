package purchase4amastage

import (
	"context"
	"math"
	"reflect"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	s "github.com/sneat-co/amastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// Free-show grants (storage F2) in the Book: a grant is read as a purchase
// with no money (plan GrantPlan, PaidCents 0, no order or payment), so
// booking, release and delivery count its shows exactly like a pack's.
// Nothing about a grant reaches Paymentus: CheckShowFunding passes it, and
// the order-based reads (returns, renewals, delivered packs) never see it.
const (
	// GrantPlan is a grant's plan in the Book.
	GrantPlan = "grant"
	// GrantIDPrefix starts a grant's purchase ID ("fsg_" + its code), the
	// value a show's purchaseID holds when a grant funds it.
	GrantIDPrefix = const4amastage.FreeShowGrantIDPrefix
)

// IsGrantID reports whether a show's purchaseID names a grant.
func IsGrantID(id string) bool { return strings.HasPrefix(id, GrantIDPrefix) }

func grantCode(id string) string { return strings.TrimPrefix(id, GrantIDPrefix) }

// toGrant reads a grant as a Book entry.
func toGrant(spaceID string, g *dbo4amastage.FreeShowGrantDbo) (s.Purchase, error) {
	if err := g.Validate(); err != nil || !validID(g.CodeID) {
		return s.Purchase{}, s.ErrInvalid
	}
	p := s.Purchase{
		Settlement: s.Settlement{
			ID: GrantIDPrefix + g.CodeID, Scope: s.Scope{SpaceID: spaceID, PayerUserID: g.ClaimantUserID},
			Offer:  s.Offer{Plan: GrantPlan, Tier: g.Band, Units: g.Units},
			PaidAt: g.ClaimedAt, Start: g.ClaimedAt, End: g.PeriodEnd,
		},
		Closed: g.Closed, Revision: uint64(g.Revision),
	}
	for _, u := range g.Uses {
		p.Uses = append(p.Uses, s.Use{ShowID: u.ShowID, Delivered: u.Delivered})
	}
	return p, nil
}

func grantRecord(spaceID, codeID string) (record.Record, *dbo4amastage.FreeShowGrantDbo) {
	g := new(dbo4amastage.FreeShowGrantDbo)
	return record.NewRecordWithData(dal4amastage.NewFreeShowGrantKey(coretypes.SpaceID(spaceID), codeID), g), g
}

// readGrant reads one grant by its purchase ID.
func readGrant(ctx context.Context, tx dal.ReadTransaction, spaceID, id string) (s.Purchase, error) {
	code := grantCode(id)
	if !validID(code) || coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return s.Purchase{}, s.ErrInvalid
	}
	rec, g := grantRecord(spaceID, code)
	if err := tx.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return s.Purchase{}, s.ErrConflict
		}
		return s.Purchase{}, err
	}
	if g.CodeID != code { // the stored body names another grant
		return s.Purchase{}, s.ErrInvalid
	}
	return toGrant(spaceID, g)
}

// readGrants reads the claimant's grants in the Space that may fund a show
// on channel: an email grant funds any show, a channel grant only shows on
// that channel (founder ruling: "Only that channel").
func readGrants(ctx context.Context, tx dal.ReadTransaction, scope s.Scope, channel *dbo4amastage.ShowChannel) (s.Book, error) {
	q := dal.NewQueryBuilder(dal.From(dal4amastage.NewFreeShowGrantsRef(coretypes.SpaceID(scope.SpaceID)))).
		WhereField("claimantUserID", dal.Equal, scope.PayerUserID).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4amastage.FreeShowGrantsCollection, reflect.String, new(dbo4amastage.FreeShowGrantDbo))
		})
	recs, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
	if err != nil {
		return nil, err
	}
	var b s.Book
	for _, r := range recs {
		g := r.Data().(*dbo4amastage.FreeShowGrantDbo)
		if id, _ := r.Key().ID.(string); g.CodeID != id {
			return nil, s.ErrInvalid // the stored body names another grant
		}
		p, err := toGrant(scope.SpaceID, g) // every grant is checked, used or not
		if err != nil {
			return nil, err
		}
		if g.Target.ChannelID != "" && (channel == nil || channel.Platform != g.Target.Platform || channel.ChannelID != g.Target.ChannelID) {
			continue
		}
		b = append(b, p)
	}
	return b, nil
}

// writeGrant stores a grant's uses, revision and closed flag with a field
// update, so it reads nothing in the write phase (Firestore: reads before
// writes). The Book that changed them was read from the same grant in this
// transaction; the checks here are the grant's own (Validate) on those fields.
func writeGrant(ctx context.Context, tx dal.ReadwriteTransaction, p s.Purchase) error {
	code := grantCode(p.ID)
	if !IsGrantID(p.ID) || !validID(code) || coretypes.ValidateSpaceID(coretypes.SpaceID(p.Scope.SpaceID)) != nil ||
		p.Offer.Units < 1 || p.Offer.Units > dbo4amastage.MaxFreeShowUnits || len(p.Uses) > p.Offer.Units ||
		p.Revision < 1 || p.Revision > math.MaxInt64 {
		return s.ErrInvalid
	}
	uses := make([]dbo4amastage.PurchaseUse, 0, len(p.Uses))
	seen := make(map[string]bool, len(p.Uses))
	for _, u := range p.Uses {
		if u.ShowID == "" || seen[u.ShowID] {
			return s.ErrInvalid
		}
		seen[u.ShowID] = true
		uses = append(uses, dbo4amastage.PurchaseUse{ShowID: u.ShowID, Delivered: u.Delivered})
	}
	key := dal4amastage.NewFreeShowGrantKey(coretypes.SpaceID(p.Scope.SpaceID), code)
	return tx.Update(ctx, key, []update.Update{
		update.ByFieldName("uses", uses), update.ByFieldName("revision", int64(p.Revision)), update.ByFieldName("closed", p.Closed),
	})
}
