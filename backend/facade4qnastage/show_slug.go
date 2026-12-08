package facade4qnastage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/strongo/logus"
)

const (
	minShowSlugBytes  = 2
	maxShowSlugBytes  = 60
	maxAutoSlugSuffix = 50

	AskShowTargetLive       = "live"
	AskShowTargetNext       = "next"
	AskShowStatusFound      = "found"
	AskShowStatusNoLive     = "no_live_show"
	AskShowStatusNoUpcoming = "no_upcoming_show"
)

// ErrShowSlugTaken is returned when another show on the same Ask page already uses that URL slug.
var ErrShowSlugTaken = errors.New("qnastage: show URL slug unavailable")

func isReservedShowSlug(slug string) bool {
	switch slug {
	case AskShowTargetLive, AskShowTargetNext, "q", "new", "new-show", "edit", "shows", "profile", "settings", "channels", "questions":
		return true
	default:
		return false
	}
}

// normalizeShowSlug normalizes and validates a show's URL slug under /ask/{handle}/{slug}.
func normalizeShowSlug(raw string) (string, error) {
	s := slugs.Normalize(raw)
	if len(s) < minShowSlugBytes || len(s) > maxShowSlugBytes || isReservedShowSlug(s) {
		return "", fmt.Errorf("%w: slug must be %d to %d URL-safe characters and not a reserved path", ErrBadRequest, minShowSlugBytes, maxShowSlugBytes)
	}
	return s, nil
}

// showBySlug finds one show of spaceID with the exact slug (single-field index, 1 read).
func showBySlug(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, slug string) (dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo, bool, error) {
	query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewShowsRef(spaceID))).
		WhereField(dbo4qnastage.FieldSlug, dal.Equal, slug).
		Limit(1).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4qnastage.ShowsCollection, reflect.String, new(dbo4qnastage.ShowDbo))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
	if err != nil {
		return dal4qnastage.ShowRef{}, nil, false, err
	}
	if len(records) == 0 {
		return dal4qnastage.ShowRef{}, nil, false, nil
	}
	rec := records[0]
	return dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: fmt.Sprint(rec.Key().ID)}, rec.Data().(*dbo4qnastage.ShowDbo), true, nil
}

// freeShowSlug picks base, or base-2..base-50 when base is already taken on spaceID.
func freeShowSlug(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, base string) (string, error) {
	for i := 1; i <= maxAutoSlugSuffix; i++ {
		candidate := base
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d", base, i)
		}
		_, _, exists, err := showBySlug(ctx, tx, spaceID, candidate)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
	return "", ErrShowSlugTaken
}

// readSpaceAskHandle reads a Space's published Ask handle, returning "" when unset or unpublished.
func readSpaceAskHandle(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID) (string, error) {
	space, _, exists, err := readSpaceRecord(ctx, tx, spaceID)
	if err != nil || !exists || space.AskPage == nil || space.AskPage.PublishedAt.IsZero() {
		return "", err
	}
	if space.AskPage.Handle == teamAskHandle {
		return canonicalTeamAskHandle, nil
	}
	return space.AskPage.Handle, nil
}

// AskShowResolution is GET ask/{handle}/{slug}'s public response (never carries a Space ID).
type AskShowResolution struct {
	Handle string      `json:"handle"`
	Target string      `json:"target"`
	Status string      `json:"status"`
	Show   *PublicShow `json:"show,omitempty"`
}

// StudioAskPageState is GET studio_ask_page?handle='s signed-in owner/admin response.
type StudioAskPageState struct {
	SpaceID  coretypes.SpaceID         `json:"spaceID"`
	AskPage  *dbo4qnastage.AskPage     `json:"askPage"`
	Channels []dbo4qnastage.PageChannel `json:"channels"`
}

// AskQuestionPath is a question page's canonical path under /ask/{handle}/{showSlug}.
func AskQuestionPath(handle, showSlug, questionID, qSlug string) string {
	p := "/ask/" + handle + "/" + showSlug + "/q/" + questionID
	if qSlug != "" {
		p += "/" + qSlug
	}
	return p
}

