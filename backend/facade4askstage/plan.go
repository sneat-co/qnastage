package facade4askstage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/strongo/logus"
)

// The staff steps of a planning show (Sheet 1a, R4, R5): create (T0,
// create_show.go), edit, delete, the list of a Space's plans and the show a
// code names. Only the Space's owner and admins see or change a plan; everyone
// else, and every show that is not in planning, gets ErrShowNotFound, the
// answer for a show that does not exist.

// PlannedShow is a planning show as the staff routes answer it (R5).
type PlannedShow struct {
	ID          string            `json:"id"`
	SpaceID     coretypes.SpaceID `json:"spaceID"`
	State       string            `json:"state"`
	Code        string            `json:"code"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	// Level is the show's level (Sheet 1c, P1).
	Level ShowLevel `json:"level"`
	// Languages are the show's languages, the primary first; never null,
	// empty for a show stored before languages existed ("not set").
	Languages []string  `json:"languages"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	// PublishedAt is set once the show is published (P2), left out before.
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	// Start and DurationMinutes are a dated show's, from its calendar entry
	// (Sheet 1b, D2); both are left out while the show has no date.
	Start           *time.Time `json:"start,omitempty"`
	DurationMinutes int        `json:"durationMinutes,omitempty"`
}

// ShowLevel is a show's level as answered: text or video.
type ShowLevel struct {
	Kind string `json:"kind"`
}

func plannedShow(show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) *PlannedShow {
	return &PlannedShow{ID: show.ShowID, SpaceID: show.SpaceID, State: s.State, Code: s.Code,
		Title: s.Title, Description: s.Description, Level: ShowLevel{Kind: s.LevelKind()}, Languages: s.LanguagesOrNone(),
		CreatedBy: s.CreatedBy, CreatedAt: s.CreatedAt, PublishedAt: s.PublishedAt}
}

// checkSpaceID refuses a Space ID that is not one, before any read.
func checkSpaceID(spaceID coretypes.SpaceID) error {
	if err := coretypes.ValidateSpaceID(spaceID); err != nil {
		return errors.Join(ErrBadRequest, err)
	}
	return nil
}

// planner admits the Space's owner and admins, as the SpaceRoles port answers
// them (R5). An unsigned caller, anyone else, and every caller when the port
// is not wired (fail closed) get ErrShowNotFound. The caller's own SpaceRoles
// are not used.
//
// Invariant: on the Space-addressed staff routes (create, edit, delete, the
// list and the dating steps) the role is resolved from the request's Space
// BEFORE any show read, so a failed lookup answers the same for an existing
// and a never-made show, and reads nothing. The failure is returned (a
// retryable 503 for the owner during an outage), not hidden as a 404.
// show_by_code learns the Space from the claim it read, so it hides the
// failure as the unknown code instead.
func (f *Facade) planner(ctx context.Context, caller Caller, spaceID coretypes.SpaceID) error {
	if caller.UserID == "" || f.spaceRoles == nil {
		return ErrShowNotFound
	}
	roles, err := f.spaceRoles.SpaceRoles(ctx, caller.UserID, spaceID)
	if err != nil {
		return err
	}
	if slices.Contains(roles, SpaceRoleOwner) || slices.Contains(roles, SpaceRoleAdmin) {
		return nil
	}
	return ErrShowNotFound
}

// validShowID reports whether id has the form ShowIDFor makes: "sh_" and 20
// lower-case base-32 characters. No other ID can name a show.
func validShowID(id string) bool {
	if len(id) != 23 || !strings.HasPrefix(id, "sh_") {
		return false
	}
	for _, c := range id[3:] {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz234567", c) {
			return false
		}
	}
	return true
}

// ShowRequest names one show of a Space for a staff step.
type ShowRequest struct {
	SpaceID coretypes.SpaceID
	ShowID  string
}

// planShow checks a staff step's Space ID (ErrBadRequest), the caller
// (planner) and the show ID's form (ErrShowNotFound), in that order.
func (f *Facade) planShow(ctx context.Context, caller Caller, req ShowRequest) (dal4askstage.ShowRef, error) {
	if err := checkSpaceID(req.SpaceID); err != nil {
		return dal4askstage.ShowRef{}, err
	}
	if err := f.planner(ctx, caller, req.SpaceID); err != nil {
		return dal4askstage.ShowRef{}, err
	}
	if !validShowID(req.ShowID) {
		return dal4askstage.ShowRef{}, ErrShowNotFound
	}
	return dal4askstage.ShowRef{SpaceID: req.SpaceID, ShowID: req.ShowID}, nil
}

// EditShowRequest changes a plan's title, agenda and/or level kind; nil
// leaves a field.
type EditShowRequest struct {
	ShowRequest
	Title       *string
	Description *string
	// Level is text or video (Sheet 1c, P1: changed freely while planning).
	Level *string
	// Languages replace the plan's whole list when given (non-nil), by
	// CreateShowRequest's rules; EditShow normalises them first.
	Languages []string
}

