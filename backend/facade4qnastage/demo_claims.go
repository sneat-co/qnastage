package facade4qnastage

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	paymentus "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showclock4qnastage"
)

// Demo claims (qnastage-demo-show, L36, L37, L39): ext/qnastage/demos/{demoID},
// one per demo room opened. The host's first room entry writes the claim in
// one transaction that first checks the free pool (12 free demos in any 24
// hours across QnAStage) and the account (one free demo per 30 days). Until
// the claim exists nobody enters the room, and Go live requires it. A paid
// demo writes a claim marked paid that counts toward neither. The queries are
// bounded: (paid, at) newest first, limit 12; (by, paid, at), limit 1.

const (
	DemoFreePool      = 12
	DemoPoolWindow    = 24 * time.Hour
	DemoAccountWindow = 30 * 24 * time.Hour
)

var (
	ErrDemoPoolFull    = errors.New("qnastage: the free demos of the last 24 hours are used")
	ErrDemoAccountUsed = errors.New("qnastage: this account had a free demo in the last 30 days")
	// ErrRoomNotOpen: a demo room the host has not opened yet (no claim).
	ErrRoomNotOpen = errors.New("qnastage: the host has not opened this demo room yet")
)

// DemoMaxRoomConnections is a demo room's Meetingus connection cap (L36).
const DemoMaxRoomConnections = 6

// DemoUnavailable refuses a free demo's room opening with the time the next
// free slot opens (NextAt). It is ErrDemoPoolFull or ErrDemoAccountUsed.
type DemoUnavailable struct {
	Reason error
	NextAt time.Time
}

func (e *DemoUnavailable) Error() string { return e.Reason.Error() }
func (e *DemoUnavailable) Unwrap() error { return e.Reason }

// RoomParticipants is the room owner's (Meetingus's) count of the distinct
// people admitted to a show's room. The terminal room port implements it
// optionally; without it a demo's claim records 0 participants.
type RoomParticipants interface {
	AdmittedPeople(ctx context.Context, show dal4qnastage.ShowRef) (int, error)
}

type demoClaim struct {
	key  *record.Key
	data *dbo4qnastage.DemoClaimDbo
}

func queryDemos(ctx context.Context, tx dal.ReadSession, limit int, build func(q dal.IQueryBuilder) dal.IQueryBuilder) ([]demoClaim, error) {
	q := build(dal.NewQueryBuilder(dal.From(dal4qnastage.NewDemosRef())))
	if limit > 0 {
		q = q.Limit(limit)
	}
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q.SelectIntoRecord(func() record.Record {
		return record.NewRecordWithIncompleteKey(const4qnastage.DemosCollection, reflect.String, new(dbo4qnastage.DemoClaimDbo))
	}), tx)
	if err != nil {
		return nil, err
	}
	claims := make([]demoClaim, 0, len(records))
	for _, r := range records {
		claims = append(claims, demoClaim{key: r.Key(), data: r.Data().(*dbo4qnastage.DemoClaimDbo)})
	}
	return claims, nil
}

// demoPool is the free pool and the account's standing at now.
type demoPool struct {
	used       int       // free claims of the last 24 hours (at most 12 read)
	nextFreeAt time.Time // set when the pool is full
	nextOwnAt  time.Time // set when the account is not eligible
}

func readDemoPool(ctx context.Context, tx dal.ReadSession, userID string, now time.Time) (demoPool, error) {
	var p demoPool
	free, err := queryDemos(ctx, tx, DemoFreePool, func(q dal.IQueryBuilder) dal.IQueryBuilder {
		return q.WhereField("paid", dal.Equal, false).WhereField("at", dal.GreaterThen, now.Add(-DemoPoolWindow)).OrderBy(dal.DescendingField("at"))
	})
	if err != nil {
		return p, err
	}
	if p.used = len(free); p.used >= DemoFreePool {
		p.nextFreeAt = free[DemoFreePool-1].data.At.Add(DemoPoolWindow)
	}
	own, err := queryDemos(ctx, tx, 1, func(q dal.IQueryBuilder) dal.IQueryBuilder {
		return q.WhereField("by", dal.Equal, userID).WhereField("paid", dal.Equal, false).
			WhereField("at", dal.GreaterThen, now.Add(-DemoAccountWindow)).OrderBy(dal.DescendingField("at"))
	})
	if err != nil {
		return p, err
	}
	if len(own) > 0 {
		p.nextOwnAt = own[0].data.At.Add(DemoAccountWindow)
	}
	return p, nil
}