// ReadStudioAskPage resolves an Ask handle to its Space for an authenticated owner/admin.
func (f *Facade) ReadStudioAskPage(ctx context.Context, caller Caller, rawHandle string) (StudioAskPageState, error) {
	if !caller.FullSignIn || caller.UserID == "" {
		return StudioAskPageState{}, ErrUnauthenticated
	}
	handle := slugs.Normalize(rawHandle)
	var out StudioAskPageState
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		spaceID, err := f.resolveAskPage(ctx, tx, handle, false)
		if err != nil {
			return err
		}
		if err := askPageManager(ctx, tx, spaceID, caller.UserID); err != nil {
			return err
		}
		space, _, exists, err := readSpaceRecord(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		out = StudioAskPageState{SpaceID: spaceID, Channels: []dbo4qnastage.PageChannel{}}
		if exists {
			out.AskPage = space.AskPage
			if len(space.PageChannels) > 0 {
				out.Channels = append([]dbo4qnastage.PageChannel(nil), space.PageChannels...)
			}
		}
		return nil
	})
	if err != nil {
		return StudioAskPageState{}, err
	}
	return out, nil
}

// StudioShowBySlug resolves a planning/scheduled/live/cancelled show by (handle, slug) for its owner/admin.
func (f *Facade) StudioShowBySlug(ctx context.Context, caller Caller, rawHandle, rawSlug string) (*PlannedShow, error) {
	if caller.UserID == "" {
		return nil, ErrShowNotFound
	}
	handle := slugs.Normalize(rawHandle)
	slug, err := normalizeShowSlug(rawSlug)
	if err != nil {
		return nil, ErrShowNotFound
	}
	var ref dal4qnastage.ShowRef
	var s *dbo4qnastage.ShowDbo
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		spaceID, err := f.resolveAskPage(ctx, tx, handle, false)
		if err != nil {
			if errors.Is(err, ErrAskPageNotFound) {
				return ErrShowNotFound
			}
			return err
		}
		foundRef, foundShow, ok, err := showBySlug(ctx, tx, spaceID, slug)
		if err != nil {
			return err
		}
		if !ok {
			return ErrShowNotFound
		}
		ref, s = foundRef, foundShow
		return nil
	})
	if err != nil {
		return nil, err
	}
	switch s.State {
	case dbo4qnastage.ShowStatePlanning, dbo4qnastage.ShowStateScheduled, dbo4qnastage.ShowStateLive, dbo4qnastage.ShowStateCancelled:
	default:
		return nil, ErrShowNotFound
	}
	if err := f.planner(ctx, caller, ref.SpaceID); err != nil {
		if !errors.Is(err, ErrShowNotFound) {
			logus.Errorf(ctx, "qnastage: studio_show_by_slug: the Space roles of %s could not be read: %v", ref.SpaceID, err)
		}
		return nil, ErrShowNotFound
	}
	p := plannedShow(ref, s)
	p.AskHandle = handle
	withDemoCaps(p, s)
	if s.State != dbo4qnastage.ShowStateCancelled {
		f.withDate(ctx, p)
	}
	return p, nil
}

// PublicAskShow resolves /ask/{handle}/{target} publicly, supporting "live", "next", or an exact show slug.
func (f *Facade) PublicAskShow(ctx context.Context, rawHandle, rawTarget string) (*AskShowResolution, error) {
	handle := slugs.Normalize(rawHandle)
	target := slugs.Normalize(rawTarget)
	switch target {
	case AskShowTargetLive:
		return f.resolveAskLiveShow(ctx, handle)
	case AskShowTargetNext:
		return f.resolveAskNextShow(ctx, handle)
	}
	slug, err := normalizeShowSlug(target)
	if err != nil {
		return nil, ErrShowNotFound
	}
	var found *dbo4qnastage.ShowDbo
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		spaceID, err := f.resolveAskPage(ctx, tx, handle, true)
		if err != nil {
			return err
		}
		_, s, ok, err := showBySlug(ctx, tx, spaceID, slug)
		if err != nil {
			return err
		}
		if !ok || s.State == dbo4qnastage.ShowStatePlanning {
			return ErrShowNotFound
		}
		found = s
		return nil
	})
	if err != nil {
		return nil, err
	}
	ps := publicShowWithAsk(found, handle)
	return &AskShowResolution{Handle: handle, Target: slug, Status: AskShowStatusFound, Show: &ps}, nil
}

