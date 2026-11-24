package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/strongo/logus"
)

// Dating a show (backstage docs/qnastage/SHOW_DATING_SHEET.md, Sheet 1b, D1–D5
// approved by the owner 2026-11-15; docs/slice6-plan.md). Giving a show a date
// creates its calendar entry, happenings/{showID}, in the same transaction;
// every later change of the date, the title or the show's existence changes
// the entry in that same transaction (D3). There is no recovery step: a
// transaction writes both or neither (G1).

// ShowSchedule is the calendar entry's one "once" slot (D1): the start's local
// date and time, its IANA time zone and UTC offset, and the length.
type ShowSchedule struct {
	Date            string // YYYY-MM-DD
	Time            string // HH:MM
	TimeZone        string // IANA, e.g. Europe/Dublin
	UTCOffset       string // ±HH:MM, the zone's offset at that wall time
	DurationMinutes int
}

// ShowEntryPort keeps a show's calendar entry in step with the show inside the
// caller's transaction. The host implements it over Calendarius's
// facade4calendarius.ShowEntries (the entry has the show's ID, F11), mapping
// its ErrShowEntryAlreadyExists to ErrShowEntryExists and its
// ErrShowEntryNotFound to ErrShowEntryNotFound; any other error is a fault.
// Each operation reads the entry and then writes it, so a step calls at most
// one, after its own reads and before its own writes. The person operations
// check the actor's Space membership; CancelShowEntryBySystem has no person and
// stores QnAStage as the canceller (D5). ShowEntryBrief reads the entry only
// (Publish's read of E, Sheet 1c, B): its start, length and whether it is
// cancelled, in the caller's transaction, so a date change that commits
// first makes the caller run again; it checks no membership (the caller has
// checked the owner or admin) and writes nothing.
type ShowEntryPort interface {
	ShowEntryBrief(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef) (*calendariusmodels.HappeningBrief, error)
	CreateShowEntry(ctx context.Context, tx dal.ReadwriteTransaction, actorUserID string, show dal4qnastage.ShowRef, title string, schedule ShowSchedule) error
	UpdateShowEntrySchedule(ctx context.Context, tx dal.ReadwriteTransaction, actorUserID string, show dal4qnastage.ShowRef, schedule ShowSchedule) error
	UpdateShowEntryTitle(ctx context.Context, tx dal.ReadwriteTransaction, actorUserID string, show dal4qnastage.ShowRef, title string) error
	DeleteShowEntry(ctx context.Context, tx dal.ReadwriteTransaction, actorUserID string, show dal4qnastage.ShowRef) error
	CancelShowEntry(ctx context.Context, tx dal.ReadwriteTransaction, actorUserID string, show dal4qnastage.ShowRef, reason string) error
	CancelShowEntryBySystem(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, reason string) error
}

// The port's answers, and the dating steps' own refusals.
var (
	// ErrShowEntryExists: the show already has a calendar entry (409
	// already_dated); nothing was written.
	ErrShowEntryExists = errors.New("qnastage: this show already has a date")
	// ErrShowEntryNotFound: the show has no calendar entry (409
	// no_calendar_entry); nothing was written. A published show's entry is
	// never recreated.
	ErrShowEntryNotFound = errors.New("qnastage: this show's calendar entry is missing")
	// ErrMovesLimit refuses a third start change after Publish (D4).
	ErrMovesLimit = errors.New("qnastage: the show's start has changed twice since Publish")
	// ErrCalendarUnavailable: the host has not wired the ShowEntryPort, so no
	// show can be dated (fail closed).
	ErrCalendarUnavailable = errors.New("qnastage: the calendar is not available")
)

// The reasons the calendar stores on a show entry's cancel (D5): QnAStage's
// own cancels (CancelShowEntryBySystem) and a host's or organiser's
// (CancelShowEntry). CancelShow (cancel.go, docs/slice8-plan.md) is the
// organiser's cancel; the sweep's no-start rule (sweep.go, Sheet 1d, B) is
// QnAStage's own, with CancelReasonNoStart.
const (
	CancelReasonNoStart             = "no_start"
	CancelReasonPaymentReturned     = "payment_returned"
	CancelReasonCancelledBeforeLive = "cancelled_before_live"
)

