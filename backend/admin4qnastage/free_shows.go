package admin4qnastage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// FreeShowsAdmin is Invitus's admin surface of free-show codes
// (discount4invitus.Service).
type FreeShowsAdmin interface {
	CreateFreeShows(ctx context.Context, productID, adminUserID string, target dbo4invitus.FreeShowsTarget, units int, band string, remote func() dbmodels.RemoteClientInfo) (facade4invitus.InviteEntry, error)
	AdminListFreeShows(ctx context.Context, productID string, limit int) ([]facade4invitus.InviteEntry, error)
	AdminRevokeFreeShows(ctx context.Context, productID, id string) error
}

// CreateFreeShowsRequest is section 2's form: an email, or a YouTube or
// Twitch channel ID; 1 to 5 shows (default 1); the audience band "0".."5".
type CreateFreeShowsRequest struct {
	Email     string `json:"email,omitempty"`
	Platform  string `json:"platform,omitempty"`
	ChannelID string `json:"channelID,omitempty"`
	Units     int    `json:"units"`
	Band      string `json:"band"`
}

// FreeShowsCode is one code as the admin lists it.
type FreeShowsCode struct {
	ID         string     `json:"id"`
	TargetKind string     `json:"targetKind"` // email | youtube | twitch
	Target     string     `json:"target"`     // the email or the channel ID
	Units      int        `json:"units"`
	Band       string     `json:"band"`
	Status     string     `json:"status"` // pending | accepted | revoked | expired
	CreatedAt  time.Time  `json:"createdAt"`
	Expires    time.Time  `json:"expires"`
	ClaimedBy  string     `json:"claimedBy,omitempty"`
	ClaimEmail string     `json:"claimEmail,omitempty"`
	ClaimedAt  *time.Time `json:"claimedAt,omitempty"`
}

// MaxFreeShowsCodes bounds the list.
const MaxFreeShowsCodes = 100

func (s *Service) freeShowsCode(entry facade4invitus.InviteEntry) FreeShowsCode {
	inv := entry.Data
	code := FreeShowsCode{ID: entry.ID, Units: inv.GrantUnits, Band: inv.GrantBand, Status: string(inv.Status), CreatedAt: inv.CreatedAt, Expires: inv.Expires}
	if len(inv.TargetIDs) > 1 {
		if t, ok := dbo4invitus.ParseFreeShowsTarget(inv.TargetIDs[1]); ok {
			code.TargetKind, code.Target = t.Kind, t.Email+t.ChannelID
		}
	}
	if code.Status == string(dbo4invitus.InviteStatusPending) && !s.cfg.Now().Before(inv.Expires) {
		code.Status = "expired"
	}
	if len(inv.AcceptedByUserIDs) > 0 {
		at := inv.Claimed
		code.ClaimedBy, code.ClaimedAt = inv.AcceptedByUserIDs[0], &at
	}
	return code
}

// CreateFreeShows creates a code by adminUserID (section 2).
func (s *Service) CreateFreeShows(ctx context.Context, adminUserID string, req CreateFreeShowsRequest, remote func() dbmodels.RemoteClientInfo) (FreeShowsCode, error) {
	if s.cfg.FreeShows == nil {
		return FreeShowsCode{}, ErrUnavailable
	}
	if req.Units == 0 {
		req.Units = 1
	}
	req.ChannelID = strings.TrimSpace(req.ChannelID)
	var target dbo4invitus.FreeShowsTarget
	switch {
	case req.Email != "" && req.ChannelID == "" && req.Platform == "":
		email, err := NormalizeEmail(req.Email)
		if err != nil {
			return FreeShowsCode{}, err
		}
		target = dbo4invitus.FreeShowsTarget{Kind: dbo4invitus.FreeShowsTargetEmail, Email: email}
	case req.Email == "" && (req.Platform == dbo4invitus.FreeShowsTargetYouTube || req.Platform == dbo4invitus.FreeShowsTargetTwitch):
		target = dbo4invitus.FreeShowsTarget{Kind: req.Platform, ChannelID: req.ChannelID}
	default:
		return FreeShowsCode{}, fmt.Errorf("%w: an email or a YouTube/Twitch channel", ErrBadRequest)
	}
	if _, ok := dbo4invitus.ParseFreeShowsTarget(target.String()); !ok || req.Units < 1 || req.Units > dbo4invitus.MaxGrantUnits || !dbo4invitus.IsGrantBand(req.Band) {
		return FreeShowsCode{}, fmt.Errorf("%w: 1 to 5 shows at a band 0 to 5 for a valid target", ErrBadRequest)
	}
	//firestore:path ext/invitus/invites/{id} -- Invitus free-show code invite (founder-approved storage F1, 2026-11-20; collection definition: sneat-co/sneat-datatug#28)
	entry, err := s.cfg.FreeShows.CreateFreeShows(ctx, ProductID, adminUserID, target, req.Units, req.Band, remote)
	if err != nil {
		return FreeShowsCode{}, err
	}
	return s.freeShowsCode(entry), nil
}

// ListFreeShows lists the newest codes with their claim status and the
// claimant's email.
func (s *Service) ListFreeShows(ctx context.Context) ([]FreeShowsCode, error) {
	if s.cfg.FreeShows == nil {
		return nil, ErrUnavailable
	}
	entries, err := s.cfg.FreeShows.AdminListFreeShows(ctx, ProductID, MaxFreeShowsCodes)
	if err != nil {
		return nil, err
	}
	out := make([]FreeShowsCode, 0, len(entries))
	var ids []string
	for _, e := range entries {
		code := s.freeShowsCode(e)
		ids = append(ids, code.ClaimedBy)
		out = append(out, code)
	}
	people, err := s.users(ctx, uniq(ids))
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].ClaimEmail = people[out[i].ClaimedBy].Email
	}
	return out, nil
}

// RevokeFreeShows revokes an unclaimed code.
func (s *Service) RevokeFreeShows(ctx context.Context, id string) error {
	if s.cfg.FreeShows == nil {
		return ErrUnavailable
	}
	if id == "" {
		return fmt.Errorf("%w: id", ErrBadRequest)
	}
	return s.cfg.FreeShows.AdminRevokeFreeShows(ctx, ProductID, id)
}
