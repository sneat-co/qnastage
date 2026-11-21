package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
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

// Publishing a free text show (backstage docs/askstage/SHOW_PUBLISH_SHEET.md,
// Sheet 1c, P1–P3 approved by the owner 2026-11-15; docs/slice7-plan.md).
// Publish makes a dated text plan public in one transaction, with no payment:
// it takes over the part of revision 14's T0 that Sheet 1a left out of create
// (the controls, the list and the public note).

// Publish's own refusals.
var (
	// ErrVideoNotAvailable refuses a video plan's Publish (Sheet 1c, A): paid
	// video shows need the video publish sheet. Nothing is written.
	ErrVideoNotAvailable = errors.New("askstage: paid video shows are not available yet")
	// ErrStartPassed refuses a plan whose start is not in the future (T-2):
	// it must be moved first. Nothing is written.
	ErrStartPassed = errors.New("askstage: the show's start has passed; move it first")
)

// PublishShow publishes a dated text plan (Sheet 1c, B), for the Space's owner
// or admins (anyone else: ErrShowNotFound, whatever the show). One
// transaction reads the show and then its calendar entry through the port
// (2 reads), checks that the show's level is text (ErrVideoNotAvailable, in
// any state), the show is in planning (a state that is neither planning nor
// published: ErrInvalidState), the entry exists (ErrShowEntryNotFound), has
// a start (else ErrCalendarUnavailable: a faulty adapter fails closed), is
// not cancelled and has no charge on the show (ErrInvalidState) and starts
// in the future (ErrStartPassed), and then writes: the public note (created; a
// stamp ID clash runs the step again with a new one, at most 5 times, then
// ErrTryAgain), the controls and the list, and the show's state (scheduled),
// publishedAt, stampID and sweepAt (the entry's start + 24 h, slice 6's
// invariant). The code claim and the calendar entry are not written.
//
// A show already published (scheduled, live, ended or cancelled) answers as
// it is now, and nothing is written: so a repeat, or a second Publish at the
// same time, answers the same show; without a date when its entry is gone,
// cancelled or has no start.
func (f *Facade) PublishShow(ctx context.Context, caller Caller, req ShowRequest) (*PlannedShow, error) {
	show, err := f.planShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	if f.showEntries == nil {
		return nil, ErrCalendarUnavailable
	}
	var evidence *redemptionSample
	for range const4askstage.ShowCodeTries {
		p, err := f.publishTx(ctx, show, caller, evidence)
		var needed *redemptionLookup
		if errors.As(err, &needed) {
			evidence = f.redemptionAudience.measure(ctx, show, caller, needed.channel)
			p, err = f.publishTx(ctx, show, caller, evidence)
		}
		if !record.IsAlreadyExists(err) {
			return p, err
		}
	}
	return nil, ErrTryAgain
}