// ShowDateRequest dates one show of a Space.
type ShowDateRequest struct {
	ShowRequest
	Schedule ShowSchedule
}

// start checks the schedule with the calendar contract's own event rules (the
// offset must be the zone's at that wall time) and a length of 1 minute to a
// week, and answers the start's instant, which must be after now (N-4).
func (v ShowSchedule) start(now time.Time) (time.Time, error) {
	// The title is QnAStage's, checked on the show; the contract requires one.
	// A length needs the date and time, which need the zone and the offset.
	spec := calendariusmodels.EventHappeningSpec{Title: "-", Date: v.Date, Time: v.Time, TimeZone: v.TimeZone, UTCOffset: v.UTCOffset, DurationMinutes: v.DurationMinutes}
	if v.DurationMinutes < 1 {
		return time.Time{}, fmt.Errorf("%w: durationMinutes is required", ErrBadRequest)
	}
	if err := spec.Validate(); err != nil {
		return time.Time{}, errors.Join(ErrBadRequest, err)
	}
	// Validate has parsed each part, so this cannot fail.
	start, _ := time.Parse("2006-01-02 15:04 -07:00", v.Date+" "+v.Time+" "+v.UTCOffset)
	if !start.After(now) {
		return time.Time{}, fmt.Errorf("%w: the start must be in the future", ErrBadRequest)
	}
	return start.UTC(), nil
}

// dateShow checks a dating step's request in the slice 5 order (planShow:
// Space ID, owner or admin, show ID), then the port and the schedule.
func (f *Facade) dateShow(ctx context.Context, caller Caller, req ShowDateRequest) (dal4qnastage.ShowRef, time.Time, error) {
	show, err := f.planShow(ctx, caller, req.ShowRequest)
	if err != nil {
		return show, time.Time{}, err
	}
	if f.showEntries == nil {
		return show, time.Time{}, ErrCalendarUnavailable
	}
	start, err := req.Schedule.start(f.clock())
	return show, start, err
}

// datedShow is the show as answered, with the date just written.
func datedShow(show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo, start time.Time, minutes int) *PlannedShow {
	p := plannedShow(show, s)
	p.Start, p.DurationMinutes = &start, minutes
	return p
}

// readShow reads the show of a staff step (ErrShowNotFound when it is gone).
func readShow(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef) (*dbo4qnastage.ShowDbo, error) {
	s := new(dbo4qnastage.ShowDbo)
	return s, mustGet(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s), ErrShowNotFound)
}

// SetShowDate gives a plan its date (Sheet 1b, "Set date"): one transaction
// reads the show (planning only, N-2), then the port creates the entry with
// the show's ID, title and schedule (it reads the Space and the entry). The
// show record is not written: nothing on it names the date (D2). A show that
// already has an entry: ErrShowEntryExists, nothing written.
func (f *Facade) SetShowDate(ctx context.Context, caller Caller, req ShowDateRequest) (*PlannedShow, error) {
	show, start, err := f.dateShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	var s *dbo4qnastage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		if s, err = readShow(ctx, tx, show); err != nil {
			return err
		}
		if s.State != dbo4qnastage.ShowStatePlanning {
			return ErrInvalidState
		}
		return f.showEntries.CreateShowEntry(ctx, tx, caller.UserID, show, s.Title, req.Schedule)
	})
	if err != nil {
		return nil, err
	}
	return datedShow(show, s, start, req.Schedule.DurationMinutes), nil
}

