// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

type roomCalendarFixture struct {
	entry *RoomCalendarEntry
	err   error
	tx    dal.ReadSession
}

func (c *roomCalendarFixture) ReadRoomCalendar(_ context.Context, tx dal.ReadSession, _ dal4amastage.ShowRef) (*RoomCalendarEntry, error) {
	c.tx = tx
	return c.entry, c.err
}

type scheduleReadFault struct {
	dal.ReadSession
	err error
}

func (s scheduleReadFault) GetMulti(context.Context, []record.Record) error { return s.err }
func TestRoomScheduleOwningTiming(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	ctx := t.Context()
	planned := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	s := &dbo4amastage.ShowDbo{State: dbo4amastage.ShowStateScheduled, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}}
	calendar := &roomCalendarFixture{entry: &RoomCalendarEntry{Planned: planned, ContactIDs: []string{"contact1"}}}
	putShow(t, db, testShow, s)
	first, e := ReadRoomSchedule(ctx, db, testShow, calendar)
	require.NoError(t, e)
	require.Same(t, db, calendar.tx)
	require.Equal(t, planned.Add(-30*time.Minute), first.OpensAt)
	require.Equal(t, planned.Add(time.Hour), first.EndsAt)
	first.ContactIDs[0] = "mutation"
	require.Equal(t, "contact1", calendar.entry.ContactIDs[0])
	live := planned.Add(10 * time.Minute)
	s.State = dbo4amastage.ShowStateLive
	s.LiveAt = &live
	s.GrantedMinutes = 120
	putShow(t, db, testShow, s)
	current, e := ReadRoomSchedule(ctx, db, testShow, calendar)
	require.NoError(t, e)
	require.Equal(t, first.OccurrenceRevision, current.OccurrenceRevision)
	require.Equal(t, live.Add(122*time.Minute), current.EndsAt)
	s.Extensions = 4
	s.GrantedMinutes = 240
	putShow(t, db, testShow, s)
	extended, e := ReadRoomSchedule(ctx, db, testShow, calendar)
	require.NoError(t, e)
	require.Equal(t, live.Add(242*time.Minute), extended.EndsAt)
	require.Equal(t, current.OccurrenceRevision, extended.OccurrenceRevision)
	calendar.entry.ContactIDs = []string{"contact2"}
	roster, e := ReadRoomSchedule(ctx, db, testShow, calendar)
	require.NoError(t, e)
	require.Equal(t, current.OccurrenceRevision, roster.OccurrenceRevision)
	calendar.entry.Planned = planned.Add(time.Minute)
	moved, e := ReadRoomSchedule(ctx, db, testShow, calendar)
	require.NoError(t, e)
	require.NotEqual(t, current.OccurrenceRevision, moved.OccurrenceRevision)
	calendar.entry.Canceled = true
	canceled, e := ReadRoomSchedule(ctx, db, testShow, calendar)
	require.NoError(t, e)
	require.True(t, canceled.Cancelled)
	require.NotEqual(t, moved.OccurrenceRevision, canceled.OccurrenceRevision)
	calendar.entry.Canceled = false
	s.State = dbo4amastage.ShowStateEnded
	putShow(t, db, testShow, s)
	ended, e := ReadRoomSchedule(ctx, db, testShow, calendar)
	require.NoError(t, e)
	require.True(t, ended.Cancelled)
	// This read does not invent the disputed planned+60 Go-live cutoff.
	live = planned.Add(2 * time.Hour)
	s.State = dbo4amastage.ShowStateLive
	s.LiveAt = &live
	putShow(t, db, testShow, s)
	late, e := ReadRoomSchedule(ctx, db, testShow, calendar)
	require.NoError(t, e)
	require.Equal(t, live.Add(242*time.Minute), late.EndsAt)
}
func TestRoomScheduleRefusalsAndReadErrors(t *testing.T) {
	for _, mode := range []string{"ref", "nilread", "nilcalendar", "readerror", "missing", "text", "planning", "calendarerror", "nilentry", "zeroplan", "subsecond", "missinglive", "extensions", "grant", "earlylive", "zerolive", "scheduledlive", "negativeext", "overext", "mismatch"} {
		t.Run(mode, func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			var tx dal.ReadSession = db
			show := testShow
			planned := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
			live := planned
			s := &dbo4amastage.ShowDbo{State: dbo4amastage.ShowStateScheduled, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}}
			cal := &roomCalendarFixture{entry: &RoomCalendarEntry{Planned: planned}}
			var reader RoomCalendarReader = cal
			switch mode {
			case "ref":
				show.ShowID = ""
			case "nilread":
				tx = nil
			case "nilcalendar":
				reader = nil
			case "readerror":
				tx = scheduleReadFault{db, record.ErrRecordNotFound}
			case "text":
				s.Level = nil
			case "planning":
				s.State = dbo4amastage.ShowStatePlanning
			case "calendarerror":
				cal.err = errors.New("calendar failed")
			case "nilentry":
				cal.entry = nil
			case "zeroplan":
				cal.entry.Planned = time.Time{}
			case "subsecond":
				cal.entry.Planned = planned.Add(time.Nanosecond)
			case "missinglive":
				s.State = dbo4amastage.ShowStateLive
			case "extensions":
				s.Extensions = 1
			case "grant":
				s.GrantedMinutes = 120
			case "earlylive", "zerolive", "scheduledlive", "negativeext", "overext", "mismatch":
				s.State = dbo4amastage.ShowStateLive
				s.LiveAt = &live
				s.GrantedMinutes = 120
				switch mode {
				case "earlylive":
					live = planned.Add(-time.Hour)
				case "zerolive":
					live = time.Time{}
				case "scheduledlive":
					s.State = dbo4amastage.ShowStateScheduled
				case "negativeext":
					s.Extensions = -1
				case "overext":
					s.Extensions = 5
				case "mismatch":
					s.GrantedMinutes = 121
				}
			}
			if mode != "missing" {
				putShow(t, db, testShow, s)
			}
			out, e := ReadRoomSchedule(t.Context(), tx, show, reader)
			require.Error(t, e)
			require.Equal(t, RoomSchedule{}, out)
			if mode == "readerror" {
				require.ErrorIs(t, e, record.ErrRecordNotFound)
			}
		})
	}
}

func TestRoomScheduleMatchesRealStartRetime(t *testing.T) {
	v := newVideoEnv(t)
	calendar := &roomCalendarFixture{entry: &RoomCalendarEntry{Planned: friStart}}
	before, e := ReadRoomSchedule(t.Context(), v.db, v.show, calendar)
	require.NoError(t, e)
	v.clock.t = friStart.Add(10 * time.Minute)
	_, e = v.f.StartVideoShow(t.Context(), organiser, v.req())
	require.NoError(t, e)
	after, e := ReadRoomSchedule(t.Context(), v.db, v.show, calendar)
	require.NoError(t, e)
	require.Equal(t, before.OccurrenceRevision, after.OccurrenceRevision)
	require.Equal(t, []time.Time{after.EndsAt}, v.room.closes)
	require.Equal(t, v.clock.t.Add(122*time.Minute), after.EndsAt)
	require.Equal(t, 122*time.Minute, v.stream.starts[0].MaxDuration)
	_, e = v.f.StartVideoShow(t.Context(), organiser, v.req())
	require.NoError(t, e)
	replay, e := ReadRoomSchedule(t.Context(), v.db, v.show, calendar)
	require.NoError(t, e)
	require.Equal(t, after, replay)
}
