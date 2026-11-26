// Package admin4qnastage is the platform admin's view of QnAStage (/admin):
// recent creators, purchases, discounts, problems, a lookup and the host's
// switches. It only reads, except DisableDiscount, which revokes a code
// through Invitus. It never decides who the admin is: the HTTP layer
// (api4qnastage) asks the host's PlatformAdmin check on every request and
// calls this package only once it passes.
//
// Emails and channel facts are not QnAStage's: they come through the Users
// and Channels ports, which the host binds (users/{uid}, the videostreaming
// channel records). Discount facts come through Invitus.
package admin4qnastage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
)

// ProductID is QnAStage's Invitus product.
const ProductID = dbo4invitus.QnAStageProductID

// ErrBadRequest refuses a malformed admin request.
var ErrBadRequest = errors.New("admin4qnastage: bad request")

// ErrUnavailable answers a section whose port the host did not bind.
var ErrUnavailable = errors.New("admin4qnastage: not available on this host")

// UserFacts is what the admin page shows of a person. SpaceIDs are the
// Spaces the person belongs to (users/{uid}.spaces).
type UserFacts struct {
	UserID        string   `json:"userID"`
	Email         string   `json:"email,omitempty"`
	EmailVerified bool     `json:"emailVerified"`
	Name          string   `json:"name,omitempty"`
	SpaceIDs      []string `json:"spaceIDs,omitempty"`
}

// Users reads people. ReadUsers answers the people it found; a missing one
// is absent from the map, never an error.
type Users interface {
	ReadUsers(ctx context.Context, userIDs []string) (map[string]UserFacts, error)
	FindUserByEmail(ctx context.Context, email string) (userID string, found bool, err error)
}

// ChannelRef is a videostreaming channel: the platform and its immutable ID.
type ChannelRef struct {
	Platform  string `json:"platform"`
	ChannelID string `json:"channelID"`
}

func (r ChannelRef) valid() bool { return r.Platform != "" && r.ChannelID != "" }

// ChannelFacts is a videostreaming channel record as the admin sees it.
type ChannelFacts struct {
	ChannelRef
	Title        string   `json:"title,omitempty"`
	Handle       string   `json:"handle,omitempty"`
	Verified     bool     `json:"verified"`
	OwnerUserIDs []string `json:"ownerUserIDs,omitempty"`
	SpaceIDs     []string `json:"spaceIDs,omitempty"`
	// DiscountCode is the code of the first-purchase discount the channel
	// used (D4 firstDiscounts.qnastage), empty when none.
	DiscountCode   string `json:"discountCode,omitempty"`
	DiscountStatus string `json:"discountStatus,omitempty"`
}

// Channels reads channel records; a missing one is absent from the map.
type Channels interface {
	ReadChannels(ctx context.Context, refs []ChannelRef) (map[ChannelRef]ChannelFacts, error)
}

// Discounts is Invitus's admin surface (discount4invitus.Service).
type Discounts interface {
	AdminListDiscounts(ctx context.Context, productID string, limit int) ([]facade4invitus.InviteEntry, error)
	AdminCodeClaims(ctx context.Context, codeID string, limit int) ([]dbo4invitus.CodeClaim, error)
	AdminRevokeDiscount(ctx context.Context, productID, inviteID string) (facade4invitus.InviteEntry, error)
	AdminUserDiscount(ctx context.Context, productID, userID string) (referral4invitus.Record, error)
}

// Switches are the host's read-only settings (section 7). The host fills
// them from its environment at start-up; nothing here changes them.
type Switches struct {
	// LiveVideo is whether live video is composed at all.
	LiveVideo bool `json:"liveVideo"`
	// LiveVideoAllSpaces, LiveVideoSpaceIDs: where live video is allowed.
	LiveVideoAllSpaces bool     `json:"liveVideoAllSpaces"`
	LiveVideoSpaceIDs  []string `json:"liveVideoSpaceIDs"`
	// UnpaidVideoSpaceIDs may go live without payment (founder test Spaces).
	UnpaidVideoSpaceIDs []string `json:"unpaidVideoSpaceIDs"`
	// LivePayments is whether QNASTAGE_LIVE_PACK_CONFIG is set (live packs).
	LivePayments bool `json:"livePayments"`
	// PackMode and SingleShowMode are each rail's money mode, "test" or
	// "live" ("" when the rail is off).
	PackMode       string `json:"packMode"`
	SingleShowMode string `json:"singleShowMode"`
	// CheckoutAdmissionStopped is QNASTAGE_CHECKOUT_ADMISSION_STOPPED.
	CheckoutAdmissionStopped bool `json:"checkoutAdmissionStopped"`
	// Discounts is whether first-purchase discounts are on.
	Discounts bool `json:"discounts"`
	// PrivatePackOffers permits applying an account-specific price to a one-time pack.
	PrivatePackOffers bool `json:"privatePackOffers,omitempty"`
}

// Config is the host's binding of the admin view.
type Config struct {
	Users             Users
	Channels          Channels
	Discounts         Discounts
	FreeShows         FreeShowsAdmin
	PrivatePackOffers PrivatePackOffers
	Switches          Switches
	Now               func() time.Time
}

// Service answers the admin page's reads over one database.
type Service struct {
	db  dal.DB
	cfg Config
}

// NewService builds the service; a nil Now is time.Now.
func NewService(db dal.DB, cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Service{db: db, cfg: cfg}
}

// Limits of the admin reads.
const (
	RecentShowsWindow = 300 // shows scanned for creators and problems
	MaxCreators       = 50
	SpaceShowsLimit   = 50
	SpacePurchases    = 50
	RecentPurchases   = 100
	DiscountsLimit    = 100
	ClaimsPerCode     = 50
)

// users reads people when the port is bound; unbound, only IDs show.
func (s *Service) users(ctx context.Context, ids []string) (map[string]UserFacts, error) {
	if s.cfg.Users == nil || len(ids) == 0 {
		return map[string]UserFacts{}, nil
	}
	found, err := s.cfg.Users.ReadUsers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("admin: read users: %w", err)
	}
	return found, nil
}

// channels reads channel records when the port is bound.
func (s *Service) channels(ctx context.Context, refs []ChannelRef) (map[ChannelRef]ChannelFacts, error) {
	if s.cfg.Channels == nil || len(refs) == 0 {
		return map[ChannelRef]ChannelFacts{}, nil
	}
	found, err := s.cfg.Channels.ReadChannels(ctx, refs)
	if err != nil {
		return nil, fmt.Errorf("admin: read channels: %w", err)
	}
	return found, nil
}

// uniq keeps the first of each non-empty value, in order.
func uniq[T comparable](values []T) []T {
	var zero T
	seen := make(map[T]bool, len(values))
	out := make([]T, 0, len(values))
	for _, v := range values {
		if v == zero || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// NormalizeEmail lower-cases and trims an email; it must look like one.
func NormalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.IndexByte(email, '@')
	if at < 1 || at == len(email)-1 || strings.ContainsAny(email, " \t\r\n") || len(email) > 254 {
		return "", fmt.Errorf("%w: email", ErrBadRequest)
	}
	return email, nil
}