// Validate checks the fields an edit gives: the title, the agenda, the level
// kind and the languages (every rule, as on create).
func (r EditShowRequest) Validate() error {
	if err := checkPlanText(r.Title, r.Description); err != nil {
		return err
	}
	if r.Languages != nil {
		if err := checkLanguages(r.Languages); err != nil {
			return err
		}
	}
	return checkLevel(r.Level)
}

// EditShow changes a planning show's title, agenda, level kind and/or languages (R4;
// Sheet 1c, A). One transaction reads the show (1 read), checks it is in
// planning, and writes the fields that changed (1 write, none when nothing
// changed). The level is fixed at Publish: a published show is not a plan,
// and gets ErrShowNotFound like every show past planning. A changed
// title is also the calendar entry's, when the plan has one (Sheet 1b,
// "Rename"): the port copies it after the show's read and before its write.
func (f *Facade) EditShow(ctx context.Context, caller Caller, req EditShowRequest) (*PlannedShow, error) {
	show, err := f.planShow(ctx, caller, req.ShowRequest)
	if err != nil {
		return nil, err
	}
	req.Languages = dbo4askstage.NormalizeShowLanguages(req.Languages)
	if err := req.Validate(); err != nil {
		return nil, err
	}
	var s *dbo4askstage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s = new(dbo4askstage.ShowDbo)
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if s.State != dbo4askstage.ShowStatePlanning {
			return ErrShowNotFound
		}
		var updates []update.Update
		renamed := req.Title != nil && *req.Title != s.Title
		if renamed {
			s.Title = *req.Title
			updates = append(updates, set(s.Title, dbo4askstage.FieldTitle))
		}
		if req.Description != nil && *req.Description != s.Description {
			s.Description = *req.Description
			updates = append(updates, set(s.Description, dbo4askstage.FieldDescription))
		}
		if req.Level != nil && *req.Level != s.LevelKind() {
			s.Level = &dbo4askstage.ShowLevel{Kind: *req.Level}
			updates = append(updates, set(s.Level.Kind, dbo4askstage.FieldLevel, dbo4askstage.FieldKind))
		}
		if req.Languages != nil && !slices.Equal(req.Languages, s.Languages) {
			s.Languages = req.Languages
			updates = append(updates, set(s.Languages, dbo4askstage.FieldLanguages))
		}
		if len(updates) == 0 {
			return nil
		}
		if renamed && f.showEntries != nil {
			if err := absentOK(f.showEntries.UpdateShowEntryTitle(ctx, tx, caller.UserID, show, s.Title)); err != nil {
				return err
			}
		}
		return writeShow(ctx, tx, show, s, updates...)
	})
	if err != nil {
		return nil, err
	}
	return plannedShow(show, s), nil
}

// writeShow writes a show's changed fields after the edited record's
// Validate. A show stored before languages existed has none (nil) and is
// edited without them until an edit sets them (no migration).
func writeShow(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, updates ...update.Update) error {
	if s.Languages != nil {
		if err := s.Validate(); err != nil {
			return errors.Join(ErrBadRequest, err)
		}
	}
	return write(ctx, tx, dal4askstage.NewShowKey(show), updates...)
}

// DeleteShow deletes a planning show (R4, F7). One transaction reads the show
// and its code's claim (2 reads), checks the show is in planning and has no
// charge, deletes it and retires its code with the slug package's tombstone
// ("retired codes count as used"). A claim that is missing, already retired
// or names another show (a fault) gets no tombstone; the show is still
// deleted. A show already gone answers success, so a repeat does too. A dated
// plan's calendar entry is deleted in the same transaction (Sheet 1b, D3),
// after the two reads and before the show's delete; an undated plan has none.
func (f *Facade) DeleteShow(ctx context.Context, caller Caller, req ShowRequest) error {
	show, err := f.planShow(ctx, caller, req)
	if err != nil {
		return err
	}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s := new(dbo4askstage.ShowDbo)
		exists, err := get(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s))
		if err != nil || !exists {
			return err
		}
		if s.State != dbo4askstage.ShowStatePlanning {
			return ErrShowNotFound
		}
		if s.Charge != nil {
			return ErrInvalidState // Sheet 1c designs delete for a show with a charge
		}
		info, err := slugs.Resolve(ctx, tx, showSlugNamespace(), s.Code)
		if err != nil && !slugs.IsSlugNotFound(err) {
			return err
		}
		retire := err == nil && !info.Tombstoned && info.TargetID == showTarget(show)
		if f.showEntries != nil {
			if err := absentOK(f.showEntries.DeleteShowEntry(ctx, tx, caller.UserID, show)); err != nil {
				return err
			}
		}
		if err := tx.Delete(ctx, dal4askstage.NewShowKey(show)); err != nil {
			return err
		}
		if retire {
			return slugs.Release(ctx, tx, showSlugNamespace(), s.Code)
		}
		return nil
	})
}

