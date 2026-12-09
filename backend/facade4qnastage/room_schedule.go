// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	clock "github.com/sneat-co/qnastage/backend/showclock4qnastage"
	"slices"
	"time"
)

var ErrInvalidRoomSchedule = errors.New("qnastage: invalid room schedule")

// RoomCalendarEntry is the owning Calendar projection, including its validated
// descriptive contact roster. A roster never substitutes for entry authority.
type RoomCalendarEntry struct {
	Planned    time.Time
	Canceled   bool
	ContactIDs []string
}
type RoomCalendarReader interface {
	ReadRoomCalendar(context.Context, dal.ReadSession, dal4qnastage.ShowRef) (*RoomCalendarEntry, error)
}
type RoomSchedule struct {
	OccurrenceRevision        string
	OpensAt, StartsAt, EndsAt time.Time
	ContactIDs                []string
	Cancelled                 bool
	// MaxConnections is the room's connection cap for Meetingus's
	// Schedule.MaxConnections: 6 for a demo (L36), 0 for the default.
	MaxConnections int
}

// ReadRoomSchedule reads only through tx. Room windows are not Go-live policy:
// notably this does not call ShowClock.Validate/CanGoLive or impose a late-start
// cutoff. Start's owning room retime remains required for an already-open room.
func ReadRoomSchedule(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, calendar RoomCalendarReader) (RoomSchedule, error) {
	zero := RoomSchedule{}
	if err := validateShow(show); err != nil {
		return zero, err
	}
	if tx == nil || calendar == nil {
		return zero, ErrCalendarUnavailable
	}
	s := new(dbo4qnastage.ShowDbo)
	r := record.NewRecordWithData(dal4qnastage.NewShowKey(show), s)
	if err := tx.GetMulti(ctx, []record.Record{r}); err != nil {
		return zero, err
	}
	if !r.Exists() || s.LevelKind() != dbo4qnastage.LevelVideo {
		return zero, ErrShowNotFound
	}
	switch s.State {
	case dbo4qnastage.ShowStateScheduled, dbo4qnastage.ShowStateLive, dbo4qnastage.ShowStateEnded, dbo4qnastage.ShowStateCancelled:
	default:
		return zero, ErrInvalidState
	}
	entry, err := calendar.ReadRoomCalendar(ctx, tx, show)
	if err != nil {
		return zero, err
	}
	if entry == nil || entry.Planned.IsZero() || entry.Planned.Nanosecond() != 0 {
		return zero, ErrInvalidRoomSchedule
	}
	planned := entry.Planned.UTC()
	offerVersion := showOfferVersion(ctx, tx, show, s)
	lim := clock.LimitsForOffer(offerVersion, s.IsDemo())
	maxConn := demoRoomCap(s)
	if !s.IsDemo() {
		if cap := MaxDailyParticipantsForOffer(offerVersion, false); cap > 0 {
			maxConn = cap
		}
	}
	out := RoomSchedule{MaxConnections: maxConn, OpensAt: planned.Add(-lim.RoomOpensBefore), StartsAt: planned, EndsAt: planned.Add(lim.NotLiveCloseAfter), ContactIDs: slices.Clone(entry.ContactIDs), Cancelled: entry.Canceled || s.State == dbo4qnastage.ShowStateCancelled || s.State == dbo4qnastage.ShowStateEnded}
	if s.LiveAt != nil {
		if s.State == dbo4qnastage.ShowStateScheduled || s.LiveAt.IsZero() || s.LiveAt.Nanosecond() != 0 || s.LiveAt.Before(out.OpensAt) || s.Extensions < 0 || s.Extensions > lim.MaxExtensions || s.GrantedMinutes != int((lim.IncludedLimit+time.Duration(s.Extensions)*lim.ExtensionStep)/time.Minute) {
			return zero, ErrInvalidRoomSchedule
		}
		out.EndsAt = s.LiveAt.UTC().Add(time.Duration(s.GrantedMinutes)*time.Minute + lim.WrapUp)
	} else if s.State == dbo4qnastage.ShowStateLive || s.Extensions != 0 || s.GrantedMinutes != 0 {
		return zero, ErrInvalidRoomSchedule
	}
	// Calendar moves/cancellation change occurrence identity; starting, extending,
	// roster changes and unrelated document updates do not restart an occurrence.
	id := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%t", show.SpaceID, show.ShowID, planned.Unix(), out.Cancelled)))
	out.OccurrenceRevision = fmt.Sprintf("%x", id)
	return out, nil
}

func demoRoomCap(s *dbo4qnastage.ShowDbo) int {
	if s.IsDemo() {
		return DemoMaxRoomConnections
	}
	return 0
}
