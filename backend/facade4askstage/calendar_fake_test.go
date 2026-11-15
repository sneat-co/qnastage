package facade4askstage

import (
	"context"
	"errors"
	"slices"
	"time"
	_ "time/tzdata" // the schedule's IANA zones, whatever the machine has

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// fakeCalendar stands in for Calendarius's show entry port (calendarius
// facade4calendarius/show_entries.go) and its HappeningBrief. It keeps each
// entry in the test's in-memory database, at the entry's real path, through
// the transaction the step hands it: so the step's transaction covers the
// entry (a fault after the port call rolls it back), and the database's
// Firestore ordering refuses a step's read after the port's write. It keeps
// the port's contract: the entry has the show's ID; create refuses an existing
// entry; the others refuse a missing one (ErrShowEntryNotFound) and an entry
// without the show marker; a cancelled entry is left as it is; each operation
// reads the entry, then writes it. It records every call (each transaction
// attempt) and fails the operation named in failOn before reading.
type fakeCalendar struct {
	db     dal.DB // HappeningBrief's reads, outside any step's transaction
	calls  []string
	failOn string
}

func newFakeCalendar(db dal.DB) *fakeCalendar { return &fakeCalendar{db: db} }

var errNotAShowEntry = errors.New("fake calendar: not a show entry")

// fakeEntry is the part of a Calendarius entry the port sets (D1).
type fakeEntry struct {
	Title    string         `json:"title" firestore:"title"`
	Schedule ShowSchedule   `json:"schedule" firestore:"schedule"`
	Status   string         `json:"status" firestore:"status"`
	Canceled *fakeCancel    `json:"canceled,omitempty" firestore:"canceled,omitempty"`
	Ext      map[string]any `json:"ext" firestore:"ext"`
	Version  int            `json:"version" firestore:"version"`
}

type fakeCancel struct {
	By     string `json:"by" firestore:"by"`
	Reason string `json:"reason" firestore:"reason"`
}

// entryKey is the show's entry: spaces/{space}/ext/calendarius/happenings/{showID}.
func entryKey(show dal4askstage.ShowRef) *record.Key {
	ext := record.NewKeyWithParentAndID(coretypes.NewSpaceKey(show.SpaceID), "ext", "calendarius")
	return record.NewKeyWithParentAndID(ext, "happenings", show.ShowID)
}

// begin records the call, checks what every operation requires and reads the
// entry: nil when there is none.
func (c *fakeCalendar) begin(ctx context.Context, tx dal.ReadwriteTransaction, op, actor string, show dal4askstage.ShowRef) (*fakeEntry, error) {
	c.calls = append(c.calls, op)
	if tx == nil || (actor == "" && op != "cancelBySystem") || show.ShowID == "" {
		return nil, errors.New("fake calendar: transaction, actor and show are required")
	}
	if c.failOn == op {
		return nil, errFault
	}
	e := new(fakeEntry)
	found, err := get(ctx, tx, record.NewRecordWithData(entryKey(show), e))
	if err != nil || !found {
		return nil, err
	}
	return e, nil
}

// existing is begin for an operation on an existing show entry.
func (c *fakeCalendar) existing(ctx context.Context, tx dal.ReadwriteTransaction, op, actor string, show dal4askstage.ShowRef) (*fakeEntry, error) {
	e, err := c.begin(ctx, tx, op, actor, show)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrShowEntryNotFound
	}
	if askstage, _ := e.Ext["askstage"].(map[string]any); askstage["kind"] != "show" {
		return nil, errNotAShowEntry
	}
	return e, nil
}

func (c *fakeCalendar) save(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, e *fakeEntry) error {
	e.Version++
	return tx.Set(ctx, record.NewRecordWithData(entryKey(show), e))
}

func complete(s ShowSchedule) bool {
	return s.Date != "" && s.Time != "" && s.TimeZone != "" && s.UTCOffset != ""
}

