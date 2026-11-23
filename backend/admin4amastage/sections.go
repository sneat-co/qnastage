package admin4amastage

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
)

// ChargePaid is a single show's charge state once paid.
const ChargePaid = "paid"

// PurchaseRow is a purchase as the admin lists it: a pack or plan
// (spaces/{space}/ext/amastage/purchases) or a single show's charge (the
// show's charge).
type PurchaseRow struct {
	Kind          string    `json:"kind"` // "pack" | "plan" | "single"
	SpaceID       string    `json:"spaceID"`
	ID            string    `json:"id"` // invoice ID, or the charge ID
	ShowID        string    `json:"showID,omitempty"`
	PayerUserID   string    `json:"payerUserID"`
	PayerEmail    string    `json:"payerEmail,omitempty"`
	Plan          string    `json:"plan,omitempty"`
	Units         int       `json:"units,omitempty"`
	ListCents     int64     `json:"listCents"`
	DiscountCents int64     `json:"discountCents,omitempty"`
	DiscountCode  string    `json:"discountCode,omitempty"`
	PaidCents     int64     `json:"paidCents"`
	RefundCents   int64     `json:"refundCents,omitempty"`
	Status        string    `json:"status"`
	Mode          string    `json:"mode,omitempty"` // the rail's mode now: "test" | "live"
	At            time.Time `json:"at"`
}

func (s *Service) purchaseRow(p purchase) PurchaseRow {
	d := p.dbo
	kind := "pack"
	if d.Plan == "weekly" || d.Plan == "monthly" {
		kind = "plan"
	}
	row := PurchaseRow{
		Kind: kind, SpaceID: p.spaceID, ID: p.id, PayerUserID: d.PayerUserID, Plan: d.Plan, Units: d.Units,
		ListCents: int64(d.PaidCents + d.DiscountCents), DiscountCents: int64(d.DiscountCents), DiscountCode: d.DiscountCode,
		PaidCents: int64(d.PaidCents), Status: "active", Mode: s.cfg.Switches.PackMode, At: d.PaidAt,
	}
	switch {
	case d.ReturnReceipt != nil:
		row.Status, row.RefundCents = "refunded", d.ReturnReceipt.RefundCents
	case d.PendingReturn != nil:
		row.Status, row.RefundCents = "refund_pending", d.PendingReturn.RefundCents
	case d.Closed:
		row.Status = "closed"
	case d.Restricted:
		row.Status = "restricted"
	}
	return row
}

// chargeRow is a single show's charge, nil for a show with none.
func (s *Service) chargeRow(sh show) *PurchaseRow {
	c := sh.dbo.Charge
	if c == nil {
		return nil
	}
	row := &PurchaseRow{
		Kind: "single", SpaceID: sh.spaceID, ID: c.ID, ShowID: sh.showID, PayerUserID: sh.dbo.CreatedBy,
		DiscountCents: c.DiscountCents, DiscountCode: c.DiscountCode,
		Status: c.State, Mode: s.cfg.Switches.SingleShowMode, At: sh.dbo.CreatedAt,
	}
	// Only a paid charge collected money (a refund implies it was paid); an
	// open, expired or cancelled checkout paid nothing. A show's refund
	// records no amount, so RefundCents stays unknown (0).
	if c.State == ChargePaid || sh.dbo.Refund != nil {
		row.PaidCents = sh.dbo.PaidMinor()
	}
	if sh.dbo.Level != nil {
		row.ListCents = sh.dbo.Level.PriceMinor
	}
	if r := sh.dbo.Refund; r != nil {
		row.Status = "refund_" + r.State
	}
	return row
}

func (s *Service) withEmails(ctx context.Context, rows []PurchaseRow) ([]PurchaseRow, error) {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.PayerUserID
	}
	people, err := s.users(ctx, uniq(ids))
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].PayerEmail = people[rows[i].PayerUserID].Email
	}
	slices.SortStableFunc(rows, func(a, b PurchaseRow) int { return b.At.Compare(a.At) })
	return rows, nil
}

