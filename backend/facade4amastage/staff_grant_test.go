// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"testing"
)

type staffFixture struct {
	exists, canceled, nilPlan     bool
	readErr, prepareErr, applyErr error
	tx                            dal.ReadSession
	actor                         string
	applied                       int
}

func (p *staffFixture) CalendarState(_ context.Context, tx dal.ReadSession, _ dal4amastage.ShowRef) (bool, bool, error) {
	p.tx = tx
	return p.exists, p.canceled, p.readErr
}
func (p *staffFixture) Prepare(_ context.Context, tx dal.ReadwriteTransaction, _ dal4amastage.ShowRef, actor, contact, role string) (StaffGrantWrite, error) {
	if p.tx != tx {
		panic("different session")
	}
	p.actor = actor
	if p.nilPlan {
		return nil, nil
	}
	return p, p.prepareErr
}
func (p *staffFixture) Apply(context.Context) error { p.applied++; return p.applyErr }
func staffSeed(t *testing.T) (dal.DB, *Facade, *staffFixture, StaffGrantRequest) {
	db := sneatcoretesting.NewMemoryDB()
	p := &staffFixture{exists: true}
	f := NewFacade(db, Options{StaffGrants: p})
	r := StaffGrantRequest{Code: "bbbbbb", ContactID: "contact1", Role: "host"}
	require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, e := slugs.Claim(ctx, tx, showSlugNamespace(), r.Code, string(testShow.SpaceID)+"/"+testShow.ShowID, const4amastage.ShowSlugKind)
		if e != nil {
			return e
		}
		return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(testShow), &dbo4amastage.ShowDbo{Code: r.Code, State: dbo4amastage.ShowStateScheduled}))
	}))
	return db, f, p, r
}
func TestStaffGrantProductStatesAndCache(t *testing.T) {
	db, f, p, r := staffSeed(t)
	_, e := f.ResolveCode(t.Context(), r.Code)
	require.NoError(t, e)
	for _, state := range []string{"planning", "scheduled", "live"} {
		require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, dal4amastage.NewShowKey(testShow), []update.Update{update.ByFieldName("state", state)})
		}))
		a, e := f.GrantStaffRoleByCode(t.Context(), organiser, r)
		require.NoError(t, e)
		require.Equal(t, &StaffGrantAnswer{ContactID: r.ContactID, Role: r.Role}, a)
		require.Equal(t, organiser.UserID, p.actor)
	}
	require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return slugs.Release(ctx, tx, showSlugNamespace(), r.Code)
	}))
	_, e = f.GrantStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, e, ErrShowNotFound)
	require.Equal(t, 3, p.applied)
}
func TestStaffGrantProductRefusals(t *testing.T) {
	for _, mode := range []string{"unauth", "input", "nilport", "missingcode", "missingshow", "wrongcode", "ended", "cancelled", "missingcalendar", "calendarcancel", "calendarerr", "prepareerr", "applyerr", "nilplan"} {
		t.Run(mode, func(t *testing.T) {
			db, f, p, r := staffSeed(t)
			actor := organiser
			switch mode {
			case "unauth":
				actor.UserID = ""
			case "input":
				r.Role = "speaker"
			case "nilport":
				f.staffGrants = nil
			case "missingcode":
				r.Code = "cccccc"
			case "missingcalendar":
				p.exists = false
			case "calendarcancel":
				p.canceled = true
			case "calendarerr":
				p.readErr = ErrForbidden
			case "prepareerr":
				p.prepareErr = ErrForbidden
			case "applyerr":
				p.applyErr = ErrForbidden
			case "nilplan":
				p.nilPlan = true
			default:
				require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					key := dal4amastage.NewShowKey(testShow)
					if mode == "missingshow" {
						return tx.Delete(ctx, key)
					}
					field, value := "state", mode
					if mode == "wrongcode" {
						field, value = "code", "cccccc"
					}
					return tx.Update(ctx, key, []update.Update{update.ByFieldName(field, value)})
				}))
			}
			a, e := f.GrantStaffRoleByCode(t.Context(), actor, r)
			require.Nil(t, a)
			require.Error(t, e)
			if mode == "prepareerr" || mode == "applyerr" || mode == "calendarerr" {
				require.False(t, errors.Is(e, ErrForbidden), "producer sentinel must not reach403 classifier")
			}
		})
	}
}

type staffFaultDB struct {
	dal.DB
	key string
	err error
}

func (d staffFaultDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return fn(ctx, staffFaultTx{tx, d}) }, opts...)
}

type staffFaultTx struct {
	dal.ReadwriteTransaction
	d staffFaultDB
}

func (tx staffFaultTx) GetMulti(ctx context.Context, rs []record.Record) error {
	if tx.d.key == "all" || rs[0].Key().String() == tx.d.key {
		return tx.d.err
	}
	return tx.ReadwriteTransaction.GetMulti(ctx, rs)
}
func TestStaffGrantReadErrorProvenance(t *testing.T) {
	for _, key := range []string{"all", dal4amastage.NewShowKey(testShow).String()} {
		db, _, p, r := staffSeed(t)
		f := NewFacade(staffFaultDB{db, key, record.ErrRecordNotFound}, Options{StaffGrants: p})
		_, e := f.GrantStaffRoleByCode(t.Context(), organiser, r)
		require.Error(t, e)
		require.False(t, errors.Is(e, ErrShowNotFound))
		require.Zero(t, p.applied)
	}
}

func TestStaffGrantMalformedOwningTarget(t *testing.T) {
	for _, mode := range []string{"target", "kind"} {
		db, f, _, r := staffSeed(t)
		r.Code = "dddddd"
		target, kind := string(testShow.SpaceID)+"/"+testShow.ShowID, const4amastage.ShowSlugKind
		if mode == "target" {
			target = "malformed"
		} else {
			kind = "another"
		}
		require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, e := slugs.Claim(ctx, tx, showSlugNamespace(), r.Code, target, slugs.TargetKind(kind))
			return e
		}))
		_, e := f.GrantStaffRoleByCode(t.Context(), organiser, r)
		require.ErrorContains(t, e, "malformed show code target")
	}
	require.Equal(t, ErrInvalidState.Error(), (staffGrantRefusal{ErrInvalidState}).Error())
}

func TestUndatedStaffGrantRequiresProvedPlannerToDisclose(t *testing.T) {
	db, f, calendar, req := staffSeed(t)
	putShow(t, db, testShow, &dbo4amastage.ShowDbo{Code: req.Code, State: dbo4amastage.ShowStatePlanning})
	calendar.exists = false
	// Even an authentic caller object carrying an owner hint is insufficient.
	_, err := f.GrantStaffRoleByCode(t.Context(), organiser, req)
	require.ErrorIs(t, err, ErrShowNotFound)
	roles := defaultSpaceRoles()
	f.spaceRoles = roles
	_, err = f.GrantStaffRoleByCode(t.Context(), uidOnly(organiser), req)
	require.ErrorIs(t, err, ErrShowEntryNotFound)
	roles.err = errFault
	_, err = f.GrantStaffRoleByCode(t.Context(), uidOnly(organiser), req)
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Empty(t, calendar.actor)
	require.Zero(t, calendar.applied)
}
