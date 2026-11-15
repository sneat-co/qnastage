package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/slugs"
)

// CreateShowRequest asks T0 to create a planning show (Sheet 1a, R4).
type CreateShowRequest struct {
	SpaceID coretypes.SpaceID
	// RequestID is made once per Create by the client, from a cryptographic
	// random generator: 16 to 64 characters. With the Space and the caller
	// it makes the show ID (R1), so a repeat finds the same show.
	RequestID   string
	Title       string
	Description string
	// Channel is optional; its platform and handle are 1 to 100 bytes.
	Channel *dbo4askstage.ShowChannel
	// Visibility is "" or "unlisted", the only one revision 14 names.
	Visibility string
	// Counters is the number of vote tallies, 10 or 200 (Appendix A). It
	// fixes the stamp's mode: listen with 10, poll with 200 (decision 3).
	Counters int
	// CallerSeconds is a caller's turn on air (Sheet C), kept in settings.
	CallerSeconds int
}

// checkRequestID checks what the show ID is made from besides the Space: the
// request ID, 16 to 64 characters.
func (r CreateShowRequest) checkRequestID() error {
	if n := utf8.RuneCountInString(r.RequestID); n < const4askstage.RequestIDMinChars || n > const4askstage.RequestIDMaxChars {
		return fmt.Errorf("%w: requestID is %d to %d characters", ErrBadRequest, const4askstage.RequestIDMinChars, const4askstage.RequestIDMaxChars)
	}
	return nil
}

// validate checks the content of a new show. A repeat is not checked: it
// returns the show its request made, whatever content it carries.
func (r CreateShowRequest) validate() error {
	if err := checkPlanText(&r.Title, &r.Description); err != nil { // the title is required: 1 to 100 bytes
		return err
	}
	if c := r.Channel; c != nil && (!within(c.Platform, const4askstage.ChannelFieldMaxBytes) || !within(c.Handle, const4askstage.ChannelFieldMaxBytes)) {
		return fmt.Errorf("%w: channel platform and handle are 1 to %d bytes", ErrBadRequest, const4askstage.ChannelFieldMaxBytes)
	}
	if r.Visibility != "" && r.Visibility != dbo4askstage.ShowVisibilityUnlisted {
		return fmt.Errorf("%w: visibility must be %q", ErrBadRequest, dbo4askstage.ShowVisibilityUnlisted)
	}
	if r.Counters != const4askstage.TalliesListen && r.Counters != const4askstage.TalliesPoll {
		return fmt.Errorf("%w: counters must be %d or %d", ErrBadRequest, const4askstage.TalliesListen, const4askstage.TalliesPoll)
	}
	if r.CallerSeconds <= 0 {
		return fmt.Errorf("%w: callerSeconds must be positive", ErrBadRequest)
	}
	return nil
}

// within reports whether s is 1 to max bytes.
func within(s string, max int) bool {
	return s != "" && len(s) <= max
}

// checkPlanText checks a title and an agenda that are given (non-nil): a
// title is 1 to 100 bytes, an agenda at most 5,000 (R1). The title is also
// the calendar entry's once the plan is dated (D1), so it must pass the
// calendar contract's own title rule as well (valid UTF-8, no leading or
// trailing whitespace): a title the calendar would refuse is refused here
// (400), not at dating.
func checkPlanText(title, description *string) error {
	if title != nil && !within(*title, const4askstage.ShowTitleMaxBytes) {
		return fmt.Errorf("%w: title is 1 to %d bytes", ErrBadRequest, const4askstage.ShowTitleMaxBytes)
	}
	if title != nil {
		if err := (calendariusmodels.EventHappeningSpec{Title: *title}).Validate(); err != nil {
			return errors.Join(ErrBadRequest, err)
		}
	}
	if description != nil && len(*description) > const4askstage.ShowDescriptionMaxBytes {
		return fmt.Errorf("%w: description is at most %d bytes", ErrBadRequest, const4askstage.ShowDescriptionMaxBytes)
	}
	return nil
}

