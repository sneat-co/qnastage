package facade4amastage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/admin4amastage"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/amastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// Free-show codes (section 2 of /admin; storage F1+F2, approved 2026-11-20).
// A platform admin's code grants N free shows at one audience band to one
// email or one channel. Claiming it (founder rulings, 2026-11-20):
//   - an email code: only a signed-in account whose verified email is it;
//   - a channel code: only a verified owner of that channel, into a Space
//     the channel is linked to, and only that channel's shows draw on it;
//   - the claim counts as the claimant's first purchase (D3
//     firstPurchaseAt), ending voucher and €10-code eligibility.
// The claim writes, in one transaction: the grant record (F2), the code's
// one acceptance (F1) and the first purchase.

// FreeShows is Invitus's free-show code surface (discount4invitus.Service).
type FreeShows interface {
	ReadFreeShowsTx(ctx context.Context, tx dal.ReadSession, id string) (facade4invitus.InviteEntry, error)
	AcceptFreeShowsTx(ctx context.Context, tx dal.ReadwriteTransaction, entry facade4invitus.InviteEntry, userID string, at time.Time) error
}

var _ FreeShows = (*discount4invitus.Service)(nil)

// Refusals of a free-show claim.
var (
	// ErrFreeShowsUnavailable: the host bound no free-show port, or no
	// first-purchase recorder (a claim must record the first purchase).
	ErrFreeShowsUnavailable = errors.New("amastage: free-show codes are not available")
	// ErrFreeShowsNotYours: the code is for another email or channel.
	ErrFreeShowsNotYours = errors.New("amastage: this free-show code is for another account or channel")
	// ErrFreeShowsEmailUnverified: an email code claimed by its email's
	// account before the address is verified.
	ErrFreeShowsEmailUnverified = errors.New("amastage: verify your email address to claim this code")
	// ErrFreeShowsChannelNotLinked: a channel code into a Space the channel
	// is not linked to.
	ErrFreeShowsChannelNotLinked = errors.New("amastage: link the channel to this Space first")
	// ErrFreeShowsDiscountHeld: the claimant holds a live reserved
	// first-purchase discount (an open discounted checkout). The claim is
	// their first purchase, so it waits until that checkout is paid or its
	// hold lapses: else both would count as the first (no stacking).
	ErrFreeShowsDiscountHeld = errors.New("amastage: finish or let lapse your open discounted checkout first")
)

// FreeShowsClaimant is what the verified sign-in says about the claimant.
type FreeShowsClaimant struct {
	Email         string
	EmailVerified bool
}

// ClaimFreeShowsRequest names the code and the Space to grant the shows to.
type ClaimFreeShowsRequest struct {
	Code    string            `json:"code"`
	SpaceID coretypes.SpaceID `json:"spaceID"`
}

// FreeShowsClaimed is a successful claim.
type FreeShowsClaimed struct {
	Code      string                      `json:"code"`
	SpaceID   coretypes.SpaceID           `json:"spaceID"`
	Units     int                         `json:"units"`
	Band      string                      `json:"band"`
	PeriodEnd time.Time                   `json:"periodEnd"`
	Target    dbo4amastage.FreeShowTarget `json:"target"`
}

