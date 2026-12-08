package facade4qnastage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/strongo/logus"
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
	// Slug is the optional human-friendly show URL segment under /ask/{handle}/{slug};
	// left empty it defaults to YYYY-MM-DD (auto-suffixed on collision within the Space).
	Slug string
	// Channel is optional; its platform and handle are 1 to 100 bytes.
	Channel *dbo4qnastage.ShowChannel
	// Visibility is "" (unlisted), "unlisted" or "public" (AP-6d).
	Visibility string
	// Counters is the audience choice, the number of vote tallies (Appendix
	// A): 10 ("small") or 200 ("large"); nil takes "small" (Sheet 1c, P3). It
	// fixes the stamp's mode at Publish: listen with 10, poll with 200
	// (decision 3).
	Counters *int
	// CallerSeconds is a caller's turn on air (Sheet C), kept in settings:
	// required and positive (P3: "required today").
	CallerSeconds int
	// Level is the show's level kind, text or video (Sheet 1c, P1); nil
	// takes text, a new plan's level (T-1).
	Level *string
	// Demo makes a video plan a demo show (L36); refused with a text level.
	Demo bool
	// ReferralCodes are the public referral codes the creator's browser kept
	// (at most MaxReferralCodes; referral.go). Optional.
	ReferralCodes ReferralCodes
}

// counters is the audience choice asked for, or "small".
func (r CreateShowRequest) counters() int {
	if r.Counters == nil {
		return const4qnastage.TalliesListen
	}
	return *r.Counters
}

// level is the level kind asked for, or text.
func (r CreateShowRequest) level() string {
	if r.Level == nil {
		return dbo4qnastage.LevelText
	}
	return *r.Level
}

// checkLevel refuses a level kind that is neither text nor video (P1).
func checkLevel(kind *string) error {
	if kind != nil && *kind != dbo4qnastage.LevelText && *kind != dbo4qnastage.LevelVideo {
		return fmt.Errorf("%w: level.kind must be %q or %q", ErrBadRequest, dbo4qnastage.LevelText, dbo4qnastage.LevelVideo)
	}
	return nil
}

// checkRequestID checks what the show ID is made from besides the Space: the
// request ID, 16 to 64 characters.
func (r CreateShowRequest) checkRequestID() error {
	if n := utf8.RuneCountInString(r.RequestID); n < const4qnastage.RequestIDMinChars || n > const4qnastage.RequestIDMaxChars {
		return fmt.Errorf("%w: requestID is %d to %d characters", ErrBadRequest, const4qnastage.RequestIDMinChars, const4qnastage.RequestIDMaxChars)
	}
	return nil
}

// validate checks the content of a new show. A repeat is not checked: it
// returns the show its request made, whatever content it carries.
func (r CreateShowRequest) validate() error {
	if err := checkPlanText(&r.Title, &r.Description); err != nil { // the title is required: 1 to 100 bytes
		return err
	}
	if r.Slug != "" {
		if _, err := normalizeShowSlug(r.Slug); err != nil {
			return err
		}
	}
	if c := r.Channel; c != nil && (!within(c.Platform, const4qnastage.ChannelFieldMaxBytes) || !within(c.Handle, const4qnastage.ChannelFieldMaxBytes)) {
		return fmt.Errorf("%w: channel platform and handle are 1 to %d bytes", ErrBadRequest, const4qnastage.ChannelFieldMaxBytes)
	}
	if r.Visibility != "" && !dbo4qnastage.ValidVisibility(r.Visibility) {
		return fmt.Errorf("%w: visibility must be %q or %q", ErrBadRequest, dbo4qnastage.ShowVisibilityUnlisted, dbo4qnastage.ShowVisibilityPublic)
	}
	if n := r.counters(); n != const4qnastage.TalliesListen && n != const4qnastage.TalliesPoll {
		return fmt.Errorf("%w: counters must be %d or %d", ErrBadRequest, const4qnastage.TalliesListen, const4qnastage.TalliesPoll)
	}
	if r.CallerSeconds <= 0 {
		return fmt.Errorf("%w: callerSeconds must be positive", ErrBadRequest)
	}
	if err := r.ReferralCodes.Validate(); err != nil {
		return err
	}
	if err := checkLevel(r.Level); err != nil {
		return err
	}
	return checkDemo(r.level(), r.Demo)
}