// RecentPurchases is section 3: the newest packs and plans of every Space
// and the single-show charges among the newest shows, newest first.
func (s *Service) RecentPurchases(ctx context.Context) ([]PurchaseRow, error) {
	packs, err := s.recentPurchases(ctx, RecentPurchases)
	if err != nil {
		return nil, err
	}
	shows, err := s.recentShows(ctx, RecentShowsWindow)
	if err != nil {
		return nil, err
	}
	rows := make([]PurchaseRow, 0, len(packs))
	for _, p := range packs {
		rows = append(rows, s.purchaseRow(p))
	}
	for _, sh := range shows {
		if row := s.chargeRow(sh); row != nil {
			rows = append(rows, *row)
		}
	}
	return s.withEmails(ctx, rows)
}

// SpaceView is one Space of a creator or of a lookup.
type SpaceView struct {
	SpaceID   string         `json:"spaceID"`
	Shows     []ShowRow      `json:"shows"`
	Channels  []ChannelFacts `json:"channels"`
	Purchases []PurchaseRow  `json:"purchases"`
}

// Creator is section 1: a person who created shows in one Space.
type Creator struct {
	User         UserFacts `json:"user"`
	ShowsCreated int       `json:"showsCreated"` // in the Space, at most SpaceShowsLimit
	LastShowAt   time.Time `json:"lastShowAt"`
	SpaceView
}

// spaceView reads a Space's shows, channels and purchases; with
// createdBy set, only that person's shows and purchases.
func (s *Service) spaceView(ctx context.Context, spaceID, createdBy string) (SpaceView, error) {
	v := SpaceView{SpaceID: spaceID, Shows: []ShowRow{}, Channels: []ChannelFacts{}, Purchases: []PurchaseRow{}}
	space, err := s.spaceRecord(ctx, spaceID)
	if err != nil {
		return v, err
	}
	shows, err := s.spaceShows(ctx, spaceID)
	if err != nil {
		return v, err
	}
	for _, sh := range shows {
		if createdBy != "" && sh.dbo.CreatedBy != createdBy {
			continue
		}
		v.Shows = append(v.Shows, sh.row())
		if row := s.chargeRow(sh); row != nil {
			v.Purchases = append(v.Purchases, *row)
		}
	}
	packs, err := s.spacePurchases(ctx, spaceID)
	if err != nil {
		return v, err
	}
	for _, p := range packs {
		if createdBy == "" || p.dbo.PayerUserID == createdBy {
			v.Purchases = append(v.Purchases, s.purchaseRow(p))
		}
	}
	if v.Purchases, err = s.withEmails(ctx, v.Purchases); err != nil {
		return v, err
	}
	refs := make([]ChannelRef, 0, len(space.Channels))
	for _, ch := range space.Channels {
		refs = append(refs, ChannelRef{Platform: ch.Platform, ChannelID: ch.ChannelID})
	}
	found, err := s.channels(ctx, refs)
	if err != nil {
		return v, err
	}
	for _, ref := range refs {
		facts, ok := found[ref]
		if !ok {
			facts = ChannelFacts{ChannelRef: ref}
		}
		v.Channels = append(v.Channels, facts)
	}
	return v, nil
}

// RecentCreators is section 1: the people behind the newest shows, newest
// first, one row per person and Space.
func (s *Service) RecentCreators(ctx context.Context) ([]Creator, error) {
	shows, err := s.recentShows(ctx, RecentShowsWindow)
	if err != nil {
		return nil, err
	}
	type pair struct{ user, space string }
	var pairs []pair
	last := map[pair]time.Time{}
	for _, sh := range shows {
		p := pair{sh.dbo.CreatedBy, sh.spaceID}
		if p.user == "" {
			continue
		}
		if _, ok := last[p]; !ok {
			if len(pairs) == MaxCreators {
				continue
			}
			pairs = append(pairs, p)
		}
		if sh.dbo.CreatedAt.After(last[p]) {
			last[p] = sh.dbo.CreatedAt
		}
	}
	ids := make([]string, len(pairs))
	for i, p := range pairs {
		ids[i] = p.user
	}
	people, err := s.users(ctx, uniq(ids))
	if err != nil {
		return nil, err
	}
	out := make([]Creator, 0, len(pairs))
	for _, p := range pairs {
		view, err := s.spaceView(ctx, p.space, p.user)
		if err != nil {
			return nil, fmt.Errorf("admin: creator %s in %s: %w", p.user, p.space, err)
		}
		user, ok := people[p.user]
		if !ok {
			user = UserFacts{UserID: p.user}
		}
		out = append(out, Creator{User: user, ShowsCreated: len(view.Shows), LastShowAt: last[p], SpaceView: view})
	}
	return out, nil
}

