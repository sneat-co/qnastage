// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	clock "github.com/sneat-co/amastage/backend/showclock4amastage"
	"slices"
	"time"
)

var ErrInvalidRoomSchedule = errors.New("amastage: invalid room schedule")

// RoomCalendarEntry is the owning Calendar projection, including its validated
// descriptive contact roster. A roster never substitutes for entry authority.
type RoomCalendarEntry struct {
	Planned    time.Time
	Canceled   bool
	ContactIDs []string
}
type RoomCalendarReader interface {
	ReadRoomCalendar(context.Context, dal.ReadSession, dal4amastage.ShowRef) (*RoomCalendarEntry, error)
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
func ReadRoomSchedule(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, calendar RoomCalendarReader) (RoomSchedule, error) {
	zero := RoomSchedule{}
	if err := validateShow(show); err != nil {
		return zero, err
	}
	if tx == nil || calendar == nil {
		return zero, ErrCalendarUnavailable
	}
	s := new(dbo4amastage.ShowDbo)
	r := record.NewRecordWithData(dal4amastage.NewShowKey(show), s)
	if err := tx.GetMulti(ctx, []record.Record{r}); err != nil {
		return zero, err
	}
	if !r.Exists() || s.LevelKind() != dbo4amastage.LevelVideo {
		return zero, ErrShowNotFound
	}
	switch s.State {
	case dbo4amastage.ShowStateScheduled, dbo4amastage.ShowStateLive, dbo4amastage.ShowStateEnded, dbo4amastage.ShowStateCancelled:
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
	lim := clock.LimitsFor(s.IsDemo())
	out := RoomSchedule{MaxConnections: demoRoomCap(s), OpensAt: planned.Add(-lim.RoomOpensBefore), StartsAt: planned, EndsAt: planned.Add(lim.NotLiveCloseAfter), ContactIDs: slices.Clone(entry.ContactIDs), Cancelled: entry.Canceled || s.State == dbo4amastage.ShowStateCancelled || s.State == dbo4amastage.ShowStateEnded}
	if s.LiveAt != nil {
		if s.State == dbo4amastage.ShowStateScheduled || s.LiveAt.IsZero() || s.LiveAt.Nanosecond() != 0 || s.LiveAt.Before(out.OpensAt) || s.Extensions < 0 || s.Extensions > lim.MaxExtensions || s.GrantedMinutes != int((lim.IncludedLimit+time.Duration(s.Extensions)*lim.ExtensionStep)/time.Minute) {
			return zero, ErrInvalidRoomSchedule
		}
		out.EndsAt = s.LiveAt.UTC().Add(time.Duration(s.GrantedMinutes)*time.Minute + lim.WrapUp)
	} else if s.State == dbo4amastage.ShowStateLive || s.Extensions != 0 || s.GrantedMinutes != 0 {
		return zero, ErrInvalidRoomSchedule
	}
	// Calendar moves/cancellation change occurrence identity; starting, extending,
	// roster changes and unrelated document updates do not restart an occurrence.
	id := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%t", show.SpaceID, show.ShowID, planned.Unix(), out.Cancelled)))
	out.OccurrenceRevision = fmt.Sprintf("%x", id)
	return out, nil
}

func demoRoomCap(s *dbo4amastage.ShowDbo) int {
	if s.IsDemo() {
		return DemoMaxRoomConnections
	}
	return 0
}