// checkDemo refuses a demo that is not a video show (L36).
func checkDemo(kind string, demo bool) error {
	if demo && kind != dbo4qnastage.LevelVideo {
		return fmt.Errorf("%w: a demo is a video show", ErrBadRequest)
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
	if title != nil && !within(*title, const4qnastage.ShowTitleMaxBytes) {
		return fmt.Errorf("%w: title is 1 to %d bytes", ErrBadRequest, const4qnastage.ShowTitleMaxBytes)
	}
	if title != nil {
		if err := (calendariusmodels.EventHappeningSpec{Title: *title}).Validate(); err != nil {
			return errors.Join(ErrBadRequest, err)
		}
	}
	if description != nil && len(*description) > const4qnastage.ShowDescriptionMaxBytes {
		return fmt.Errorf("%w: description is at most %d bytes", ErrBadRequest, const4qnastage.ShowDescriptionMaxBytes)
	}
	return nil
}

func showSlugNamespace() slugs.Namespace {
	return slugs.Namespace{ExtensionID: const4qnastage.ExtensionID, Kind: const4qnastage.ShowSlugKind}
}

var errReferralTransaction = errors.New("optional referral work aborted show transaction")

// CreateShow is T0 (Sheet 1a, R4), for the Space's owner or admins (R5;
// anyone else: ErrShowNotFound). The show ID is made from the request
// (ShowIDFor). One transaction:
//   - reads the show at that ID: when it exists it is returned as it is now,
//     nothing is written and created is false (a repeat, or a request ID
//     reused with other content, even content a new show would refuse:
//     "different content returns the first show");
//   - checks the content of the new show (ErrBadRequest);
//   - reads the QnAStage space record and refuses the 51st create of the
//     UTC day (ErrPerDayLimit), deleted shows included (R3);
//   - reads the Space's shows in planning or scheduled (the code's name for
//     revision 14's "paid"), at most 20, and refuses at 20
//     (ErrNotStartedLimit; F6);
//   - reads the claim of a new random code, at most 5 codes in all
//     (ErrNoFreeCode after 5 clashes, nothing written);
//   - with the Referrals port, lets it read what fixes the creator's
//     referrer at their first new show (referral.go);
//
// then writes the counter (or creates the space record), creates the show in
// planning with its code and its level (Sheet 1c, A: text unless asked), and
// creates the code's claim, then the port's referral write if any. If the
// referral prepare or writer fails, the transaction aborts and show creation
// is retried once without referral work. Other transaction failures retain
// their usual behavior. The controls, the list and the public note come
// with Publish (publish.go).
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
	if req.Channel != nil && req.Channel.ChannelID != "" {
		// channel.channelID is set only at go live, from a verified
		// videostreaming channel (stream_channels.go); a plan never stores it.
		c := *req.Channel
		c.ChannelID = ""
		req.Channel = &c
	}
	show := dal4qnastage.ShowRef{SpaceID: req.SpaceID, ShowID: ShowIDFor(req.SpaceID, caller.UserID, req.RequestID)}
	var adm admission // one call: a transaction's retry is the same action
	var s *dbo4qnastage.ShowDbo
	withReferral := true
	create := func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		created = false
		existing := new(dbo4qnastage.ShowDbo)
		exists, err := get(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), existing))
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
		space := new(dbo4qnastage.SpaceDbo)
		spaceRec := record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(show.SpaceID), space)
		spaceExists, err := get(ctx, tx, spaceRec)
		if err != nil {
			return err
		}
		today, count := now.Format(time.DateOnly), 1
		if c := space.ShowsCreated; c != nil && c.Day == today {
			if c.Count >= const4qnastage.ShowsCreatedPerDay {
				return ErrPerDayLimit
			}
			count = c.Count + 1
		}
		notStarted, err := f.notStarted(ctx, tx, show.SpaceID)
		if err != nil {
			return err
		}
		if notStarted >= const4qnastage.ShowsNotStarted {
			return ErrNotStartedLimit
		}
		code, err := f.freeCode(ctx, tx)
		if err != nil {
			return err
		}
		var showSlug string
		if req.Slug != "" {
			normalized, _ := normalizeShowSlug(req.Slug)
			_, _, slugExists, err := showBySlug(ctx, tx, show.SpaceID, normalized)
			if err != nil {
				return err
			}
			if slugExists {
				return ErrShowSlugTaken
			}
			showSlug = normalized
		} else {
			showSlug, err = freeShowSlug(ctx, tx, show.SpaceID, today)
			if err != nil {
				return err
			}
		}
		// The creator's first new show fixes their referrer (referral.go).
		var writeReferral ReferralWriter
		if withReferral {
			writeReferral, err = f.prepareReferral(ctx, tx, caller.UserID, req.ReferralCodes, now)
			if err != nil {
				return errors.Join(errReferralTransaction, err)
			}
		}
		// Writes, after every read.
		if spaceExists {
			err = write(ctx, tx, spaceRec.Key(),
				set(today, dbo4qnastage.FieldShowsCreated, dbo4qnastage.FieldDay),
				set(count, dbo4qnastage.FieldShowsCreated, dbo4qnastage.FieldCount))
		} else {
			space.ShowsCreated = &dbo4qnastage.ShowsCreated{Day: today, Count: count}
			err = tx.Insert(ctx, spaceRec)
		}
		if err != nil {
			return err
		}
		s = &dbo4qnastage.ShowDbo{
			Kind:        dbo4qnastage.ShowKind,
			Title:       req.Title,
			Description: req.Description,
			Channel:     req.Channel,
			Settings: dbo4qnastage.ShowSettings{
				Visibility:    cmp.Or(req.Visibility, dbo4qnastage.ShowVisibilityUnlisted),
				CallerSeconds: req.CallerSeconds,
				Counters:      req.counters(),
			},
			Level:     &dbo4qnastage.ShowLevel{Kind: req.level(), Demo: req.Demo},
			State:     dbo4qnastage.ShowStatePlanning,
			Code:      code,
			Slug:      showSlug,
			CreatedBy: caller.UserID,
			CreatedAt: now,
		}
		if err := tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s)); err != nil {
			return err
		}
		if _, err := slugs.Claim(ctx, tx, showSlugNamespace(), code, showTarget(show), const4qnastage.ShowSlugKind, slugs.WithClaimedBy(caller.UserID)); err != nil {
			return err
		}
		if writeReferral != nil {
			if err := writeReferral(ctx, tx); err != nil {
				return errors.Join(errReferralTransaction, err)
			}
		}
		created = true
		return nil
	}
	err = f.db.RunReadwriteTransaction(ctx, create)
	if errors.Is(err, errReferralTransaction) {
		withReferral = false
		logus.Warningf(ctx, "qnastage: retrying show creation after optional referral transaction failed")
		err = f.db.RunReadwriteTransaction(ctx, create)
	}
	if err != nil {
		return nil, false, err
	}
	return plannedShow(show, s), created, nil
}