func showSlugNamespace() slugs.Namespace {
	return slugs.Namespace{ExtensionID: const4askstage.ExtensionID, Kind: const4askstage.ShowSlugKind}
}

// CreateShow is T0 (Sheet 1a, R4), for the Space's owner or admins (R5;
// anyone else: ErrShowNotFound). The show ID is made from the request
// (ShowIDFor). One transaction:
//   - reads the show at that ID: when it exists it is returned as it is now,
//     nothing is written and created is false (a repeat, or a request ID
//     reused with other content, even content a new show would refuse:
//     "different content returns the first show");
//   - checks the content of the new show (ErrBadRequest);
//   - reads the AskStage space record and refuses the 51st create of the
//     UTC day (ErrPerDayLimit), deleted shows included (R3);
//   - reads the Space's shows in planning or scheduled (the code's name for
//     revision 14's "paid"), at most 20, and refuses at 20
//     (ErrNotStartedLimit; F6);
//   - reads the claim of a new random code, at most 5 codes in all
//     (ErrNoFreeCode after 5 clashes, nothing written);
//
// then writes the counter (or creates the space record), creates the show in
// planning with its code, and creates the code's claim. Nothing else is made:
// the controls, the list and the public note come with Publish (Sheet 1c).
func (f *Facade) CreateShow(ctx context.Context, caller Caller, req CreateShowRequest) (planned *PlannedShow, created bool, err error) {
	if err := checkSpaceID(req.SpaceID); err != nil {
		return nil, false, err
	}
	if err := f.planner(ctx, caller, req.SpaceID); err != nil {
		return nil, false, err
	}
	if err := req.checkRequestID(); err != nil {
		return nil, false, err
	}
	show := dal4askstage.ShowRef{SpaceID: req.SpaceID, ShowID: ShowIDFor(req.SpaceID, caller.UserID, req.RequestID)}
	var adm admission // one call: a transaction's retry is the same action
	var s *dbo4askstage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		created = false
		existing := new(dbo4askstage.ShowDbo)
		exists, err := get(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), existing))
		if err != nil {
			return err
		}
		if exists {
			s = existing
			return nil
		}
		if err := req.validate(); err != nil {
			return err
		}
		if err := f.admit(&adm, caller.UserID, actionToken(show, "create")); err != nil {
			return err
		}
		now := f.clock()
		space := new(dbo4askstage.SpaceDbo)
		spaceRec := record.NewRecordWithData(dal4askstage.NewSpaceRecordKey(show.SpaceID), space)
		spaceExists, err := get(ctx, tx, spaceRec)
		if err != nil {
			return err
		}
		today, count := now.Format(time.DateOnly), 1
		if c := space.ShowsCreated; c != nil && c.Day == today {
			if c.Count >= const4askstage.ShowsCreatedPerDay {
				return ErrPerDayLimit
			}
			count = c.Count + 1
		}
		notStarted, err := f.notStarted(ctx, tx, show.SpaceID)
		if err != nil {
			return err
		}
		if notStarted >= const4askstage.ShowsNotStarted {
			return ErrNotStartedLimit
		}
		code, err := f.freeCode(ctx, tx)
		if err != nil {
			return err
		}
		// Writes, after every read.
		if spaceExists {
			err = write(ctx, tx, spaceRec.Key(),
				set(today, dbo4askstage.FieldShowsCreated, dbo4askstage.FieldDay),
				set(count, dbo4askstage.FieldShowsCreated, dbo4askstage.FieldCount))
		} else {
			space.ShowsCreated = &dbo4askstage.ShowsCreated{Day: today, Count: count}
			err = tx.Insert(ctx, spaceRec)
		}
		if err != nil {
			return err
		}
		s = &dbo4askstage.ShowDbo{
			Kind:        dbo4askstage.ShowKind,
			Title:       req.Title,
			Description: req.Description,
			Channel:     req.Channel,
			Settings: dbo4askstage.ShowSettings{
				Visibility:    dbo4askstage.ShowVisibilityUnlisted,
				CallerSeconds: req.CallerSeconds,
				Counters:      req.Counters,
			},
			State:     dbo4askstage.ShowStatePlanning,
			Code:      code,
			CreatedBy: caller.UserID,
			CreatedAt: now,
		}
		if err := tx.Insert(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s)); err != nil {
			return err
		}
		if _, err := slugs.Claim(ctx, tx, showSlugNamespace(), code, showTarget(show), const4askstage.ShowSlugKind, slugs.WithClaimedBy(caller.UserID)); err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return plannedShow(show, s), created, nil
}