func (c *fakeCalendar) CreateShowEntry(ctx context.Context, tx dal.ReadwriteTransaction, actor string, show dal4askstage.ShowRef, title string, s ShowSchedule) error {
	e, err := c.begin(ctx, tx, "create", actor, show)
	if err != nil {
		return err
	}
	if e != nil {
		return ErrShowEntryExists
	}
	if !complete(s) || title == "" {
		return errors.New("fake calendar: a show entry needs a title and a complete start")
	}
	return tx.Insert(ctx, record.NewRecordWithData(entryKey(show), &fakeEntry{Title: title, Schedule: s, Status: "active",
		Ext: map[string]any{"askstage": map[string]any{"kind": "show"}}, Version: 1}))
}

func (c *fakeCalendar) UpdateShowEntrySchedule(ctx context.Context, tx dal.ReadwriteTransaction, actor string, show dal4askstage.ShowRef, s ShowSchedule) error {
	e, err := c.existing(ctx, tx, "schedule", actor, show)
	if err != nil {
		return err
	}
	if !complete(s) {
		return errors.New("fake calendar: a complete start is required")
	}
	e.Schedule = s
	return c.save(ctx, tx, show, e)
}

func (c *fakeCalendar) UpdateShowEntryTitle(ctx context.Context, tx dal.ReadwriteTransaction, actor string, show dal4askstage.ShowRef, title string) error {
	e, err := c.existing(ctx, tx, "title", actor, show)
	if err != nil {
		return err
	}
	e.Title = title
	return c.save(ctx, tx, show, e)
}

func (c *fakeCalendar) DeleteShowEntry(ctx context.Context, tx dal.ReadwriteTransaction, actor string, show dal4askstage.ShowRef) error {
	if _, err := c.existing(ctx, tx, "delete", actor, show); err != nil {
		return err
	}
	return tx.Delete(ctx, entryKey(show))
}

func (c *fakeCalendar) cancel(ctx context.Context, tx dal.ReadwriteTransaction, op, actor, by string, show dal4askstage.ShowRef, reason string, reasons ...string) error {
	e, err := c.existing(ctx, tx, op, actor, show)
	if err != nil {
		return err
	}
	if !slices.Contains(reasons, reason) {
		return errors.New("fake calendar: not a D5 reason: " + reason)
	}
	if e.Canceled != nil {
		return nil // already cancelled: left as it is
	}
	e.Status, e.Canceled = "canceled", &fakeCancel{By: by, Reason: reason}
	return c.save(ctx, tx, show, e)
}

func (c *fakeCalendar) CancelShowEntry(ctx context.Context, tx dal.ReadwriteTransaction, actor string, show dal4askstage.ShowRef, reason string) error {
	return c.cancel(ctx, tx, "cancel", actor, actor, show, reason, CancelReasonCancelledBeforeLive)
}

func (c *fakeCalendar) CancelShowEntryBySystem(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, reason string) error {
	return c.cancel(ctx, tx, "cancelBySystem", "", "askstage", show, reason, CancelReasonNoStart, CancelReasonPaymentReturned)
}

// HappeningBrief is the host's brief of the entry: its start instant and length.
func (c *fakeCalendar) HappeningBrief(ctx context.Context, spaceID coretypes.SpaceID, id string) (*calendariusmodels.HappeningBrief, error) {
	e := c.entry(ctx, dal4askstage.ShowRef{SpaceID: spaceID, ShowID: id})
	if e == nil {
		return nil, nil
	}
	start, err := time.Parse("2006-01-02 15:04 -07:00", e.Schedule.Date+" "+e.Schedule.Time+" "+e.Schedule.UTCOffset)
	return &calendariusmodels.HappeningBrief{ID: id, Title: e.Title, Start: start, DurationMinutes: e.Schedule.DurationMinutes, Canceled: e.Canceled != nil}, err
}

// entry reads the stored entry, nil when there is none.
func (c *fakeCalendar) entry(ctx context.Context, show dal4askstage.ShowRef) *fakeEntry {
	e := new(fakeEntry)
	var found bool
	if err := c.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		found, err = get(ctx, tx, record.NewRecordWithData(entryKey(show), e))
		return err
	}); err != nil {
		panic(err)
	}
	if !found {
		return nil
	}
	return e
}
