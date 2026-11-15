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
	"github.com/sneat-co/sneat-go-core/slugs"
)

// CreateShowRequest asks T0 to create a show on an existing Calendarius
// happening.
type CreateShowRequest struct {
	Show dal4askstage.ShowRef
	// Counters is the number of vote tallies, 10 or 200 (Appendix A). It
	// fixes the stamp's mode: listen with 10, poll with 200 (decision 3).
	Counters int
	// CallerSeconds is a caller's turn on air (Sheet C), kept in settings.
	CallerSeconds int
}

func (r CreateShowRequest) validate() error {
	if err := validateShow(r.Show); err != nil {
		return err
	}
	if r.Counters != const4askstage.TalliesListen && r.Counters != const4askstage.TalliesPoll {
		return fmt.Errorf("%w: counters must be %d or %d", ErrBadRequest, const4askstage.TalliesListen, const4askstage.TalliesPoll)
	}
	if r.CallerSeconds <= 0 {
		return fmt.Errorf("%w: callerSeconds must be positive", ErrBadRequest)
	}
	return nil
}

func showSlugNamespace() slugs.Namespace {
	return slugs.Namespace{ExtensionID: const4askstage.ExtensionID, Kind: const4askstage.ShowSlugKind}
}

// CreateShow is T0 (Appendix T; Sheets B and D). The happening must exist,
// checked through the Calendarius contract port before the transaction; with
// no port the step refuses (fail closed). One transaction then creates the
// show record, controls, open (v = 0, current null), the stamp (v = 0,
// scheduled, current null) and the code claim. A retried create for a
// happening that already has a show returns that show unchanged, before the
// one-a-second limit and before drawing a code. A clash on the code or the
// stamp ID retries with new ones, at most 5 times.
//
// Not built: the limits on shows per Space (50 a day, 20 not yet started);
// counting a Space's shows needs a new counter or a new query index, which
// the sheet does not have (deviation 1 in the PR).
func (f *Facade) CreateShow(ctx context.Context, caller Caller, req CreateShowRequest) (*dbo4askstage.ShowDbo, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}
	if err := f.authorize(ctx, req.Show, caller, levelOrganiser); err != nil {
		return nil, err
	}
	if f.happenings == nil {
		return nil, fmt.Errorf("%w: no Calendarius port to check it", ErrHappeningNotFound)
	}
	brief, err := f.happenings.HappeningBrief(ctx, req.Show.SpaceID, req.Show.HappeningID)
	if err != nil {
		return nil, err
	}
	if brief == nil {
		return nil, ErrHappeningNotFound
	}
	var adm admission // one call: its code-clash attempts and their retries are one action
	for range const4askstage.ShowCodeTries {
		show, err := f.createShowTx(ctx, caller, req, &adm)
		if err == nil {
			return show, nil
		}
		if !slugs.IsSlugTaken(err) && !slugs.IsSlugReserved(err) && !record.IsAlreadyExists(err) {
			return nil, err
		}
	}
	return nil, ErrNoFreeCode
}

func (f *Facade) createShowTx(ctx context.Context, caller Caller, req CreateShowRequest, adm *admission) (show *dbo4askstage.ShowDbo, err error) {
	// No role re-check on a retry: T0's role is a Space role (owner or admin)
	// that comes with the caller's sign-in, the same on every attempt of the
	// call. The staff steps re-check their Calendarius roles (recheck).
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		existing := new(dbo4askstage.ShowDbo)
		exists, err := get(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(req.Show), existing))
		if err != nil {
			return err
		}
		if exists {
			show = existing
			return nil
		}
		if err := f.admit(adm, caller.UserID, "create:"+string(req.Show.SpaceID)+"/"+req.Show.HappeningID); err != nil {
			return err
		}
		code, err := f.randomString(const4askstage.ShowCodeAlphabet, const4askstage.ShowCodeLength)
		if err != nil {
			return err
		}
		stampID, err := f.newStampID()
		if err != nil {
			return err
		}
		now := f.clock()
		mode := dbo4askstage.ModeListen
		if req.Counters == const4askstage.TalliesPoll {
			mode = dbo4askstage.ModePoll
		}
		show = &dbo4askstage.ShowDbo{
			Kind: dbo4askstage.ShowKind,
			Settings: dbo4askstage.ShowSettings{
				Visibility:    dbo4askstage.ShowVisibilityUnlisted,
				CallerSeconds: req.CallerSeconds,
				Counters:      req.Counters,
			},
			State:     dbo4askstage.ShowStateScheduled,
			Code:      code,
			StampID:   stampID,
			CreatedBy: caller.UserID,
			CreatedAt: now,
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
		stamp := &dbo4askstage.StampDbo{
			At:          now,
			State:       dbo4askstage.StampScheduled,
			Submissions: dbo4askstage.SubmissionsOpen,
			Mode:        mode,
		}
		targetID := string(req.Show.SpaceID) + "/" + req.Show.HappeningID
		if _, err := slugs.Claim(ctx, tx, showSlugNamespace(), code, targetID, const4askstage.ShowSlugKind, slugs.WithClaimedBy(caller.UserID)); err != nil {
			return err
		}
		if err := tx.Insert(ctx, record.NewRecordWithData(dal4askstage.NewStampKey(stampID), stamp)); err != nil {
			return err
		}
		for _, rec := range []record.Record{
			record.NewRecordWithData(dal4askstage.NewShowKey(req.Show), show),
			record.NewRecordWithData(dal4askstage.NewControlsKey(req.Show), controls),
			record.NewRecordWithData(dal4askstage.NewOpenKey(req.Show), open),
		} {
			if err := tx.Set(ctx, rec); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return show, nil
}

// ResolveCode finds the show a code names (Sheet D, 1 read). A retired code
// answers ErrShowNotFound. A found code is kept in this instance's memory
// for 60 s from the moment its read began, so a code retired in that time
// is still answered until it expires (Appendix D), and never for more than
// 60 s after a read that found it claimed, however long the read took or
// how many reads overlapped; unknown codes are not remembered.
func (f *Facade) ResolveCode(ctx context.Context, code string) (show dal4askstage.ShowRef, err error) {
	if !validCode(code) {
		return show, ErrShowNotFound
	}
	if kept, ok := f.codes.get(code, f.clock()); ok {
		return kept, nil
	}
	readAt := f.clock() // the memory's 60 s run from here, not from the answer
	var info *slugs.ClaimInfo
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		info, err = slugs.Resolve(ctx, tx, showSlugNamespace(), code)
		return err
	})
	if err != nil {
		if slugs.IsSlugNotFound(err) {
			return show, ErrShowNotFound
		}
		return show, err
	}
	if info.Tombstoned {
		return show, ErrShowNotFound
	}
	spaceID, happeningID, ok := cutTarget(info.TargetID)
	if !ok {
		return show, errors.New("askstage: malformed show code target")
	}
	show.SpaceID, show.HappeningID = spaceID, happeningID
	f.codes.put(code, show, readAt, f.clock())
	return show, nil
}