// refusal is why a free demo cannot be opened now, or nil.
func (p demoPool) refusal() error {
	switch {
	case !p.nextOwnAt.IsZero():
		return &DemoUnavailable{Reason: ErrDemoAccountUsed, NextAt: p.nextOwnAt}
	case !p.nextFreeAt.IsZero():
		return &DemoUnavailable{Reason: ErrDemoPoolFull, NextAt: p.nextFreeAt}
	}
	return nil
}

// noStartAfter is how long after its planned time a published show that
// never went live is swept: a demo 10 minutes (L40), any other 24 hours.
func noStartAfter(s *dbo4qnastage.ShowDbo) time.Duration {
	if s.IsDemo() {
		return showclock4qnastage.DemoLimits.NotLiveCloseAfter
	}
	return const4qnastage.NoStartAfterHours * time.Hour
}

// openDemoRoom is the demo's room opening (L39, L40), run by EnterRoomByCode
// before Meetingus is asked. A claimed demo (demoClaimID set) enters against
// its claim. Otherwise, in one transaction: the opener is a full sign-in and
// an owner or admin of the Space (as for Go live); the show is scheduled, its
// entry not cancelled and now within [planned-10m, planned+10m); for a free
// demo the pool and the opener's account have room. Then it writes the claim,
// the show's demoClaimID and sweepAt = planned+10m. Anyone else before the
// claim gets ErrRoomNotOpen; nothing is written on any refusal.
func (f *Facade) openDemoRoom(ctx context.Context, caller Caller, show dal4qnastage.ShowRef) error {
	err := f.openDemoRoomTx(ctx, caller, show)
	if record.IsAlreadyExists(err) {
		// The same second's concurrent opening won: enter against its claim.
		err = f.openDemoRoomTx(ctx, caller, show)
	}
	return err
}

func (f *Facade) openDemoRoomTx(ctx context.Context, caller Caller, show dal4qnastage.ShowRef) error {
	return f.withShowFunding(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction, approved *paymentus.DirectChargeFundingRequest) error {
		s := new(dbo4qnastage.ShowDbo)
		exists, err := get(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s))
		if err != nil || !exists || !s.IsDemo() || s.DemoClaimID != "" || s.State != dbo4qnastage.ShowStateScheduled {
			return err // nothing to open: the room decides as usual (cancelled, ended, opened)
		}
		if !f.videoSpace(show.SpaceID) {
			return ErrVideoNotAvailable // kill switch: no demo room outside the video Spaces
		}
		opener := caller.FullSignIn
		if opener {
			if err := f.videoStartAuthority(ctx, tx, show, caller); err != nil {
				if !errors.Is(err, ErrShowNotFound) {
					return err
				}
				opener = false
			}
		}
		if !opener {
			// A room-role holder learns the room is not open yet; anyone
			// else that there is no room for them.
			d, err := f.roomEntry(ctx, tx, show, caller.UserID, true)
			if err != nil {
				return err
			}
			if d.Allowed {
				return ErrRoomNotOpen
			}
			return ErrShowNotFound
		}
		if f.showEntries == nil {
			return ErrCalendarUnavailable
		}
		// A paid demo's charge must still fund it; a free one needs nothing.
		if err := f.videoPurchaseGate(ctx, tx, show, s, approved); err != nil {
			return err
		}
		paid := approved != nil
		if !paid && !freeDemo(s) {
			return ErrVideoNotAvailable // neither funded nor free: fail closed
		}
		if err := f.checkDemoPlanCaps(ctx, tx, show, s); err != nil {
			return err
		}
		entry, err := f.readEntryBrief(ctx, tx, show)
		if err != nil {
			return err
		}
		planned := entry.Start.UTC().Truncate(time.Second)
		exact := f.clock().UTC()
		now := exact.Truncate(time.Second) // the claim's at and ID
		if entry.Canceled || !(showclock4qnastage.ShowClock{Planned: planned, Demo: true}).CanGoLive(now) {
			return ErrInvalidState
		}
		if !paid {
			pool, err := readDemoPool(ctx, tx, caller.UserID, exact)
			if err != nil {
				return err
			}
			if err := pool.refusal(); err != nil {
				return err
			}
		}
		id := dal4qnastage.DemoID(now, show.ShowID)
		c := &dbo4qnastage.DemoClaimDbo{By: caller.UserID, Space: string(show.SpaceID), Show: show.ShowID, At: now, Paid: paid}
		if err := tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewDemoKey(id), c)); err != nil {
			return err
		}
		closes := planned.Add(showclock4qnastage.DemoLimits.NotLiveCloseAfter)
		return write(ctx, tx, dal4qnastage.NewShowKey(show), set(id, "demoClaimID"), set(closes, dbo4qnastage.FieldSweepAt))
	})
}