// notStarted counts the Space's shows not yet started, up to the limit, by
// the state index (R2): planning, then scheduled (the code's name for "paid"),
// then live (Sheet 1d, C-3: live shows count inside the same limit, going
// live changes no count), for the rest, so the reads stop at 20 records
// together. Three equality queries, not one "in": the in-memory adapter the
// tests run on does not answer "in" over a list of values.
func (f *Facade) notStarted(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID) (int, error) {
	n := 0
	for _, state := range []string{dbo4qnastage.ShowStatePlanning, dbo4qnastage.ShowStateScheduled, dbo4qnastage.ShowStateLive} {
		records, err := queryShows(ctx, tx, spaceID, state, const4qnastage.ShowsNotStarted-n)
		if err != nil {
			return 0, err
		}
		if n += len(records); n >= const4qnastage.ShowsNotStarted {
			break
		}
	}
	return n, nil
}

// queryShows reads at most limit of the Space's shows in state.
func queryShows(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, state string, limit int) ([]record.Record, error) {
	query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewShowsRef(spaceID))).
		WhereField(dbo4qnastage.FieldState, dal.Equal, state).
		Limit(limit).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4qnastage.ShowsCollection, reflect.String, new(dbo4qnastage.ShowDbo))
		})
	return dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
}

// freeCode draws codes until one has no claim, reading each claim, at most 5
// (revision 14, Appendix D). A retired code's tombstone is a claim, so a
// retired code is never drawn again.
func (f *Facade) freeCode(ctx context.Context, tx dal.ReadTransaction) (string, error) {
	for range const4qnastage.ShowCodeTries {
		code, err := f.randomString(const4qnastage.ShowCodeAlphabet, const4qnastage.ShowCodeLength)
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

var errMalformedTarget = errors.New("qnastage: malformed show code target")

// readByCode reads a code's claim and then its show, in one read-only
// transaction (2 reads). A code never claimed or retired, or a claim whose
// show is gone, answers ErrShowNotFound.
func (f *Facade) readByCode(ctx context.Context, code string) (show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo, err error) {
	if !validCode(code) {
		return show, nil, ErrShowNotFound
	}
	s = new(dbo4qnastage.ShowDbo)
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
		show = dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: showID}
		return mustGet(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s), ErrShowNotFound)
	})
	if err != nil {
		if slugs.IsSlugNotFound(err) {
			err = ErrShowNotFound
		}
		return dal4qnastage.ShowRef{}, nil, err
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
func (f *Facade) ResolveCode(ctx context.Context, code string) (dal4qnastage.ShowRef, error) {
	if kept, ok := f.codes.get(code, f.clock()); ok {
		return kept, nil
	}
	readAt := f.clock() // the memory's 60 s run from here, not from the answer
	show, s, err := f.readByCode(ctx, code)
	if err != nil {
		return dal4qnastage.ShowRef{}, err
	}
	if s.State == dbo4qnastage.ShowStatePlanning {
		return dal4qnastage.ShowRef{}, ErrShowNotFound
	}
	f.codes.put(code, show, readAt, f.clock())
	return show, nil
}