// ClaimFreeShows grants a free-show code's shows to req.SpaceID for caller.
// The caller must own or administer the Space. Replaying a claim the caller
// already made into the same Space answers it again.
func (f *Facade) ClaimFreeShows(ctx context.Context, caller Caller, req ClaimFreeShowsRequest) (FreeShowsClaimed, error) {
	var out FreeShowsClaimed
	if unbound(f.freeShows) || (f.discounts == nil && f.firstPurchases == nil) {
		return out, ErrFreeShowsUnavailable
	}
	// A link's code is upper-case; a mistyped one is no such code.
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	if coretypes.ValidateSpaceID(req.SpaceID) != nil {
		return out, ErrBadRequest
	}
	if !dbo4invitus.IsFreeShowsID(req.Code) {
		return out, discount4invitus.ErrFreeShowsNotFound
	}
	if err := f.planner(ctx, caller, req.SpaceID); err != nil {
		if errors.Is(err, ErrShowNotFound) {
			return out, ErrForbidden
		}
		return out, err
	}
	// The channel facts come from videostreaming, outside the transaction:
	// learn the target first, then check ownership, then claim. The planner
	// role and channel ownership are read before the claim transaction, the
	// way every planner step reads roles; a role or ownership withdrawn in
	// that window of a request still lets this one claim complete.
	var target dbo4invitus.FreeShowsTarget
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		//firestore:path ext/invitus/invites/{id} -- Invitus free-show code invite (founder-approved storage F1, 2026-11-20; collection definition: sneat-co/sneat-datatug#28)
		entry, err := f.freeShows.ReadFreeShowsTx(ctx, tx, req.Code)
		if err != nil {
			return err
		}
		// ReadFreeShowsTx validated the stored code: its target parses.
		target, _ = dbo4invitus.ParseFreeShowsTarget(entry.Data.TargetIDs[1])
		return nil
	})
	if err != nil {
		if claimed, ok, fault := f.replayed(ctx, caller, req, err); fault != nil || ok {
			return claimed, fault
		}
		return out, err
	}
	if err = f.checkFreeShowsTarget(ctx, caller, target); err != nil {
		return out, err
	}
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.clock().UTC().Truncate(time.Microsecond) // per attempt: a retry claims at its own time
		// Reads: the code, the Space record (a channel code needs the link),
		// the grant (one per code) and the first-purchase state.
		//firestore:path ext/invitus/invites/{id} -- Invitus free-show code invite (founder-approved storage F1, 2026-11-20; collection definition: sneat-co/sneat-datatug#28)
		entry, err := f.freeShows.ReadFreeShowsTx(ctx, tx, req.Code)
		if err != nil {
			return err
		}
		inv := entry.Data
		if inv.TargetIDs[1] != target.String() {
			return ErrTryAgain // the code changed between the reads
		}
		if target.ChannelID != "" {
			var space dbo4amastage.SpaceDbo
			if err := tx.Get(ctx, record.NewRecordWithData(dal4amastage.NewSpaceRecordKey(req.SpaceID), &space)); err != nil && !record.IsNotFound(err) {
				return err
			}
			if !slices.ContainsFunc(space.Channels, func(c dbo4amastage.SpaceChannel) bool {
				return c.Platform == target.Kind && c.ChannelID == target.ChannelID
			}) {
				return ErrFreeShowsChannelNotLinked
			}
		}
		step, err := f.prepareFirstPurchaseTx(ctx, tx, caller.UserID, "", "free-shows:"+req.Code, now)
		if err != nil {
			return err
		}
		if step != nil && discountHeld(step.state, now) {
			return ErrFreeShowsDiscountHeld
		}
		grant := &dbo4amastage.FreeShowGrantDbo{
			CodeID: req.Code, GrantedByUserID: inv.FromUserID, ClaimantUserID: caller.UserID,
			Target: freeShowTarget(target), Units: inv.GrantUnits, Band: inv.GrantBand,
			Uses: []dbo4amastage.PurchaseUse{}, Revision: 1, ClaimedAt: now, PeriodEnd: now.Add(dbo4amastage.FreeShowGrantPeriod),
		}
		if err := grant.Validate(); err != nil {
			return ErrBadRequest
		}
		// Writes.
		if err := tx.Insert(ctx, record.NewRecordWithData(dal4amastage.NewFreeShowGrantKey(req.SpaceID, req.Code), grant)); err != nil {
			return err
		}
		if err := f.freeShows.AcceptFreeShowsTx(ctx, tx, entry, caller.UserID, now); err != nil {
			return err
		}
		if err := step.Write(ctx, tx); err != nil {
			return err
		}
		out = claimedFrom(req, grant)
		return nil
	})
	if err != nil {
		if claimed, ok, fault := f.replayed(ctx, caller, req, err); fault != nil || ok {
			return claimed, fault // claimed by this caller's concurrent request
		}
		return FreeShowsClaimed{}, err
	}
	return out, nil
}

// replayed answers a replay: the code is claimed and its grant is the
// caller's in this Space. A grant that is missing or another claimant's is
// no replay (false); a failed read or a stored grant that breaks its rules
// is a server fault (the error), never "claimed".
func (f *Facade) replayed(ctx context.Context, caller Caller, req ClaimFreeShowsRequest, refusal error) (FreeShowsClaimed, bool, error) {
	if !errors.Is(refusal, discount4invitus.ErrFreeShowsClaimed) {
		return FreeShowsClaimed{}, false, nil
	}
	var grant dbo4amastage.FreeShowGrantDbo
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4amastage.NewFreeShowGrantKey(req.SpaceID, req.Code), &grant))
	})
	if record.IsNotFound(err) {
		return FreeShowsClaimed{}, false, nil
	}
	if err != nil {
		return FreeShowsClaimed{}, false, err
	}
	if grant.CodeID != req.Code || grant.Validate() != nil {
		return FreeShowsClaimed{}, false, fmt.Errorf("amastage: stored free-show grant %s in %s is invalid", req.Code, req.SpaceID)
	}
	if grant.ClaimantUserID != caller.UserID {
		return FreeShowsClaimed{}, false, nil
	}
	return claimedFrom(req, &grant), true, nil
}

func claimedFrom(req ClaimFreeShowsRequest, g *dbo4amastage.FreeShowGrantDbo) FreeShowsClaimed {
	return FreeShowsClaimed{Code: req.Code, SpaceID: req.SpaceID, Units: g.Units, Band: g.Band, PeriodEnd: g.PeriodEnd, Target: g.Target}
}

