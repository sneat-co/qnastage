// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/slugs"
)

// StaffGrants owns current Calendar authority and target identity. All reads
// precede its transaction-bound write-only plan. It never creates contacts.
type StaffGrants interface {
	CalendarState(context.Context, dal.ReadSession, dal4askstage.ShowRef) (exists, canceled bool, err error)
	Prepare(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string, string, string) (StaffGrantWrite, error)
}
type StaffGrantWrite interface{ Apply(context.Context) error }
type StaffGrantRequest struct{ Code, ContactID, Role string }
type StaffGrantAnswer struct {
	ContactID string `json:"contactID"`
	Role      string `json:"role"`
}

// Producer errors are diagnostic-only causes, deliberately not unwrapped into
// the HTTP sentinel table. The current producer cannot prove pure denial vs a
// same-shaped storage error; every such error conservatively answers503.
type staffGrantUnavailable struct{ cause error }

func (e staffGrantUnavailable) Error() string {
	return fmt.Sprintf("staff grant unavailable: %v", e.cause)
}

type staffGrantRefusal struct{ cause error }

func (e staffGrantRefusal) Error() string { return e.cause.Error() }

// Resolve through the owning slug API while separating actual absence from
// infrastructure errors, even a DAL error wrapping the missing sentinel.
type staffSlugGetter struct{ dal.ReadSession }

func (g staffSlugGetter) Get(ctx context.Context, r record.Record) error {
	if e := g.GetMulti(ctx, []record.Record{r}); e != nil {
		return staffGrantUnavailable{e}
	}
	if !r.Exists() {
		return record.ErrRecordNotFound
	}
	return nil
}

func (f *Facade) GrantStaffRoleByCode(ctx context.Context, caller Caller, r StaffGrantRequest) (*StaffGrantAnswer, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if !validCode(r.Code) || !core.IsAlphanumericOrUnderscore(r.ContactID) || (r.Role != "host" && r.Role != "moderator" && r.Role != ParticipantRoleFollowUpper) {
		return nil, ErrBadRequest
	}
	if f.staffGrants == nil {
		return nil, ErrCalendarUnavailable
	}
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		info, e := slugs.Resolve(ctx, staffSlugGetter{tx}, showSlugNamespace(), r.Code)
		if slugs.IsSlugNotFound(e) {
			return staffGrantRefusal{ErrShowNotFound}
		}
		if e != nil {
			return staffGrantUnavailable{e}
		}
		if info.Tombstoned {
			return staffGrantRefusal{ErrShowNotFound}
		}
		space, id, ok := cutTarget(info.TargetID)
		if !ok || info.TargetKind != const4askstage.ShowSlugKind {
			return staffGrantUnavailable{errMalformedTarget}
		}
		show := dal4askstage.ShowRef{SpaceID: space, ShowID: id}
		s := new(dbo4askstage.ShowDbo)
		rec := record.NewRecordWithData(dal4askstage.NewShowKey(show), s)
		if e = tx.GetMulti(ctx, []record.Record{rec}); e != nil {
			return staffGrantUnavailable{e}
		}
		if !rec.Exists() || s.Code != r.Code {
			return staffGrantRefusal{ErrShowNotFound}
		}
		switch s.State {
		case dbo4askstage.ShowStatePlanning, dbo4askstage.ShowStateScheduled, dbo4askstage.ShowStateLive:
		default:
			return staffGrantRefusal{ErrInvalidState}
		}
		exists, canceled, e := f.staffGrants.CalendarState(ctx, tx, show)
		if e != nil {
			return staffGrantUnavailable{e}
		}
		if !exists {
			return staffGrantRefusal{ErrShowEntryNotFound}
		}
		if canceled {
			return staffGrantRefusal{ErrInvalidState}
		}
		plan, e := f.staffGrants.Prepare(ctx, tx, show, caller.UserID, r.ContactID, r.Role)
		if e != nil {
			return staffGrantUnavailable{e}
		}
		if plan == nil {
			return staffGrantUnavailable{ErrCalendarUnavailable}
		}
		if e = plan.Apply(ctx); e != nil {
			return staffGrantUnavailable{e}
		}
		return nil
	})
	if err != nil {
		var refusal staffGrantRefusal
		if errors.As(err, &refusal) {
			return nil, refusal.cause
		}
		return nil, staffGrantUnavailable{err}
	}
	return &StaffGrantAnswer{ContactID: r.ContactID, Role: r.Role}, nil
}