// ClaimRow is one claim of a voucher or code.
type ClaimRow struct {
	PayerUserID    string     `json:"payerUserID"`
	PayerEmail     string     `json:"payerEmail,omitempty"`
	Channel        ChannelRef `json:"channel"`
	SpaceID        string     `json:"spaceID"`
	Status         string     `json:"status"` // reserved | consumed | released
	Expired        bool       `json:"expired,omitempty"`
	AmountOffCents int64      `json:"amountOffCents"`
	PaidCents      int64      `json:"paidCents"`
	ReservedAt     time.Time  `json:"reservedAt"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	ConsumedAt     *time.Time `json:"consumedAt,omitempty"`
}

// CodeRow is section 4: a voucher or discount code with its claims.
type CodeRow struct {
	ID            string     `json:"id"`
	Kind          string     `json:"kind"` // voucher | code
	CreatorUserID string     `json:"creatorUserID"`
	CreatorEmail  string     `json:"creatorEmail,omitempty"`
	Source        string     `json:"source,omitempty"`
	Status        string     `json:"status"`
	Reserved      int        `json:"reserved"`
	Used          int        `json:"used"`
	CreatedAt     time.Time  `json:"createdAt"`
	Expires       time.Time  `json:"expires,omitzero"`
	Claims        []ClaimRow `json:"claims"`
}

// DiscountsView is section 4's answer.
type DiscountsView struct {
	Codes []CodeRow `json:"codes"`
	// Channels are the channels that used a discount, from the claims.
	Channels []ClaimRow `json:"channels"`
}

func (s *Service) claimRow(c *dbo4invitus.DiscountClaim, now time.Time) ClaimRow {
	return ClaimRow{
		PayerUserID: c.PayerUserID, Channel: ChannelRef{Platform: c.Channel.Platform, ChannelID: c.Channel.ChannelID},
		SpaceID: c.SpaceID, Status: c.Status, Expired: c.Status == dbo4invitus.DiscountClaimReserved && !c.ExpiresAt.After(now),
		AmountOffCents: c.AmountOffMinor, PaidCents: c.PaidMinor, ReservedAt: c.ReservedAt, ExpiresAt: c.ExpiresAt, ConsumedAt: c.ConsumedAt,
	}
}

// ListDiscounts is section 4: every voucher and code, newest first, with
// their claims (a voucher's one claim is on it; a code's are its D2c rows).
func (s *Service) ListDiscounts(ctx context.Context) (DiscountsView, error) {
	return s.listDiscounts(ctx, true)
}

// listDiscounts reads the codes and their claims; withEmails adds the
// people's emails (Problems needs none, so a Users failure can't break it).
func (s *Service) listDiscounts(ctx context.Context, withEmails bool) (DiscountsView, error) {
	out := DiscountsView{Codes: []CodeRow{}, Channels: []ClaimRow{}}
	if s.cfg.Discounts == nil {
		return out, ErrUnavailable
	}
	invites, err := s.cfg.Discounts.AdminListDiscounts(ctx, ProductID, DiscountsLimit)
	if err != nil {
		return out, err
	}
	now := s.cfg.Now()
	var ids []string
	for _, entry := range invites {
		inv := entry.Data
		row := CodeRow{
			ID: entry.ID, Kind: dbo4invitus.DiscountKindCode, CreatorUserID: inv.FromUserID, Status: string(inv.Status),
			Reserved: inv.ReservedCount, Used: inv.AcceptedCount, CreatedAt: inv.CreatedAt, Expires: inv.Expires, Claims: []ClaimRow{},
		}
		if inv.TargetType == dbo4invitus.TargetTypeAMAStageVoucher {
			// A voucher's one claim is on it; its counts are that claim's.
			row.Kind, row.Reserved, row.Used = dbo4invitus.DiscountKindVoucher, 0, 0
			if c := inv.DiscountClaim; c != nil {
				claim := s.claimRow(c, now)
				row.Claims = append(row.Claims, claim)
				switch {
				case c.Status == dbo4invitus.DiscountClaimConsumed:
					row.Used = 1
				case c.Status == dbo4invitus.DiscountClaimReserved && !claim.Expired:
					row.Reserved = 1
				}
			}
		} else {
			if len(inv.TargetIDs) > 1 {
				row.Source = inv.TargetIDs[1]
			}
			claims, err := s.cfg.Discounts.AdminCodeClaims(ctx, entry.ID, ClaimsPerCode)
			if err != nil {
				return out, err
			}
			for i := range claims {
				row.Claims = append(row.Claims, s.claimRow(&claims[i].DiscountClaim, now))
			}
		}
		ids = append(ids, row.CreatorUserID)
		for _, c := range row.Claims {
			ids = append(ids, c.PayerUserID)
		}
		out.Codes = append(out.Codes, row)
	}
	people := map[string]UserFacts{}
	if withEmails {
		var err error
		if people, err = s.users(ctx, uniq(ids)); err != nil {
			return out, err
		}
	}
	for i := range out.Codes {
		code := &out.Codes[i]
		code.CreatorEmail = people[code.CreatorUserID].Email
		for j := range code.Claims {
			c := &code.Claims[j]
			c.PayerEmail = people[c.PayerUserID].Email
			if c.Status != dbo4invitus.DiscountClaimReleased && c.Channel.valid() {
				out.Channels = append(out.Channels, *c)
			}
		}
	}
	return out, nil
}

// DisableDiscount revokes an abused voucher or code (section 4).
func (s *Service) DisableDiscount(ctx context.Context, id string) error {
	if s.cfg.Discounts == nil {
		return ErrUnavailable
	}
	if id == "" {
		return fmt.Errorf("%w: id", ErrBadRequest)
	}
	//firestore:path ext/invitus/invites/{id} -- Invitus voucher/code invite (founder-approved storage r3 D1/D2; definition: sneat-co/sneat-datatug#28)
	_, err := s.cfg.Discounts.AdminRevokeDiscount(ctx, ProductID, id)
	return err
}

// Problem is section 5: something that needs the admin's attention.
type Problem struct {
	Kind    string    `json:"kind"` // stuck_checkout | stream_failed | vertical_failed | discount_hold_expired
	SpaceID string    `json:"spaceID,omitempty"`
	ShowID  string    `json:"showID,omitempty"`
	Code    string    `json:"code,omitempty"` // the show's code or the discount's ID
	Detail  string    `json:"detail"`
	At      time.Time `json:"at"`
}

// StuckCheckoutAfter is how long after a show's creation a checkout still
// open counts as stuck: a hosted session lives 30 minutes.
const StuckCheckoutAfter = time.Hour

// Problems is section 5, derived on read: open checkouts of shows older than
// StuckCheckoutAfter, failed streams among the newest shows, and discount
// holds past their expiry that were never released.
func (s *Service) Problems(ctx context.Context) ([]Problem, error) {
	shows, err := s.recentShows(ctx, RecentShowsWindow)
	if err != nil {
		return nil, err
	}
	now := s.cfg.Now()
	out := []Problem{}
	for _, sh := range shows {
		d := sh.dbo
		p := Problem{SpaceID: sh.spaceID, ShowID: sh.showID, Code: d.Code, At: d.CreatedAt}
		if d.Charge != nil && d.Charge.State == "checkout" && now.Sub(d.CreatedAt) > StuckCheckoutAfter {
			p.Kind, p.Detail = "stuck_checkout", "checkout "+d.Charge.ID+" still open"
			out = append(out, p)
		}
		if st := d.Stream; st != nil {
			if st.LastError != "" {
				p.Kind, p.Detail = "stream_failed", st.LastError
				out = append(out, p)
			}
			if st.VerticalStatus == dbo4amastage.VerticalStatusFailed {
				p.Kind, p.Detail = "vertical_failed", "the portrait stream stopped"
				if st.VerticalFailedAt != nil {
					p.At = *st.VerticalFailedAt
				}
				out = append(out, p)
			}
		}
	}
	if s.cfg.Discounts != nil {
		discounts, err := s.listDiscounts(ctx, false)
		if err != nil {
			return nil, err
		}
		for _, code := range discounts.Codes {
			for _, c := range code.Claims {
				if c.Expired {
					out = append(out, Problem{
						Kind: "discount_hold_expired", SpaceID: c.SpaceID, Code: code.ID, At: c.ExpiresAt,
						Detail: "a " + code.Kind + " hold of " + c.PayerUserID + " expired without release",
					})
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Problem) int { return b.At.Compare(a.At) })
	return out, nil
}

// LookupUser is one person found by a lookup.
type LookupUser struct {
	User            UserFacts   `json:"user"`
	Spaces          []SpaceView `json:"spaces"`
	DiscountClaim   *ClaimRow   `json:"discountClaim,omitempty"`
	DiscountCode    string      `json:"discountCode,omitempty"`
	FirstPurchaseAt *time.Time  `json:"firstPurchaseAt,omitempty"`
}

// Lookup is section 6's answer.
type Lookup struct {
	Channel *ChannelFacts `json:"channel,omitempty"`
	Users   []LookupUser  `json:"users"`
}

// MaxLookupSpaces bounds the Spaces read per person.
const MaxLookupSpaces = 10

func (s *Service) lookupUser(ctx context.Context, user UserFacts) (LookupUser, error) {
	out := LookupUser{User: user, Spaces: []SpaceView{}}
	spaces := uniq(user.SpaceIDs)
	if len(spaces) > MaxLookupSpaces {
		spaces = spaces[:MaxLookupSpaces]
	}
	for _, spaceID := range spaces {
		view, err := s.spaceView(ctx, spaceID, "")
		if err != nil {
			return out, err
		}
		out.Spaces = append(out.Spaces, view)
	}
	if s.cfg.Discounts != nil {
		rec, err := s.cfg.Discounts.AdminUserDiscount(ctx, ProductID, user.UserID)
		if err != nil {
			return out, err
		}
		out.FirstPurchaseAt = rec.FirstPurchaseAt
		if c := rec.DiscountClaim; c != nil {
			row := s.claimRow(c, s.cfg.Now())
			out.DiscountClaim, out.DiscountCode = &row, c.CodeID
		}
	}
	return out, nil
}

// LookupEmail is section 6 by email.
func (s *Service) LookupEmail(ctx context.Context, email string) (Lookup, error) {
	out := Lookup{Users: []LookupUser{}}
	if s.cfg.Users == nil {
		return out, ErrUnavailable
	}
	email, err := NormalizeEmail(email)
	if err != nil {
		return out, err
	}
	uid, found, err := s.cfg.Users.FindUserByEmail(ctx, email)
	if err != nil || !found {
		return out, err
	}
	if err = s.appendUsers(ctx, &out, []string{uid}); err != nil {
		return out, err
	}
	return out, nil
}

// LookupChannel is section 6 by channel: the channel and its owners.
func (s *Service) LookupChannel(ctx context.Context, ref ChannelRef) (Lookup, error) {
	out := Lookup{Users: []LookupUser{}}
	if s.cfg.Channels == nil {
		return out, ErrUnavailable
	}
	if !ref.valid() {
		return out, fmt.Errorf("%w: platform and channelID", ErrBadRequest)
	}
	found, err := s.channels(ctx, []ChannelRef{ref})
	if err != nil {
		return out, err
	}
	facts, ok := found[ref]
	if !ok {
		return out, nil
	}
	out.Channel = &facts
	return out, s.appendUsers(ctx, &out, facts.OwnerUserIDs)
}

func (s *Service) appendUsers(ctx context.Context, out *Lookup, ids []string) error {
	people, err := s.users(ctx, uniq(ids))
	if err != nil {
		return err
	}
	for _, id := range uniq(ids) {
		user, ok := people[id]
		if !ok {
			user = UserFacts{UserID: id}
		}
		u, err := s.lookupUser(ctx, user)
		if err != nil {
			return err
		}
		out.Users = append(out.Users, u)
	}
	return nil
}

// GetSwitches is section 7.
func (s *Service) GetSwitches() Switches {
	sw := s.cfg.Switches
	if sw.LiveVideoSpaceIDs == nil {
		sw.LiveVideoSpaceIDs = []string{}
	}
	if sw.UnpaidVideoSpaceIDs == nil {
		sw.UnpaidVideoSpaceIDs = []string{}
	}
	return sw
}