func (f *Facade) publishTx(ctx context.Context, show dal4askstage.ShowRef, caller Caller, evidence *redemptionSample) (p *PlannedShow, err error) {
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if s.LevelKind() != dbo4askstage.LevelText && (s.LevelKind() != dbo4askstage.LevelVideo || !f.videoSpace(show.SpaceID) || (!f.unpaidVideo(show.SpaceID) && !f.purchasedVideo(show, s) && !freeDemo(s))) {
			return ErrVideoNotAvailable // paid video waits for Paymentus; unpaid only in founder test Spaces (Q8)
		}
		switch s.State {
		case dbo4askstage.ShowStatePlanning:
		case dbo4askstage.ShowStateScheduled, dbo4askstage.ShowStateLive, dbo4askstage.ShowStateEnded, dbo4askstage.ShowStateCancelled:
			// Already published: the show as it is now, nothing written.
			entry, err := f.readEntry(ctx, tx, show)
			if errors.Is(err, ErrShowEntryNotFound) || errors.Is(err, errNoStart) {
				entry, err = nil, nil // answered without a date
			}
			p = publishedShow(show, s, entry)
			return err
		default:
			return ErrInvalidState
		}
		entry, err := f.readEntry(ctx, tx, show)
		if errors.Is(err, errNoStart) {
			return fmt.Errorf("%w: %w", ErrCalendarUnavailable, err)
		}
		if err != nil {
			return err
		}
		now := f.clock()
		if entry.Canceled || s.Charge != nil {
			return ErrInvalidState
		}
		if !entry.Start.After(now) {
			return ErrStartPassed
		}
		if err := f.checkDemoPlanCaps(ctx, tx, show, s); err != nil {
			return err
		}
		paidVideo := f.purchasedVideo(show, s)
		if evidence != nil && !paidVideo {
			return ErrStale
		}
		if paidVideo {
			if err := f.CheckPurchaseCheckout(show.SpaceID); err != nil {
				return err
			}
			if err := f.redemptionAudience.apply(s, evidence, now); err != nil {
				return err
			}
			funded, err := f.grantChannel(ctx, tx, caller, show, s, entry.Start)
			if err != nil {
				return err
			}
			if err := f.purchasedShows.Reserve(ctx, tx, show, caller, funded, now, entry.Start); err != nil {
				return err
			}
		}
		var extra []update.Update
		if evidence != nil {
			extra = append(extra, set(s.Level, dbo4askstage.FieldLevel))
		}
		if err := f.scheduleShow(ctx, tx, show, s, entry.Start, now, extra...); err != nil {
			return err
		}
		p = publishedShow(show, s, entry)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// scheduleShow creates the public records exactly once in the transaction that
// authorizes publication, whether purchased with a pack or a single charge.
func (f *Facade) scheduleShow(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, start, now time.Time, extra ...update.Update) error {
	mode := dbo4askstage.ModeListen
	if s.Settings.Counters == const4askstage.TalliesPoll {
		mode = dbo4askstage.ModePoll
	}
	stampID, err := f.newStampID()
	if err != nil {
		return err
	}
	// Writes, after every read.
	stamp := &dbo4askstage.StampDbo{At: now, State: dbo4askstage.StampScheduled, Submissions: dbo4askstage.SubmissionsOpen, Mode: mode}
	if err := tx.Insert(ctx, record.NewRecordWithData(dal4askstage.NewStampKey(stampID), stamp)); err != nil {
		return err
	}
	controls := &dbo4askstage.ControlsDbo{Submissions: dbo4askstage.SubmissionsOpen, Voting: dbo4askstage.VotingOpen, StampID: stampID}
	open := &dbo4askstage.OpenDbo{StampID: stampID, NextNumber: 1, PageChangedAt: map[string]int{}, StatusOf: map[string]string{}, Entries: []dbo4askstage.Entry{}}
	for _, rec := range []record.Record{
		record.NewRecordWithData(dal4askstage.NewControlsKey(show), controls),
		record.NewRecordWithData(dal4askstage.NewOpenKey(show), open),
	} {
		if err := tx.Set(ctx, rec); err != nil {
			return err
		}
	}
	sweepAt := start.UTC().Add(noStartAfter(s))
	s.State, s.PublishedAt, s.StampID, s.SweepAt = dbo4askstage.ShowStateScheduled, &now, stampID, &sweepAt
	writes := []update.Update{set(s.State, dbo4askstage.FieldState), set(now, dbo4askstage.FieldPublishedAt),
		set(stampID, dbo4askstage.FieldStampID), set(sweepAt, dbo4askstage.FieldSweepAt)}
	writes = append(writes, extra...)
	return write(ctx, tx, dal4askstage.NewShowKey(show), writes...)
}

// errNoStart is an entry read that answered an entry without a start.
var errNoStart = errors.New("askstage: the calendar entry has no start")

// readEntry is the port's read of the show's entry, failing closed on what a
// faulty adapter might answer: nothing and no error is no entry, and an entry
// without a start is errNoStart.
func (f *Facade) readEntry(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	entry, err := f.showEntries.ShowEntryBrief(ctx, tx, show)
	switch {
	case err != nil:
		return nil, err
	case entry == nil:
		return nil, ErrShowEntryNotFound
	case entry.Start.IsZero():
		return nil, errNoStart
	}
	return entry, nil
}

// publishedShow is the show as Publish answers it, with its date from the
// entry it read (none when the entry is gone or cancelled).
func publishedShow(show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, entry *calendariusmodels.HappeningBrief) *PlannedShow {
	if entry == nil || entry.Canceled {
		return plannedShow(show, s)
	}
	return datedShow(show, s, entry.Start.UTC(), entry.DurationMinutes)
}

// grantChannel is the show as its reservation sees it, for a channel
// free-show grant (founder: "Only that channel"). A plan's channel holds no
// ID until go-live, so when the caller holds a channel grant on the show's
// platform in this Space, the show's channel ID is the grant's channel that
// is linked to the Space and whose verified handle (the videostreaming port)
// is the show's; "" without that proof, so only email grants fund it. A
// stored ID is never trusted for a grant. Without a channel grant nothing is
// read beyond the grants: packs and email grants never wait on the port. The
// show is not rewritten; go-live keeps a show funded by a channel grant on
// that channel (grantChannelGate). It only reads.
func (f *Facade) grantChannel(ctx context.Context, tx dal.ReadwriteTransaction, caller Caller, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, scheduled time.Time) (*dbo4askstage.ShowDbo, error) {
	if s.Channel == nil {
		return s, nil
	}
	targets, err := channelGrantTargets(ctx, tx, show.SpaceID, caller.UserID, s.Channel.Platform, scheduled)
	if err != nil || len(targets) == 0 {
		return s, err
	}
	id, err := f.verifiedGrantChannel(ctx, tx, caller, show.SpaceID, *s.Channel, targets)
	if err != nil {
		return nil, err
	}
	funded, channel := *s, *s.Channel
	channel.ChannelID = id
	funded.Channel = &channel
	return &funded, nil
}

// channelGrantTargets is the set of channel IDs on platform that the
// claimant's free-show grants in the Space name and that could still fund a
// show scheduled then: not closed, a show left, the period not over. A spent
// grant never makes the publish wait on the port. Validity is the
// reservation's to check (purchase4askstage).
func channelGrantTargets(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, claimant, platform string, scheduled time.Time) (map[string]bool, error) {
	q := dal.NewQueryBuilder(dal.From(dal4askstage.NewFreeShowGrantsRef(spaceID))).
		WhereField("claimantUserID", dal.Equal, claimant).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4askstage.FreeShowGrantsCollection, reflect.String, new(dbo4askstage.FreeShowGrantDbo))
		})
	recs, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
	if err != nil {
		return nil, err
	}
	targets := map[string]bool{}
	for _, r := range recs {
		g := r.Data().(*dbo4askstage.FreeShowGrantDbo)
		if g.Target.ChannelID != "" && g.Target.Platform == platform && !g.Closed && len(g.Uses) < g.Units && scheduled.Before(g.PeriodEnd) {
			targets[g.Target.ChannelID] = true
		}
	}
	return targets, nil
}

