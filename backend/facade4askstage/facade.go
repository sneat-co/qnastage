// Package facade4askstage holds AskStage's steps (STORAGE_SHEETS.md Appendix
// T, backstage docs/askstage, revision 12) as functions over a dalgo
// database. Every write happens here, inside the step's own transaction;
// there is no client write path. HTTP, sign-in and caching are the host's.
package facade4askstage

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// Errors a step answers with. Callers map them to their own transport.
var (
	ErrBadRequest        = errors.New("askstage: bad request")
	ErrUnauthenticated   = errors.New("askstage: sign-in required")
	ErrForbidden         = errors.New("askstage: not allowed")
	ErrTooFast           = errors.New("askstage: one action a second, try again")
	ErrShowNotFound      = errors.New("askstage: show not found")
	ErrQuestionNotFound  = errors.New("askstage: question not found")
	ErrShowEnded         = errors.New("askstage: the show has ended")
	ErrSubmissionsClosed = errors.New("askstage: submissions are not open")
	ErrTooManyWaiting    = errors.New("askstage: too many waiting questions")
	ErrListFull          = errors.New("askstage: list full")
	ErrNotVotable        = errors.New("askstage: question is not open for votes")
	ErrInvalidState      = errors.New("askstage: not allowed in the question's or show's state")
	ErrAnotherOnAir      = errors.New("askstage: another question is on air")
	ErrNoFreeCode        = errors.New("askstage: no free show code after the allowed tries")
)

// Space roles that make an organiser or allow a moderator (D10). They are
// the contactus member-role values (const4contactus.SpaceMemberRoleOwner,
// ...Admin, ...Contributor).
const (
	SpaceRoleOwner       = "owner"
	SpaceRoleAdmin       = "admin"
	SpaceRoleContributor = "contributor"
)

// Calendarius participant roles AskStage reads (Sheet B, roles option B,
// agreed for now 2026-11-15). Calendarius does not define them yet: its
// participant_role.go lists participant, teacher, organizer and assistant.
// Until it does, the host's ParticipantRoles port decides what to return.
const (
	ParticipantRoleHost      = "host"
	ParticipantRoleModerator = "moderator"
)

// Caller is the signed-in person a step acts for. The host fills it from
// sign-in and the user record's copy of the Space roles (Appendix B, Roles);
// the facade checks it.
type Caller struct {
	UserID     string
	SpaceRoles []string
}

// ParticipantRoles answers which Calendarius participant roles the user's
// contact holds on a happening. The host implements it over Calendarius.
type ParticipantRoles interface {
	ParticipantRoles(ctx context.Context, spaceID coretypes.SpaceID, happeningID, userID string) ([]string, error)
}

// Happenings gives the happening's header for the live answer (title and
// scheduled time). The host implements it over Calendarius.
type Happenings interface {
	HappeningBrief(ctx context.Context, spaceID coretypes.SpaceID, happeningID string) (calendariusmodels.HappeningBrief, error)
}

// Options configures a Facade. Zero values take the production defaults.
type Options struct {
	Now        func() time.Time
	Random     io.Reader
	Roles      ParticipantRoles
	Happenings Happenings
}

// Facade runs AskStage's steps. Construct it with NewFacade.
type Facade struct {
	db         dal.TransactionCoordinator
	now        func() time.Time
	random     io.Reader
	roles      ParticipantRoles
	happenings Happenings
	limiter    *actionLimiter
	votes      *voteStateCache
}

// NewFacade constructs the AskStage facade over db.
func NewFacade(db dal.DB, o Options) *Facade {
	return newFacade(db, o)
}

func newFacade(db dal.TransactionCoordinator, o Options) *Facade {
	f := &Facade{db: db, now: o.Now, random: o.Random, roles: o.Roles, happenings: o.Happenings,
		limiter: newActionLimiter(), votes: newVoteStateCache()}
	if f.now == nil {
		f.now = time.Now
	}
	if f.random == nil {
		f.random = rand.Reader
	}
	return f
}

func (f *Facade) clock() time.Time {
	return f.now().UTC()
}