func (f *Facade) resolveAskLiveShow(ctx context.Context, handle string) (*AskShowResolution, error) {
	var candidates []record.Record
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		spaceID, err := f.resolveAskPage(ctx, tx, handle, true)
		if err != nil {
			return err
		}
		candidates, err = queryShows(ctx, tx, spaceID, dbo4qnastage.ShowStateLive, const4qnastage.ShowsNotStarted)
		return err
	})
	if err != nil {
		return nil, err
	}
	var live []record.Record
	for _, rec := range candidates {
		s := rec.Data().(*dbo4qnastage.ShowDbo)
		if s.IsPublic() && s.Slug != "" {
			live = append(live, rec)
		}
	}
	if len(live) == 0 {
		return &AskShowResolution{Handle: handle, Target: AskShowTargetLive, Status: AskShowStatusNoLive}, nil
	}
	slices.SortFunc(live, func(a, b record.Record) int {
		sa, sb := a.Data().(*dbo4qnastage.ShowDbo), b.Data().(*dbo4qnastage.ShowDbo)
		return cmp.Or(compareTimes(sb.LiveAt, sa.LiveAt), sb.CreatedAt.Compare(sa.CreatedAt), strings.Compare(fmt.Sprint(b.Key().ID), fmt.Sprint(a.Key().ID)))
	})
	ps := publicShowWithAsk(live[0].Data().(*dbo4qnastage.ShowDbo), handle)
	return &AskShowResolution{Handle: handle, Target: AskShowTargetLive, Status: AskShowStatusFound, Show: &ps}, nil
}

func (f *Facade) resolveAskNextShow(ctx context.Context, handle string) (*AskShowResolution, error) {
	var spaceID coretypes.SpaceID
	var candidates []record.Record
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		spaceID, err = f.resolveAskPage(ctx, tx, handle, true)
		if err != nil {
			return err
		}
		candidates, err = queryShows(ctx, tx, spaceID, dbo4qnastage.ShowStateScheduled, const4qnastage.ShowsNotStarted)
		return err
	})
	if err != nil {
		return nil, err
	}
	type scheduledEntry struct {
		show  *dbo4qnastage.ShowDbo
		id    string
		start *time.Time
	}
	var upcoming []scheduledEntry
	now := f.clock()
	for _, rec := range candidates {
		s := rec.Data().(*dbo4qnastage.ShowDbo)
		if !s.IsPublic() || s.Slug == "" {
			continue
		}
		id := fmt.Sprint(rec.Key().ID)
		p := plannedShow(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: id}, s)
		f.withDate(ctx, p)
		upcoming = append(upcoming, scheduledEntry{show: s, id: id, start: p.Start})
	}
	if len(upcoming) == 0 {
		return &AskShowResolution{Handle: handle, Target: AskShowTargetNext, Status: AskShowStatusNoUpcoming}, nil
	}
	slices.SortFunc(upcoming, func(a, b scheduledEntry) int {
		aFuture := a.start != nil && !a.start.Before(now)
		bFuture := b.start != nil && !b.start.Before(now)
		if aFuture != bFuture {
			if aFuture {
				return -1
			}
			return 1
		}
		if a.start != nil && b.start != nil {
			if aFuture {
				return cmp.Or(a.start.Compare(*b.start), a.show.CreatedAt.Compare(b.show.CreatedAt), strings.Compare(a.id, b.id))
			}
			return cmp.Or(b.start.Compare(*a.start), b.show.CreatedAt.Compare(a.show.CreatedAt), strings.Compare(b.id, a.id))
		}
		if a.start != nil {
			return -1
		}
		if b.start != nil {
			return 1
		}
		return cmp.Or(a.show.CreatedAt.Compare(b.show.CreatedAt), strings.Compare(a.id, b.id))
	})
	ps := publicShowWithAsk(upcoming[0].show, handle)
	return &AskShowResolution{Handle: handle, Target: AskShowTargetNext, Status: AskShowStatusFound, Show: &ps}, nil
}

// PublicAskQuestionPage resolves /ask/{handle}/{slug}/q/{questionID} for an aired question of a public show.
func (f *Facade) PublicAskQuestionPage(ctx context.Context, rawHandle, rawSlug, questionID string) (*PublicPageAnswer, error) {
	if !validQuestionID(questionID) {
		return nil, ErrQuestionNotFound
	}
	handle := slugs.Normalize(rawHandle)
	slug, err := normalizeShowSlug(rawSlug)
	if err != nil {
		return nil, ErrShowNotFound
	}
	var show dal4qnastage.ShowRef
	var s *dbo4qnastage.ShowDbo
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		spaceID, err := f.resolveAskPage(ctx, tx, handle, true)
		if err != nil {
			return err
		}
		foundRef, foundShow, ok, err := showBySlug(ctx, tx, spaceID, slug)
		if err != nil {
			return err
		}
		if !ok {
			return ErrShowNotFound
		}
		show, s = foundRef, foundShow
		return nil
	})
	if err != nil {
		return nil, err
	}
	return f.publicQuestionForShow(ctx, show, s, questionID, handle)
}