// verifiedGrantChannel is the one of targets that is linked to the Space and
// whose verified handle is the show's, "" when none is. A failing or absent
// stream channel port fails the publish (ErrChannelsUnavailable when off):
// falling back would spend a pack instead of the grant.
func (f *Facade) verifiedGrantChannel(ctx context.Context, tx dal.ReadwriteTransaction, caller Caller, spaceID coretypes.SpaceID, show dbo4askstage.ShowChannel, targets map[string]bool) (string, error) {
	space, _, _, err := readSpaceRecord(ctx, tx, spaceID)
	if err != nil {
		return "", err
	}
	linked := map[string]bool{}
	for _, ch := range space.Channels {
		if ch.Platform == show.Platform && targets[ch.ChannelID] {
			linked[ch.ChannelID] = true
		}
	}
	if len(linked) == 0 {
		return "", nil
	}
	if f.streamChannels == nil {
		return "", ErrChannelsUnavailable
	}
	verified, err := f.streamChannels.SpaceChannels(ctx, caller.UserID, string(spaceID))
	if err != nil {
		return "", channelPortError(err)
	}
	for _, ch := range verified {
		if ch.Platform == show.Platform && linked[ch.ChannelID] && sameHandle(ch.Handle, show.Handle) {
			return ch.ChannelID, nil
		}
	}
	return "", nil
}
