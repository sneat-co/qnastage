// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/meetingus/backend/line4meetingus"
	"github.com/sneat-co/meetingus/backend/provider4meetingus"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// The featured-speaker lower third (studio-show-design A16, AP-3): the
// Studio's host or co-host features one on-air-capable person (a host, guest
// or speaker) and the live stream shows their agreed caption as the banner
// title (the provider's baseline banner); or hides it. Free text is not part
// of A16, so the title always comes from the agreed caption and there is no
// subtitle. Not stored: a restarted host resumes without it. The banner
// reaches the stream through the StreamCoordinator of the one host instance
// that runs the stream (in-process state; see the backend README).

// MaxBannerTitle bounds the banner title, in grapheme clusters: Meetingus's
// MaxStreamBannerTitleLen (an agreed caption always fits).
const MaxBannerTitle = provider4meetingus.MaxStreamBannerTitleLen

// StreamBanner is the lower third: Visible false hides it. Subtitle is the
// provider's second line; AskStage leaves it empty (A16 has none).
type StreamBanner struct {
	Title    string
	Subtitle string
	Visible  bool
}

// StreamBannerSetter is an optional ShowStreamer capability (the host:
// meetingus StreamLayout.Banner on the running stream's update). The host
// must assert it at compile time (var _ StreamBannerSetter = ...).
type StreamBannerSetter interface {
	SetStreamBanner(ctx context.Context, show dal4askstage.ShowRef, b StreamBanner) error
}

// StreamBannerRequest addresses a show by code: Visible with the UserID of
// the person to feature, or not Visible to hide the banner.
type StreamBannerRequest struct {
	Code    string
	UserID  string
	Visible bool
}

// SetStreamBannerByCode shows the featured person's agreed caption as the
// lower third on a live streaming show, or hides it, for its host or
// co-host. The caller is authorized before the request is checked. The
// person must be on-air capable and have an agreed caption (else
// ErrInvalidState).
func (f *Facade) SetStreamBannerByCode(ctx context.Context, caller Caller, req StreamBannerRequest) error {
	if err := signedIn(caller); err != nil {
		return err
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return err
	}
	if level, err := f.staffLevelOf(ctx, show, caller); err != nil {
		return err
	} else if level < levelHost {
		return ErrForbidden
	}
	b := StreamBanner{Visible: req.Visible}
	if req.Visible {
		if b.Title, err = f.featuredTitle(ctx, show, req.UserID); err != nil {
			return err
		}
	} else if req.UserID != "" {
		return fmt.Errorf("%w: hiding the banner names nobody", ErrBadRequest)
	}
	s, err := f.readShowOnly(ctx, show)
	if err != nil {
		return err
	}
	if s.State != dbo4askstage.ShowStateLive || s.LevelKind() != dbo4askstage.LevelVideo || s.StreamMode() != dbo4askstage.StreamModeRTMP {
		return ErrInvalidState
	}
	setter, ok := f.streamer.(StreamBannerSetter)
	if !ok {
		return ErrRoomUnavailable
	}
	if err := setter.SetStreamBanner(ctx, show, b); err != nil {
		return ErrStreamFailed // provider text never leaves
	}
	return nil
}

// featuredTitle is the banner title for userID: their agreed caption.
func (f *Facade) featuredTitle(ctx context.Context, show dal4askstage.ShowRef, userID string) (string, error) {
	if !callInID.MatchString(userID) {
		return "", fmt.Errorf("%w: userID is not valid", ErrBadRequest)
	}
	if f.captions == nil {
		return "", ErrCaptionsUnavailable
	}
	onAir, err := f.onAirCapable(ctx, show, userID)
	if err != nil {
		return "", err
	}
	if !onAir {
		return "", fmt.Errorf("%w: only a host, guest or speaker is featured", ErrInvalidState)
	}
	c, err := f.captions.Get(ctx, show, userID)
	if err != nil {
		return "", captionPortError(err)
	}
	if c.State != CaptionAgreed || !line4meetingus.Valid(c.Agreed, MaxBannerTitle) {
		return "", fmt.Errorf("%w: the person has no agreed caption", ErrInvalidState)
	}
	return c.Agreed, nil
}

// readShowOnly reads the show record in a read-only transaction.
func (f *Facade) readShowOnly(ctx context.Context, show dal4askstage.ShowRef) (*dbo4askstage.ShowDbo, error) {
	s := new(dbo4askstage.ShowDbo)
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		*s = dbo4askstage.ShowDbo{}
		return mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound)
	})
	return s, err
}
