package dbo4askstage

import (
	"errors"
	"regexp"
	"time"
)

// FreeShowGrantDbo is spaces/{space}/ext/askstage/freeShowGrants/{codeID}
// (storage F2, approved 2026-11-20; the band added by the founder's ruling
// "Admin picks the band"): the free shows one platform-admin code granted
// the Space. It is not a purchase: no money, no invoice, no Paymentus order.
// Publishing draws on it the way it draws on a pack; only the claimant's
// shows do, at most Band, and, for a channel code, only shows on that channel.
type FreeShowGrantDbo struct {
	CodeID          string         `json:"codeID" firestore:"codeID"`
	GrantedByUserID string         `json:"grantedByUserID" firestore:"grantedByUserID"`
	ClaimantUserID  string         `json:"claimantUserID" firestore:"claimantUserID"`
	Target          FreeShowTarget `json:"target" firestore:"target"`
	Units           int            `json:"units" firestore:"units"`
	Band            string         `json:"band" firestore:"band"`
	Uses            []PurchaseUse  `json:"uses" firestore:"uses"`
	Revision        int64          `json:"revision" firestore:"revision"`
	ClaimedAt       time.Time      `json:"claimedAt" firestore:"claimedAt"`
	PeriodEnd       time.Time      `json:"periodEnd" firestore:"periodEnd"`
	Closed          bool           `json:"closed,omitempty" firestore:"closed,omitempty"`
}

// FreeShowTarget is whom a free-show code was for.
type FreeShowTarget struct {
	Kind      string `json:"kind" firestore:"kind"` // "email" | "youtube" | "twitch"
	Email     string `json:"email,omitempty" firestore:"email,omitempty"`
	Platform  string `json:"platform,omitempty" firestore:"platform,omitempty"`
	ChannelID string `json:"channelID,omitempty" firestore:"channelID,omitempty"`
}

// MaxFreeShowUnits bounds a grant's shows.
const MaxFreeShowUnits = 5

// FreeShowGrantPeriod is how long after the claim a grant's shows may be
// scheduled (founder ruling on the proposal: 12 months).
const FreeShowGrantPeriod = 365 * 24 * time.Hour

// freeShowCodePattern is a free-show code's ID (Invitus IsFreeShowsID).
var freeShowCodePattern = regexp.MustCompile(`^[A-Z2-9]{10}$`)

var errBadFreeShowGrant = errors.New("dbo4askstage: invalid free-show grant")

// Validate checks the grant's own invariants.
func (g *FreeShowGrantDbo) Validate() error {
	channel := g.Target.Kind == "youtube" || g.Target.Kind == "twitch"
	switch {
	case !freeShowCodePattern.MatchString(g.CodeID) || g.GrantedByUserID == "" || g.ClaimantUserID == "",
		g.Units < 1 || g.Units > MaxFreeShowUnits || len(g.Uses) > g.Units,
		len(g.Band) != 1 || g.Band[0] < '0' || g.Band[0] > '5',
		g.Revision < 1 || g.ClaimedAt.IsZero() || !g.PeriodEnd.After(g.ClaimedAt),
		g.Target.Kind == "email" && (g.Target.Email == "" || g.Target.ChannelID != "" || g.Target.Platform != ""),
		channel && (g.Target.ChannelID == "" || g.Target.Platform != g.Target.Kind || g.Target.Email != ""),
		g.Target.Kind != "email" && !channel:
		return errBadFreeShowGrant
	}
	seen := make(map[string]bool, len(g.Uses))
	for _, u := range g.Uses {
		if u.ShowID == "" || seen[u.ShowID] {
			return errBadFreeShowGrant
		}
		seen[u.ShowID] = true
	}
	return nil
}