// endUnstartedDemo ends a claimed demo that never went live (L40: at
// planned+10m by the sweep, or by Cancel): through End's own write, so the
// usage count and delivery follow as for an ended show.
func endUnstartedDemo(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo, clock func() time.Time) error {
	s.State = dbo4qnastage.ShowStateLive // endLive's precondition; the stored state was scheduled
	return endLive(ctx, tx, show, s, clock, nil)
}

// completeDemoClaim records an ended demo's live length (0 if it never went
// live), its admitted people (from Meetingus) and whether it streamed (L39).
// It runs after End, Cancel or the sweep's end, with the terminal room steps.
func (f *Facade) completeDemoClaim(ctx context.Context, show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo) error {
	if s.DemoClaimID == "" || s.EndedAt == nil {
		return nil
	}
	people := 0
	if counter, ok := f.terminalRoom.(RoomParticipants); ok {
		n, err := counter.AdmittedPeople(ctx, show)
		if err != nil {
			return err
		}
		people = n
	}
	seconds := 0
	if s.LiveAt != nil { // the live length, at most the demo's 10 minutes
		seconds = min(int(showclock4qnastage.DemoLimits.IncludedLimit/time.Second), max(0, int(s.EndedAt.Sub(*s.LiveAt)/time.Second)))
	}
	key := dal4qnastage.NewDemoKey(s.DemoClaimID)
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		claim := new(dbo4qnastage.DemoClaimDbo)
		if err := mustGet(ctx, tx, record.NewRecordWithData(key, claim), ErrInvalidState); err != nil {
			return err
		}
		if claim.EndedAt != nil {
			return nil // completed by an earlier end step
		}
		return write(ctx, tx, key, set(*s.EndedAt, "endedAt"), set(seconds, "liveSeconds"), set(people, "participants"),
			set(s.StreamMode() == dbo4qnastage.StreamModeRTMP && s.LiveAt != nil, "rtmp"))
	})
}

// DemoSlotsAnswer is GET demo_slots (contract item 3): the free pool, the
// caller's standing and the demos of the last 24 hours, without any document
// ID, user, Space or show identifier or paid flag.
type DemoSlotsAnswer struct {
	Free    DemoFree    `json:"free"`
	Account DemoAccount `json:"account"`
	Slots   []DemoSlot  `json:"slots"`
}

type DemoFree struct {
	Used       int        `json:"used"`
	Limit      int        `json:"limit"`
	NextFreeAt *time.Time `json:"nextFreeAt,omitempty"`
}

type DemoAccount struct {
	Eligible       bool       `json:"eligible"`
	NextEligibleAt *time.Time `json:"nextEligibleAt,omitempty"`
}

// DemoSlot is one demo of the last 24 hours; Live while it has no end.
type DemoSlot struct {
	At           time.Time `json:"at"`
	LiveSeconds  int       `json:"liveSeconds"`
	Participants int       `json:"participants"`
	RTMP         bool      `json:"rtmp"`
	Live         bool      `json:"live,omitempty"`
}

// DemoSlots answers any signed-in creator (AC history-without-names).
func (f *Facade) DemoSlots(ctx context.Context, caller Caller) (*DemoSlotsAnswer, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	var pool demoPool
	var recent []demoClaim
	now := f.clock()
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		if pool, err = readDemoPool(ctx, tx, caller.UserID, now); err != nil {
			return err
		}
		recent, err = queryDemos(ctx, tx, 0, func(q dal.IQueryBuilder) dal.IQueryBuilder {
			return q.WhereField("at", dal.GreaterThen, now.Add(-DemoPoolWindow)).OrderBy(dal.AscendingField("at"))
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	a := &DemoSlotsAnswer{Free: DemoFree{Used: pool.used, Limit: DemoFreePool}, Account: DemoAccount{Eligible: pool.nextOwnAt.IsZero()}, Slots: []DemoSlot{}}
	if !pool.nextFreeAt.IsZero() {
		a.Free.NextFreeAt = &pool.nextFreeAt
	}
	if !a.Account.Eligible {
		a.Account.NextEligibleAt = &pool.nextOwnAt
	}
	for _, c := range recent {
		a.Slots = append(a.Slots, DemoSlot{At: c.data.At.UTC(), LiveSeconds: c.data.LiveSeconds, Participants: c.data.Participants, RTMP: c.data.RTMP, Live: c.data.EndedAt == nil})
	}
	return a, nil
}

// freeDemoAvailable reports whether the caller could take a free demo now
// (the paid demo is refused while one is, L37).
func freeDemoAvailable(ctx context.Context, tx dal.ReadSession, userID string, now time.Time) (bool, error) {
	pool, err := readDemoPool(ctx, tx, userID, now)
	if err != nil {
		return false, err
	}
	return pool.refusal() == nil, nil
}