// ChangeShowDate changes a show's date, time or length (Sheet 1b, "Change
// date or length"): in planning freely; once published (scheduled) and not
// started, a change of the start counts toward MovesAfterPublish (D4), and a
// change of the length alone does not (N-3). Live, ended and cancelled shows
// keep their date (N-4): ErrInvalidState. One transaction reads the show, the
// port updates the entry (ErrShowEntryNotFound when it is missing, nothing
// written, never recreated), and a published show's move writes moves.count
// and sweepAt (start + 24 h).
//
// A published show's current start is sweepAt − 24 h: Publish sets sweepAt
// from the entry's start, and only QnAStage can move a show's entry (G9). A
// published show with no sweepAt counts the change as a move.
func (f *Facade) ChangeShowDate(ctx context.Context, caller Caller, req ShowDateRequest) (*PlannedShow, error) {
	show, start, err := f.dateShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	var sweepAt time.Time
	var s *dbo4qnastage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		if s, err = readShow(ctx, tx, show); err != nil {
			return err
		}
		if s.DemoClaimID != "" {
			return ErrInvalidState // a demo's date is fixed once its room opened (L40)
		}
		sweepAt = start.Add(noStartAfter(s))
		moved := false
		switch s.State {
		case dbo4qnastage.ShowStatePlanning:
		case dbo4qnastage.ShowStateScheduled:
			if f.purchasedVideo(show, s) {
				if err := f.purchasedShows.CheckReserved(ctx, tx, show, start); err != nil {
					return err
				}
			}
			if moved = s.SweepAt == nil || !s.SweepAt.Equal(sweepAt); moved && s.Moves.Count >= const4qnastage.MovesAfterPublish {
				return ErrMovesLimit
			}
		default:
			return ErrInvalidState
		}
		if err := f.showEntries.UpdateShowEntrySchedule(ctx, tx, caller.UserID, show, req.Schedule); err != nil {
			return err
		}
		if !moved {
			return nil
		}
		s.Moves.Count++
		s.SweepAt = &sweepAt
		return write(ctx, tx, dal4qnastage.NewShowKey(show),
			set(s.Moves.Count, dbo4qnastage.FieldMoves, dbo4qnastage.FieldCount), set(sweepAt, dbo4qnastage.FieldSweepAt))
	})
	if err != nil {
		return nil, err
	}
	return datedShow(show, s, start, req.Schedule.DurationMinutes), nil
}

// RemoveShowDate takes a plan's date away (Sheet 1b, "Remove date"): one
// transaction reads the show (planning only: a published show keeps its
// entry, N-2), then the port deletes the entry. A plan with no date answers
// success and nothing is written, so a repeat does too.
func (f *Facade) RemoveShowDate(ctx context.Context, caller Caller, req ShowRequest) (*PlannedShow, error) {
	show, err := f.planShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	if f.showEntries == nil {
		return nil, ErrCalendarUnavailable
	}
	var s *dbo4qnastage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		if s, err = readShow(ctx, tx, show); err != nil {
			return err
		}
		if s.State != dbo4qnastage.ShowStatePlanning {
			return ErrInvalidState
		}
		return absentOK(f.showEntries.DeleteShowEntry(ctx, tx, caller.UserID, show))
	})
	if err != nil {
		return nil, err
	}
	return plannedShow(show, s), nil
}

// absentOK takes a missing entry as nothing to change: an undated plan has
// none (1b: "if E exists").
func absentOK(err error) error {
	if errors.Is(err, ErrShowEntryNotFound) {
		return nil
	}
	return err
}

// withDate adds a plan's date, read from its calendar entry through the
// Happenings port (D2: the planned page and the list, +1 read per show,
// including finding it absent). Without the port, or without an entry, the
// plan has no date. A failed read is logged and leaves that plan's date out:
// the plans are still answered.
func (f *Facade) withDate(ctx context.Context, p *PlannedShow) {
	if f.happenings == nil {
		return
	}
	brief, err := f.happenings.HappeningBrief(ctx, p.SpaceID, p.ID)
	if err != nil {
		logus.Errorf(ctx, "qnastage: the calendar entry of %s/%s could not be read: %v", p.SpaceID, p.ID, err)
		return
	}
	if brief == nil || brief.Start.IsZero() || (brief.Canceled && p.State != dbo4qnastage.ShowStatePlanning) {
		return // a published show has no date once its entry is cancelled (as publishedShow)
	}
	start := brief.Start.UTC()
	p.Start, p.DurationMinutes = &start, brief.DurationMinutes
}