func freeShowTarget(t dbo4invitus.FreeShowsTarget) dbo4amastage.FreeShowTarget {
	if t.Kind == dbo4invitus.FreeShowsTargetEmail {
		return dbo4amastage.FreeShowTarget{Kind: t.Kind, Email: t.Email}
	}
	return dbo4amastage.FreeShowTarget{Kind: t.Kind, Platform: t.Kind, ChannelID: t.ChannelID}
}

// checkFreeShowsTarget: an email code needs the caller's verified email to
// be it; a channel code needs the caller to be a verified owner of it, and
// the stream channel port that verifies a show's channel at publish. The
// email is read only for an email code. An unverified email is refused
// before it is compared, so the answer never tells whose code it is.
func (f *Facade) checkFreeShowsTarget(ctx context.Context, caller Caller, t dbo4invitus.FreeShowsTarget) error {
	if t.Kind == dbo4invitus.FreeShowsTargetEmail {
		if f.claimantEmail == nil {
			return ErrFreeShowsUnavailable
		}
		who, err := f.claimantEmail(ctx, caller.UserID)
		if err != nil {
			return err
		}
		if !who.EmailVerified {
			return ErrFreeShowsEmailUnverified
		}
		if strings.ToLower(strings.TrimSpace(who.Email)) != t.Email {
			return ErrFreeShowsNotYours
		}
		return nil
	}
	if f.adminChannels == nil || f.streamChannels == nil {
		// Without the stream channel port PublishShow can never verify the
		// show's channel, so a channel grant could fund no show.
		return ErrFreeShowsUnavailable
	}
	ref := admin4amastage.ChannelRef{Platform: t.Kind, ChannelID: t.ChannelID}
	found, err := f.adminChannels.ReadChannels(ctx, []admin4amastage.ChannelRef{ref})
	if err != nil {
		return err
	}
	ch, ok := found[ref]
	if !ok || !ch.Verified || !slices.Contains(ch.OwnerUserIDs, caller.UserID) {
		return ErrFreeShowsNotYours
	}
	return nil
}

// ErrGrantChannel refuses streaming a show a channel grant funds anywhere
// but on that channel (founder ruling: "Only that channel").
var ErrGrantChannel = fmt.Errorf("%w: these free shows stream only on the channel they were given to", ErrBadRequest)

// grantChannelGate keeps a show funded by a channel grant on the grant's
// channel at go-live, the one step that can still choose the channel once a
// show is funded (plan edits refuse a channel change then). Like
// paidChannelGate, every destination must be a saved destination of that
// channel; a pasted stream key is refused. Going live without a stream is
// allowed. It only reads.
func grantChannelGate(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, s *dbo4amastage.ShowDbo, asked VideoStartRequest) error {
	code, ok := strings.CutPrefix(s.PurchaseID, const4amastage.FreeShowGrantIDPrefix)
	pasted := asked.Target != nil || asked.SecondTarget != nil || asked.VerticalTarget != nil
	if !ok || !pasted && len(asked.DestinationIDs) == 0 {
		return nil // not a grant, or no stream
	}
	// The show names a grant: it must exist and be valid, else the server
	// broke an invariant (fail closed, never as "no such show").
	fault := fmt.Errorf("amastage: show %s names free-show grant %q that is missing or invalid", show.ShowID, code)
	if !dbo4invitus.IsFreeShowsID(code) {
		return fault
	}
	var g dbo4amastage.FreeShowGrantDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4amastage.NewFreeShowGrantKey(show.SpaceID, code), &g)); err != nil {
		if record.IsNotFound(err) {
			return fault
		}
		return err
	}
	if g.CodeID != code || g.Validate() != nil {
		return fault
	}
	if g.Target.Kind == dbo4invitus.FreeShowsTargetEmail {
		return nil // an email grant funds a show on any channel
	}
	if pasted || asked.Channel == nil || asked.Channel.Platform != g.Target.Platform || asked.Channel.ChannelID != g.Target.ChannelID {
		return ErrGrantChannel
	}
	return nil
}

// discountHeld reports whether the payer holds a reserved first-purchase
// discount claim whose checkout may still be paid at now: that payment
// would consume the discount after the claim.
func discountHeld(st *discount4invitus.FirstDiscountState, now time.Time) bool {
	if st == nil {
		return false
	}
	c := st.User.DiscountClaim
	// The checkout stays payable ReleaseSkew past the hold (a slow 3-D
	// Secure confirmation), as the release proof counts it (PrepareReleaseTx).
	return c != nil && c.Status == dbo4invitus.DiscountClaimReserved && c.ExpiresAt.Add(showpurchase.ReleaseSkew).After(now)
}