// notStarted counts the Space's shows not yet started, up to the limit, by
// the state index (R2): planning, then scheduled (the code's name for "paid")
// for the rest, so the two reads stop at 20 records together. Two equality
// queries, not one "in": the in-memory adapter the tests run on does not
// answer "in" over a list of values.
func (f *Facade) notStarted(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID) (int, error) {
	n := 0
	for _, state := range []string{dbo4askstage.ShowStatePlanning, dbo4askstage.ShowStateScheduled} {
		records, err := queryShows(ctx, tx, spaceID, state, const4askstage.ShowsNotStarted-n)
		if err != nil {
			return 0, err
		}
		if n += len(records); n >= const4askstage.ShowsNotStarted {
			break
		}
	}
	return n, nil
}

// queryShows reads at most limit of the Space's shows in state.
func queryShows(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, state string, limit int) ([]record.Record, error) {
	query := dal.NewQueryBuilder(dal.From(dal4askstage.NewShowsRef(spaceID))).
		WhereField(dbo4askstage.FieldState, dal.Equal, state).
		Limit(limit).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4askstage.ShowsCollection, reflect.String, new(dbo4askstage.ShowDbo))
		})
	return dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
}

// freeCode draws codes until one has no claim, reading each claim, at most 5
// (revision 14, Appendix D). A retired code's tombstone is a claim, so a
// retired code is never drawn again.
func (f *Facade) freeCode(ctx context.Context, tx dal.ReadTransaction) (string, error) {
	for range const4askstage.ShowCodeTries {
		code, err := f.randomString(const4askstage.ShowCodeAlphabet, const4askstage.ShowCodeLength)
		if err != nil {
			return "", err
		}
		_, err = slugs.Resolve(ctx, tx, showSlugNamespace(), code)
		if slugs.IsSlugNotFound(err) {
			return code, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", ErrNoFreeCode
}

// prepareForPublish makes what slices 1–4's T0 made and Publish (Sheet 1c,
// not built) will make: the public note (v = 0, scheduled, current null),
// controls and open (v = 0), and moves the show from planning to scheduled
// with its stampID. One transaction reads the show, then writes. A clash on
// the stamp ID retries with a new one, at most 5 times. No route calls it.
func (f *Facade) prepareForPublish(ctx context.Context, show dal4askstage.ShowRef) (s *dbo4askstage.ShowDbo, err error) {
	for range const4askstage.ShowCodeTries {
		if s, err = f.prepareForPublishTx(ctx, show); !record.IsAlreadyExists(err) {
			return s, err
		}
	}
	return nil, ErrTryAgain
}

func (f *Facade) prepareForPublishTx(ctx context.Context, show dal4askstage.ShowRef) (s *dbo4askstage.ShowDbo, err error) {
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s = new(dbo4askstage.ShowDbo)
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if s.State != dbo4askstage.ShowStatePlanning {
			return ErrInvalidState
		}
		stampID, err := f.newStampID()
		if err != nil {
			return err
		}
		mode := dbo4askstage.ModeListen
		if s.Settings.Counters == const4askstage.TalliesPoll {
			mode = dbo4askstage.ModePoll
		}
		stamp := &dbo4askstage.StampDbo{
			At:          f.clock(),
			State:       dbo4askstage.StampScheduled,
			Submissions: dbo4askstage.SubmissionsOpen,
			Mode:        mode,
		}
		controls := &dbo4askstage.ControlsDbo{
			Submissions: dbo4askstage.SubmissionsOpen,
			Voting:      dbo4askstage.VotingOpen,
			StampID:     stampID,
		}
		open := &dbo4askstage.OpenDbo{
			StampID:       stampID,
			NextNumber:    1,
			PageChangedAt: map[string]int{},
			StatusOf:      map[string]string{},
			Entries:       []dbo4askstage.Entry{},
		}
		if err := tx.Insert(ctx, record.NewRecordWithData(dal4askstage.NewStampKey(stampID), stamp)); err != nil {
			return err
		}
		for _, rec := range []record.Record{
			record.NewRecordWithData(dal4askstage.NewControlsKey(show), controls),
			record.NewRecordWithData(dal4askstage.NewOpenKey(show), open),
		} {
			if err := tx.Set(ctx, rec); err != nil {
				return err
			}
		}
		s.State, s.StampID = dbo4askstage.ShowStateScheduled, stampID
		return write(ctx, tx, dal4askstage.NewShowKey(show),
			set(s.State, dbo4askstage.FieldState), set(s.StampID, dbo4askstage.FieldStampID))
	})
	if err != nil {
		return nil, err
	}
	return s, nil
}

