// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// The featured-speaker lower third (studio-show-design A16, AP-3): the
// Studio shows a banner with a title and a subtitle on the live stream (the
// provider's baseline banner, two native lines), for an on-air participant
// (title = the name part of their agreed caption, subtitle = its note) or
// free text, and hides it. Not stored: a restarted host resumes without it.

// MaxBannerRunes bounds each banner line.
const MaxBannerRunes = 64

// StreamBanner is the lower third: Visible false hides it.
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

// StreamBannerRequest addresses a show by code.
type StreamBannerRequest struct {
	Code string
	StreamBanner
}

func bannerLine(s string, required bool) (string, error) {
	s = strings.TrimSpace(s)
	if (required && s == "") || utf8.RuneCountInString(s) > MaxBannerRunes || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("%w: a banner line is one line of at most %d characters", ErrBadRequest, MaxBannerRunes)
	}
	return s, nil
}

// SetStreamBannerByCode shows or hides the lower third on a live streaming
// show, for its host or co-host.
func (f *Facade) SetStreamBannerByCode(ctx context.Context, caller Caller, req StreamBannerRequest) error {
	b := StreamBanner{Visible: req.Visible}
	if req.Visible {
		var err error
		if b.Title, err = bannerLine(req.Title, true); err != nil {
			return err
		}
		if b.Subtitle, err = bannerLine(req.Subtitle, false); err != nil {
			return err
		}
	}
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

// readShowOnly reads the show record in a read-only transaction.
func (f *Facade) readShowOnly(ctx context.Context, show dal4askstage.ShowRef) (*dbo4askstage.ShowDbo, error) {
	s := new(dbo4askstage.ShowDbo)
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		*s = dbo4askstage.ShowDbo{}
		return mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound)
	})
	return s, err
}
