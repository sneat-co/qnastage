package facade4askstage

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Demo claims (askstage-demo-show, L36, L37): ext/askstage/demos/{demoID},
// one per demo taken live, written in the Go live transaction. The free pool
// is 12 free demos in any 24 hours across AskStage; an account gets one free
// demo per 30 days. A paid demo writes a claim marked paid that counts toward
// neither. Both counts are single-field queries (at, by) filtered in code,
// so they need no composite index; each reads a bounded handful of claims.

const (
	DemoFreePool      = 12
	DemoPoolWindow    = 24 * time.Hour
	DemoAccountWindow = 30 * 24 * time.Hour
)

var (
	ErrDemoPoolFull    = errors.New("askstage: the free demos of the last 24 hours are used")
	ErrDemoAccountUsed = errors.New("askstage: this account had a free demo in the last 30 days")
)

// DemoUnavailable refuses a free demo's Go live with the time the next free
// slot opens (NextAt). It is ErrDemoPoolFull or ErrDemoAccountUsed.
type DemoUnavailable struct {
	Reason error
	NextAt time.Time
}

func (e *DemoUnavailable) Error() string { return e.Reason.Error() }
func (e *DemoUnavailable) Unwrap() error { return e.Reason }

func queryDemos(ctx context.Context, tx dal.ReadSession, field string, op dal.Operator, value any) ([]*dbo4askstage.DemoClaimDbo, error) {
	q := dal.NewQueryBuilder(dal.From(dal4askstage.NewDemosRef())).WhereField(field, op, value).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4askstage.DemosCollection, reflect.String, new(dbo4askstage.DemoClaimDbo))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
	if err != nil {
		return nil, err
	}
	claims := make([]*dbo4askstage.DemoClaimDbo, 0, len(records))
	for _, r := range records {
		claims = append(claims, r.Data().(*dbo4askstage.DemoClaimDbo))
	}
	slices.SortFunc(claims, func(a, b *dbo4askstage.DemoClaimDbo) int { return a.At.Compare(b.At) })
	return claims, nil
}

// demoPool is the free pool and the account's standing at now.
type demoPool struct {
	recent     []*dbo4askstage.DemoClaimDbo // every claim of the last 24 hours, oldest first
	used       int                          // free claims among them
	nextFreeAt time.Time                    // set when the pool is full
	nextOwnAt  time.Time                    // set when the account is not eligible
}

func readDemoPool(ctx context.Context, tx dal.ReadSession, userID string, now time.Time) (demoPool, error) {
	var p demoPool
	recent, err := queryDemos(ctx, tx, "at", dal.GreaterThen, now.Add(-DemoPoolWindow))
	if err != nil {
		return p, err
	}
	p.recent = recent
	var free []*dbo4askstage.DemoClaimDbo
	for _, c := range recent {
		if !c.Paid {
			free = append(free, c)
		}
	}
	p.used = len(free)
	if p.used >= DemoFreePool {
		p.nextFreeAt = free[p.used-DemoFreePool].At.Add(DemoPoolWindow)
	}
	own, err := queryDemos(ctx, tx, "by", dal.Equal, userID)
	if err != nil {
		return p, err
	}
	for _, c := range own {
		if !c.Paid && c.At.After(now.Add(-DemoAccountWindow)) {
			p.nextOwnAt = c.At.Add(DemoAccountWindow) // the newest wins: own is oldest first
		}
	}
	return p, nil
}

// refusal is why a free demo cannot go live now, or nil.
func (p demoPool) refusal() error {
	switch {
	case !p.nextOwnAt.IsZero():
		return &DemoUnavailable{Reason: ErrDemoAccountUsed, NextAt: p.nextOwnAt}
	case !p.nextFreeAt.IsZero():
		return &DemoUnavailable{Reason: ErrDemoPoolFull, NextAt: p.nextFreeAt}
	}
	return nil
}

// prepareDemoClaim runs in the Go live transaction, before its writes: a free
// demo is refused when no free demo is available to the caller. It returns
// the claim record to insert after the writes (nil for a show not a demo).
func prepareDemoClaim(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, userID, mode string, now time.Time) (record.Record, error) {
	if !s.IsDemo() {
		return nil, nil
	}
	paid := s.Charge != nil && s.Charge.State == "paid"
	if !paid {
		pool, err := readDemoPool(ctx, tx, userID, now)
		if err != nil {
			return nil, err
		}
		if err := pool.refusal(); err != nil {
			return nil, err
		}
	}
	claim := &dbo4askstage.DemoClaimDbo{By: userID, Space: string(show.SpaceID), Show: show.ShowID, At: now.UTC(), Paid: paid, RTMP: mode == dbo4askstage.StreamModeRTMP}
	return record.NewRecordWithData(dal4askstage.NewDemoKey(dal4askstage.DemoID(now, show.ShowID)), claim), nil
}

// demoClaimEnd reads an ended demo's claim before the count's writes and
// returns its completion write: the end, the live length and the number of
// people. The participants are the count's people (usage.participants: the
// show's people who asked or voted). AskStage keeps no record of who entered
// the room, so this is the closest existing measure of it.
func demoClaimEnd(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, people int) (func() error, error) {
	if !s.IsDemo() || s.LiveAt == nil || s.EndedAt == nil {
		return nil, nil
	}
	key := dal4askstage.NewDemoKey(dal4askstage.DemoID(*s.LiveAt, show.ShowID))
	exists, err := get(ctx, tx, record.NewRecordWithData(key, new(dbo4askstage.DemoClaimDbo)))
	if err != nil || !exists {
		return nil, err
	}
	seconds := max(0, int(s.EndedAt.Sub(*s.LiveAt)/time.Second))
	return func() error {
		return write(ctx, tx, key, set(*s.EndedAt, "endedAt"), set(seconds, "liveSeconds"), set(people, "participants"))
	}, nil
}

// DemoSlotsAnswer is GET demo_slots (contract item 3): the free pool, the
// caller's standing and the demos of the last 24 hours, without any user,
// Space or show identifier.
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

type DemoSlot struct {
	At           time.Time `json:"at"`
	LiveSeconds  int       `json:"liveSeconds"`
	Participants int       `json:"participants"`
	RTMP         bool      `json:"rtmp"`
	Paid         bool      `json:"paid"`
}

// DemoSlots answers any signed-in creator (AC history-without-names).
func (f *Facade) DemoSlots(ctx context.Context, caller Caller) (*DemoSlotsAnswer, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	var pool demoPool
	now := f.clock()
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		pool, err = readDemoPool(ctx, tx, caller.UserID, now)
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
	for _, c := range pool.recent {
		a.Slots = append(a.Slots, DemoSlot{At: c.At.UTC(), LiveSeconds: c.LiveSeconds, Participants: c.Participants, RTMP: c.RTMP, Paid: c.Paid})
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