// staffLevel orders the staff roles: an organiser may do what a host may, a
// host what a moderator may.
type staffLevel int

const (
	levelModerator staffLevel = iota
	levelHost
	levelOrganiser
)

func isOrganiser(c Caller) bool {
	return slices.Contains(c.SpaceRoles, SpaceRoleOwner) || slices.Contains(c.SpaceRoles, SpaceRoleAdmin)
}

// authorize is the role check of Appendix B, done before the transaction.
func (f *Facade) authorize(ctx context.Context, show dal4askstage.ShowRef, c Caller, need staffLevel) error {
	if c.UserID == "" {
		return ErrUnauthenticated
	}
	if isOrganiser(c) {
		return nil
	}
	if need == levelOrganiser || f.roles == nil {
		return ErrForbidden
	}
	roles, err := f.roles.ParticipantRoles(ctx, show.SpaceID, show.HappeningID, c.UserID)
	if err != nil {
		return err
	}
	if slices.Contains(roles, ParticipantRoleHost) {
		return nil
	}
	// A moderator must also be a contributor of the Space (D10).
	if need == levelModerator && slices.Contains(roles, ParticipantRoleModerator) && slices.Contains(c.SpaceRoles, SpaceRoleContributor) {
		return nil
	}
	return ErrForbidden
}

// actionLimiter keeps "one action a second per person" (Appendix A, Limits)
// in this instance's memory; nothing is stored.
type actionLimiter struct {
	mu      sync.Mutex
	last    map[string]time.Time
	pruneAt int
}

func newActionLimiter() *actionLimiter {
	return &actionLimiter{last: make(map[string]time.Time), pruneAt: 10000}
}

func (l *actionLimiter) allow(userID string, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if last, ok := l.last[userID]; ok && now.Sub(last) < time.Second {
		return ErrTooFast
	}
	if len(l.last) >= l.pruneAt {
		for id, at := range l.last {
			if now.Sub(at) >= time.Second {
				delete(l.last, id)
			}
		}
	}
	l.last[userID] = now
	return nil
}

func validateShow(show dal4askstage.ShowRef) error {
	if err := coretypes.ValidateSpaceID(show.SpaceID); err != nil {
		return errors.Join(ErrBadRequest, err)
	}
	if show.HappeningID == "" {
		return errors.Join(ErrBadRequest, errors.New("happeningID is required"))
	}
	return nil
}

// get reads rec and reports whether it exists. Any other error is returned,
// never swallowed.
func get(ctx context.Context, tx dal.Getter, rec record.Record) (bool, error) {
	if err := tx.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// mustGet reads a record the step needs, answering notFound when it is missing.
func mustGet(ctx context.Context, tx dal.Getter, rec record.Record, notFound error) error {
	exists, err := get(ctx, tx, rec)
	if err != nil {
		return err
	}
	if !exists {
		return notFound
	}
	return nil
}

// setAll writes whole records, in order, stopping at the first error.
func setAll(ctx context.Context, tx dal.Setter, recs ...record.Record) error {
	for _, rec := range recs {
		if err := tx.Set(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// bump raises the list version inside the step's transaction (Appendix T,
// "Bump"; rule S1). o must have been read in the same transaction; the caller
// writes o afterwards. The stamp is field-updated without being read. A
// removal (T4b, T4c) also sets removedAt to the new version.
func bump(ctx context.Context, tx dal.Updater, o *dbo4askstage.OpenDbo, now time.Time, removal bool, fields ...update.Update) error {
	o.V++
	updates := []update.Update{
		update.ByFieldName(dbo4askstage.StampFieldV, o.V),
		update.ByFieldName(dbo4askstage.StampFieldAt, now),
	}
	if removal {
		o.RemovedAt = o.V
		updates = append(updates, update.ByFieldName(dbo4askstage.StampFieldRemovedAt, o.RemovedAt))
	}
	updates = append(updates, fields...)
	return tx.Update(ctx, dal4askstage.NewStampKey(o.StampID), updates)
}

// pageOf is the closed page a question number belongs to (Appendix A).
func pageOf(number int) int {
	return (number - 1) / const4askstage.EntriesPerPage
}