// listedStates are the states PlanningShows lists, each by its own equality
// query on the state index (R2): the shows an organiser can still act on.
// Cancelled and ended shows are not listed (docs/slice9-plan.md).
var listedStates = []string{dbo4askstage.ShowStatePlanning, dbo4askstage.ShowStateScheduled, dbo4askstage.ShowStateLive}

// PlanningShows lists a Space's plans, scheduled and live shows, newest first
// (R5), as one list whose items carry their state. One equality query per
// state on the state index (3 storage reads in all, each at most 20 records:
// planning and scheduled together never exceed 20, the not-started limit; no
// step limits live shows, so they are cut at the same 20), and each show's
// date from its calendar entry (Sheet 1b, D2: +1 read per listed show; a
// failed read leaves that show's date out). A published show has no date
// while its entry is cancelled or gone, as Publish answers it.
func (f *Facade) PlanningShows(ctx context.Context, caller Caller, spaceID coretypes.SpaceID) ([]*PlannedShow, error) {
	return f.PlanningShowsInLanguage(ctx, caller, spaceID, "")
}

// PlanningShowsInLanguage is PlanningShows with an optional language filter
// (the owner, 2026-11-16): language "" lists every show; a code (any case)
// lists only the shows whose languages hold it, and a show stored before
// languages existed holds none. An unknown code is ErrBadRequest, checked
// after the caller. The filter runs in memory over the bounded result (at
// most 20 per state), before the calendar reads, so a filtered-out show
// costs none; no query or index changes (docs/slice10-plan.md).
func (f *Facade) PlanningShowsInLanguage(ctx context.Context, caller Caller, spaceID coretypes.SpaceID, language string) ([]*PlannedShow, error) {
	if err := checkSpaceID(spaceID); err != nil {
		return nil, err
	}
	if err := f.planner(ctx, caller, spaceID); err != nil {
		return nil, err
	}
	language = strings.ToLower(language)
	if language != "" {
		if err := dbo4askstage.ValidateShowLanguage(language); err != nil {
			return nil, errors.Join(ErrBadRequest, err)
		}
	}
	var records []record.Record
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		records = records[:0]
		for _, state := range listedStates {
			found, err := queryShows(ctx, tx, spaceID, state, const4askstage.ShowsNotStarted)
			if err != nil {
				return err
			}
			records = append(records, found...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	shows := make([]*PlannedShow, 0, len(records))
	for _, rec := range records {
		s := rec.Data().(*dbo4askstage.ShowDbo)
		if language != "" && !s.HasLanguage(language) {
			continue
		}
		p := plannedShow(dal4askstage.ShowRef{SpaceID: spaceID, ShowID: fmt.Sprint(rec.Key().ID)}, s)
		f.withDate(ctx, p)
		shows = append(shows, p)
	}
	slices.SortFunc(shows, func(a, b *PlannedShow) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), strings.Compare(b.ID, a.ID))
	})
	return shows, nil
}

// ShowByCode is the organiser page's data (R5): the show a code names, in
// state planning, scheduled, live or cancelled, for an owner or admin of the
// Space its claim names. It reads the claim and the show (2 reads, never the
// instance memory) and then checks the caller, and reads the date from the
// show's calendar entry (Sheet 1b, D2; 1 more read; none for a cancelled
// show, which has no date). Anyone else, a caller whose roles cannot be read
// (logged), and a show in any other state (ended, or a state this route does not know) get ErrShowNotFound; the state is checked first, so those cost no role lookup.
func (f *Facade) ShowByCode(ctx context.Context, caller Caller, code string) (*PlannedShow, error) {
	if caller.UserID == "" {
		return nil, ErrShowNotFound
	}
	show, s, err := f.readByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	switch s.State {
	case dbo4askstage.ShowStatePlanning, dbo4askstage.ShowStateScheduled, dbo4askstage.ShowStateLive, dbo4askstage.ShowStateCancelled:
	default:
		// Ended, or a state this route does not answer: the unknown code's
		// answer for everyone, so the role lookup is not paid (nor its
		// failure logged).
		return nil, ErrShowNotFound
	}
	if err := f.planner(ctx, caller, show.SpaceID); err != nil {
		if !errors.Is(err, ErrShowNotFound) {
			// The Space is known only from the claim, so a failed role lookup
			// answers as an unknown code does: a 503 here would tell a
			// stranger that the code names a show.
			logus.Errorf(ctx, "askstage: show_by_code: the Space roles of %s could not be read: %v", show.SpaceID, err)
		}
		return nil, ErrShowNotFound
	}
	p := plannedShow(show, s)
	if s.State != dbo4askstage.ShowStateCancelled { // a cancelled show has no date: its entry is cancelled with it
		f.withDate(ctx, p)
	}
	return p, nil
}