// CreateShowForTests runs T0 and then prepareForPublish, so tests reach a show
// past planning (slices 1–4's scheduled show) while Publish is not built
// (Sheet 1c). No route and no host calls it; it is exported only because the
// HTTP layer's tests live in another package. It answers the show's ref and
// its record.
func (f *Facade) CreateShowForTests(ctx context.Context, caller Caller, req CreateShowRequest) (dal4askstage.ShowRef, *dbo4askstage.ShowDbo, error) {
	planned, _, err := f.CreateShow(ctx, caller, req)
	if err != nil {
		return dal4askstage.ShowRef{}, nil, err
	}
	show := dal4askstage.ShowRef{SpaceID: req.SpaceID, ShowID: planned.ID}
	s, err := f.prepareForPublish(ctx, show)
	return show, s, err
}

var errMalformedTarget = errors.New("askstage: malformed show code target")

// readByCode reads a code's claim and then its show, in one read-only
// transaction (2 reads). A code never claimed or retired, or a claim whose
// show is gone, answers ErrShowNotFound.
func (f *Facade) readByCode(ctx context.Context, code string) (show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, err error) {
	if !validCode(code) {
		return show, nil, ErrShowNotFound
	}
	s = new(dbo4askstage.ShowDbo)
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		info, err := slugs.Resolve(ctx, tx, showSlugNamespace(), code)
		if err != nil {
			return err
		}
		if info.Tombstoned {
			return ErrShowNotFound
		}
		spaceID, showID, ok := cutTarget(info.TargetID)
		if !ok {
			return errMalformedTarget
		}
		show = dal4askstage.ShowRef{SpaceID: spaceID, ShowID: showID}
		return mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound)
	})
	if err != nil {
		if slugs.IsSlugNotFound(err) {
			err = ErrShowNotFound
		}
		return dal4askstage.ShowRef{}, nil, err
	}
	return show, s, nil
}

// ResolveCode finds the show a code names (Sheet D; Sheet 1a, R5): the claim
// and then the show, 2 reads. A code never claimed, a retired code, a missing
// show and a show in planning all answer ErrShowNotFound, the one
// unknown-code answer, for everyone (owners and admins use ShowByCode), and
// none of them is remembered. A found show past planning is kept in this
// instance's memory for 60 s from the moment its read began, which is safe
// because a show never goes back to planning; so a code retired in that time
// is still answered until it expires (Appendix D), and never for more than
// 60 s after a read that found it, however long the read took or how many
// reads overlapped.
func (f *Facade) ResolveCode(ctx context.Context, code string) (dal4askstage.ShowRef, error) {
	if kept, ok := f.codes.get(code, f.clock()); ok {
		return kept, nil
	}
	readAt := f.clock() // the memory's 60 s run from here, not from the answer
	show, s, err := f.readByCode(ctx, code)
	if err != nil {
		return dal4askstage.ShowRef{}, err
	}
	if s.State == dbo4askstage.ShowStatePlanning {
		return dal4askstage.ShowRef{}, ErrShowNotFound
	}
	f.codes.put(code, show, readAt, f.clock())
	return show, nil
}
