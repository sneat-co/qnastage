package facade4qnastage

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
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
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
	// Channel is an optional locator for the authorized draft list; never a purchase-time count.
	Channel     *dbo4qnastage.ShowChannel `json:"channel,omitempty"`
	ID          string                    `json:"id"`
	SpaceID     coretypes.SpaceID         `json:"spaceID"`
	State       string                    `json:"state"`
	Code        string                    `json:"code"`
	Slug        string                    `json:"slug,omitempty"`
	AskHandle   string                    `json:"askHandle,omitempty"`
	Title       string                    `json:"title"`
	Description string                    `json:"description"`
	// Level is the show's level (Sheet 1c, P1).
	Level     ShowLevel `json:"level"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	// PublishedAt is set once the show is published (P2), left out before.
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	// Start and DurationMinutes are a dated show's, from its calendar entry
	// (Sheet 1b, D2); both are left out while the show has no date.
	Start           *time.Time `json:"start,omitempty"`
	DurationMinutes int        `json:"durationMinutes,omitempty"`
	// Once live (L35, L36): the stream mode, when it went live and the
	// granted live minutes (for the host's countdown).
	StreamMode string `json:"streamMode,omitempty"`
	// Demo mirrors level.demo (L36).
	Demo bool `json:"demo,omitempty"`
	// DemoCaps is a live demo's caps left (L36).
	DemoCaps       *DemoCaps  `json:"demoCaps,omitempty"`
	LiveAt         *time.Time `json:"liveAt,omitempty"`
	GrantedMinutes int        `json:"grantedMinutes,omitempty"`
	// Vertical says a live show asked for the 9:16 feed; VerticalStatus is
	// "failed" (with VerticalFailedAt) once that feed stopped while the
	// main stream stays live.
	Vertical         bool       `json:"vertical,omitempty"`
	VerticalStatus   string     `json:"verticalStatus,omitempty"`
	VerticalFailedAt *time.Time `json:"verticalFailedAt,omitempty"`
	// Visibility is settings.visibility: unlisted (the default) or public
	// (AP-6d); a show stored before it existed reads as unlisted.
	Visibility string `json:"visibility"`
	// EndedAt is when an ended show ended, on the Completed list only.
	EndedAt *time.Time `json:"endedAt,omitempty"`
}

// ShowLevel is a show's level as answered: text or video, and a demo (L36).
type ShowLevel struct {
	Kind string `json:"kind"`
	Demo bool   `json:"demo,omitempty"`
}

func plannedShow(show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo) *PlannedShow {
	p := &PlannedShow{ID: show.ShowID, SpaceID: show.SpaceID, State: s.State, Code: s.Code, Slug: s.Slug,
		Title: s.Title, Description: s.Description, Level: ShowLevel{Kind: s.LevelKind(), Demo: s.IsDemo()}, Demo: s.IsDemo(),
		CreatedBy: s.CreatedBy, CreatedAt: s.CreatedAt, PublishedAt: s.PublishedAt, Visibility: visibility(s)}
	if s.State == dbo4qnastage.ShowStatePlanning && s.LevelKind() == dbo4qnastage.LevelVideo {
		p.Channel = s.Channel
	}
	if s.LiveAt != nil && s.LevelKind() == dbo4qnastage.LevelVideo {
		p.StreamMode, p.LiveAt, p.GrantedMinutes = s.StreamMode(), s.LiveAt, s.GrantedMinutes
		if st := s.Stream; st != nil {
			p.Vertical, p.VerticalStatus, p.VerticalFailedAt = st.Vertical, st.VerticalStatus, st.VerticalFailedAt
		}
	}
	return p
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
func (f *Facade) planShow(ctx context.Context, caller Caller, req ShowRequest) (dal4qnastage.ShowRef, error) {
	if err := checkSpaceID(req.SpaceID); err != nil {
		return dal4qnastage.ShowRef{}, err
	}
	if err := f.planner(ctx, caller, req.SpaceID); err != nil {
		return dal4qnastage.ShowRef{}, err
	}
	if !validShowID(req.ShowID) {
		return dal4qnastage.ShowRef{}, ErrShowNotFound
	}
	return dal4qnastage.ShowRef{SpaceID: req.SpaceID, ShowID: req.ShowID}, nil
}

// EditShowRequest changes a plan's title, agenda and/or level kind; nil
// leaves a field.
type EditShowRequest struct {
	Channel *dbo4qnastage.ShowChannel
	ShowRequest
	Title       *string
	Description *string
	Slug        *string
	// Level is text or video (Sheet 1c, P1: changed freely while planning).
	Level *string
	// Demo, when given, makes the plan a demo or not (L36); nil keeps it,
	// and a text level is never a demo.
	Demo *bool
}

// EditShow changes a planning show's title, agenda and/or level kind (R4;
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
	if c := req.Channel; c != nil && (!within(c.Platform, const4qnastage.ChannelFieldMaxBytes) || !within(c.Handle, const4qnastage.ChannelFieldMaxBytes)) {
		return nil, ErrBadRequest
	}
	if req.Channel != nil && req.Channel.ChannelID != "" {
		// channel.channelID is set only at go live, from a verified
		// videostreaming channel (stream_channels.go); a plan never sends it.
		c := *req.Channel
		c.ChannelID = ""
		req.Channel = &c
	}
	if err := checkPlanText(req.Title, req.Description); err != nil {
		return nil, err
	}
	if err := checkLevel(req.Level); err != nil {
		return nil, err
	}
	var normalizedSlug *string
	if req.Slug != nil {
		ns, err := normalizeShowSlug(*req.Slug)
		if err != nil {
			return nil, err
		}
		normalizedSlug = &ns
	}
	var s *dbo4qnastage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s = new(dbo4qnastage.ShowDbo)
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if s.State != dbo4qnastage.ShowStatePlanning {
			return ErrShowNotFound
		}
		var updates []update.Update
		renamed := req.Title != nil && *req.Title != s.Title
		if renamed {
			s.Title = *req.Title
			updates = append(updates, set(s.Title, dbo4qnastage.FieldTitle))
		}
		if req.Description != nil && *req.Description != s.Description {
			s.Description = *req.Description
			updates = append(updates, set(s.Description, dbo4qnastage.FieldDescription))
		}
		if normalizedSlug != nil && *normalizedSlug != s.Slug {
			foundRef, _, exists, err := showBySlug(ctx, tx, show.SpaceID, *normalizedSlug)
			if err != nil {
				return err
			}
			if exists && foundRef.ShowID != show.ShowID {
				return ErrShowSlugTaken
			}
			s.Slug = *normalizedSlug
			updates = append(updates, set(s.Slug, dbo4qnastage.FieldSlug))
		}
		kind := s.LevelKind()
		if req.Level != nil {
			kind = *req.Level
		}
		demo := s.IsDemo()
		if req.Demo != nil {
			demo = *req.Demo
		}
		if err := checkDemo(kind, req.Demo != nil && *req.Demo); err != nil {
			return err
		}
		demo = demo && kind == dbo4qnastage.LevelVideo
		replaceChannel := req.Channel != nil && (s.Channel == nil || *req.Channel != *s.Channel)
		if replaceChannel || kind != s.LevelKind() || demo != s.IsDemo() {
			if s.PurchaseID != "" || s.Charge != nil || (replaceChannel && kind != dbo4qnastage.LevelVideo) {
				return ErrInvalidState
			}
			// A different channel needs its own pricing and audience evidence.
			s.Level = &dbo4qnastage.ShowLevel{Kind: kind, Demo: demo}
			updates = append(updates, set(s.Level, dbo4qnastage.FieldLevel))
			if replaceChannel {
				s.Channel = req.Channel
				updates = append(updates, set(s.Channel, "channel"))
			}
		}
		if len(updates) == 0 {
			return nil
		}
		if renamed && f.showEntries != nil {
			if err := absentOK(f.showEntries.UpdateShowEntryTitle(ctx, tx, caller.UserID, show, s.Title)); err != nil {
				return err
			}
		}
		return write(ctx, tx, dal4qnastage.NewShowKey(show), updates...)
	})
	if err != nil {
		return nil, err
	}
	return plannedShow(show, s), nil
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
		s := new(dbo4qnastage.ShowDbo)
		exists, err := get(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s))
		if err != nil || !exists {
			return err
		}
		if s.State != dbo4qnastage.ShowStatePlanning {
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
		if err := tx.Delete(ctx, dal4qnastage.NewShowKey(show)); err != nil {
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
var listedStates = []string{dbo4qnastage.ShowStatePlanning, dbo4qnastage.ShowStateScheduled, dbo4qnastage.ShowStateLive}

// PlanningShows lists a Space's plans, scheduled and live shows, newest first
// (R5), as one list whose items carry their state. One equality query per
// state on the state index (3 storage reads in all, each at most 20 records:
// planning and scheduled together never exceed 20, the not-started limit; no
// step limits live shows, so they are cut at the same 20), and each show's
// date from its calendar entry (Sheet 1b, D2: +1 read per listed show; a
// failed read leaves that show's date out). A published show has no date
// while its entry is cancelled or gone, as Publish answers it.
func (f *Facade) PlanningShows(ctx context.Context, caller Caller, spaceID coretypes.SpaceID) ([]*PlannedShow, error) {
	if err := checkSpaceID(spaceID); err != nil {
		return nil, err
	}
	if err := f.planner(ctx, caller, spaceID); err != nil {
		return nil, err
	}
	var records []record.Record
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		records = records[:0]
		for _, state := range listedStates {
			found, err := queryShows(ctx, tx, spaceID, state, const4qnastage.ShowsNotStarted)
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
		data := rec.Data().(*dbo4qnastage.ShowDbo)
		p := plannedShow(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: fmt.Sprint(rec.Key().ID)}, data)
		f.withDate(ctx, p)
		shows = append(shows, p)
	}
	slices.SortFunc(shows, func(a, b *PlannedShow) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), strings.Compare(b.ID, a.ID))
	})
	return shows, nil
}

// EndedShows is Studio's Completed list: a Space's ended shows, the most
// recently ended first, at most EndedShowsListed, for its owner and admins
// (R5, as PlanningShows). One equality query on the state index, at most
// EndedShowsRead records and no order (no composite index), sorted by endedAt
// in memory, so with more ended shows than that the list is a sample of
// them. No date reads: a show that ended answers endedAt.
func (f *Facade) EndedShows(ctx context.Context, caller Caller, spaceID coretypes.SpaceID) ([]*PlannedShow, error) {
	if err := checkSpaceID(spaceID); err != nil {
		return nil, err
	}
	if err := f.planner(ctx, caller, spaceID); err != nil {
		return nil, err
	}
	var records []record.Record
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		records, err = queryShows(ctx, tx, spaceID, dbo4qnastage.ShowStateEnded, const4qnastage.EndedShowsRead)
		return err
	})
	if err != nil {
		return nil, err
	}
	shows := make([]*PlannedShow, 0, len(records))
	for _, rec := range records {
		data := rec.Data().(*dbo4qnastage.ShowDbo)
		p := plannedShow(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: fmt.Sprint(rec.Key().ID)}, data)
		p.EndedAt = data.EndedAt
		shows = append(shows, p)
	}
	slices.SortFunc(shows, func(a, b *PlannedShow) int {
		return cmp.Or(compareTimes(b.EndedAt, a.EndedAt), b.CreatedAt.Compare(a.CreatedAt), strings.Compare(b.ID, a.ID))
	})
	return shows[:min(len(shows), const4qnastage.EndedShowsListed)], nil
}

// compareTimes orders times with a missing one first (an ended show stored
// before endedAt was written sorts last when newest come first).
func compareTimes(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	}
	return a.Compare(*b)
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
	case dbo4qnastage.ShowStatePlanning, dbo4qnastage.ShowStateScheduled, dbo4qnastage.ShowStateLive, dbo4qnastage.ShowStateCancelled:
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
			logus.Errorf(ctx, "qnastage: show_by_code: the Space roles of %s could not be read: %v", show.SpaceID, err)
		}
		return nil, ErrShowNotFound
	}
	p := plannedShow(show, s)
	withDemoCaps(p, s)
	if s.State != dbo4qnastage.ShowStateCancelled { // a cancelled show has no date: its entry is cancelled with it
		f.withDate(ctx, p)
	}
	return p, nil
}
