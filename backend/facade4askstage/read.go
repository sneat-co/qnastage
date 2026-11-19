package facade4askstage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Labels is the pair every public answer carries, both from the same read
// of open (rule S5).
type Labels struct {
	V         int `json:"v"`
	RemovedAt int `json:"removedAt"`
}

func labelsOf(o *dbo4askstage.OpenDbo) Labels {
	return Labels{V: o.V, RemovedAt: o.RemovedAt}
}

// LiveHeader is the show header of the live answer: the show's title (Sheet
// 1a, M-4), its agenda (the description; Sheet 1c, T-7) and its calendar
// entry's start (Calendarius), outside the version.
type LiveHeader struct {
	Title       string    `json:"title,omitempty"`
	Description string    `json:"description,omitempty"`
	Start       time.Time `json:"start,omitzero"`
	Code        string    `json:"code"`
}

// LiveAnswer is T6's answer (Appendix P, "What live contains"): counts,
// header, the stamp's fields and stampID, and no question text.
type LiveAnswer struct {
	BoostRanking *BoostRanking `json:"boostRanking,omitempty"`
	Labels
	Header      LiveHeader     `json:"header"`
	State       string         `json:"state"`
	Submissions string         `json:"submissions"`
	Current     string         `json:"current,omitempty"`
	Mode        string         `json:"mode"`
	StampID     string         `json:"stampID"`
	Counts      map[string]int `json:"counts"`
	AsOf        time.Time      `json:"asOf"`
	// PollSeconds is when the page asks again; 0 means never (ended,
	// cancelled).
	PollSeconds int `json:"pollSeconds"`
	// StreamMode is a live video show's rtmp or none (L35): with none the
	// page says the show is only for invited viewers.
	StreamMode string `json:"streamMode,omitempty"`
	// Watch are the host's public watch links (stream.watch).
	Watch []dbo4askstage.StreamWatch `json:"watch,omitempty"`
	// OnAir is true while a live video show's stage has at least one person
	// on air who consented to be broadcast (the viewers' "starting soon"
	// placeholder shows while it is false). Read, never stored.
	OnAir bool `json:"onAir"`
}

// Live is T6: one read-only transaction reads S, B, O and the N tallies, so
// they are seen at one point in time; v and removedAt are open's from that
// read. Counts leave out questions open marks hidden. A cancelled show reads
// S and B only: no counts, labels from the note, no calendar read. It writes
// nothing. A build from 60 s after End that finds no usage starts the count (Appendix
// E, step 5) in the background, at most one per show in this instance
// (countFlights), and answers from what it read; the first build after the
// count has committed answers "ended". Deviation from T6's wording ("makes
// the count first, then builds"), after review: a public read never waits
// on the key scan (docs/slice2-plan.md).
//
// Not built: the per-instance build periods and the 60 s fallback (the
// HTTP layer's, docs/slice2-plan.md). The start is read through the
// Happenings port with the show ID (the calendar entry's ID, Sheet 1a F11),
// outside the transaction (an accepted choice, docs/slice1-plan.md); an entry
// the port does not find leaves it blank.
func (f *Facade) Live(ctx context.Context, show dal4askstage.ShowRef) (*LiveAnswer, error) {
	if err := validateShow(show); err != nil {
		return nil, err
	}
	answer, s, err := f.readLive(ctx, show)
	if err != nil {
		return nil, err
	}
	if s.State == dbo4askstage.ShowStateCancelled {
		// Appendix P, "By show state": a cancelled show answers its state, no
		// counts, and is never asked again; no calendar read (docs/slice8-plan.md).
		return answer, nil
	}
	if s.Usage == nil && countDue(s, answer.AsOf) == nil {
		// The count runs once per show in this instance, in the background,
		// never on this request: the answer is the current state ("ending"),
		// and the page keeps asking until an answer says "ended" (Appendix P).
		f.startCount(show, true)
	}
	if f.happenings != nil {
		brief, err := f.happenings.HappeningBrief(ctx, show.SpaceID, show.ShowID)
		if err != nil {
			return nil, err
		}
		if brief != nil {
			answer.Header.Start = brief.Start
		}
	}
	answer.PollSeconds = pollSeconds(answer.State, s.Settings.Counters, answer.Header.Start, answer.AsOf)
	if answer.BoostRanking != nil {
		answer.PollSeconds = min(5, answer.PollSeconds)
	}
	return answer, nil
}

// readLive is T6's one read-only transaction.
func (f *Facade) readLive(ctx context.Context, show dal4askstage.ShowRef) (*LiveAnswer, *dbo4askstage.ShowDbo, error) {
	s, b, o := new(dbo4askstage.ShowDbo), new(dbo4askstage.StampDbo), new(dbo4askstage.OpenDbo)
	answer := &LiveAnswer{Counts: map[string]int{}}
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		*answer = LiveAnswer{Counts: map[string]int{}, AsOf: f.clock()}
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewStampKey(s.StampID), b)); err != nil {
			return err
		}
		if s.State == dbo4askstage.ShowStateCancelled {
			// Appendix P: "the state, no counts … from S alone". The labels
			// come from the note, which every bump writes with the list's
			// (rule S5), so the list is not read.
			o.V, o.RemovedAt = b.V, b.RemovedAt
			return nil
		}
		if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewOpenKey(show), o)); err != nil {
			return err
		}
		for n := range s.Settings.Counters {
			tally := new(dbo4askstage.VoteCountDbo)
			if _, err := get(ctx, tx, record.NewRecordWithData(dal4askstage.NewVoteCountKey(show, n), tally)); err != nil {
				return err
			}
			for q, count := range tally.Counts {
				if o.StatusOf[q] != dbo4askstage.StatusOfHidden {
					answer.Counts[q] += count
				}
			}
		}
		if s.State == dbo4askstage.ShowStateLive && s.LevelKind() == dbo4askstage.LevelVideo {
			var err error
			if answer.OnAir, err = f.broadcastOnAir(ctx, tx, show); err != nil {
				return err
			}
		}
		if f.boostRanking != nil && f.boostEnrolled(show) && (s.State == dbo4askstage.ShowStateScheduled || s.State == dbo4askstage.ShowStateLive) {
			answer.BoostRanking = f.boostRank(ctx, tx, show, o, answer.Counts)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	answer.Labels = labelsOf(o)
	answer.Header.Code, answer.Header.Title, answer.Header.Description = s.Code, s.Title, s.Description
	answer.State, answer.Submissions, answer.Current, answer.Mode, answer.StampID = b.State, b.Submissions, dbo4askstage.Value(b.Current), b.Mode, s.StampID
	if s.LiveAt != nil && s.LevelKind() == dbo4askstage.LevelVideo {
		answer.StreamMode = s.StreamMode()
	}
	// Watch links are a video show's: a plan switched back to text keeps
	// stored links (edit does not clear them), but the page never plays them.
	if s.State != dbo4askstage.ShowStateCancelled && s.LevelKind() == dbo4askstage.LevelVideo && s.Stream != nil {
		answer.Watch = s.Stream.Watch
	}
	return answer, s, nil
}

// pollSeconds is the page's asking period by show state (Appendix P, "By
// show state").
func pollSeconds(state string, counters int, start, now time.Time) int {
	switch state {
	case dbo4askstage.StampLive, dbo4askstage.StampEnding:
		if counters == const4askstage.TalliesPoll {
			return 10
		}
		return 5
	case dbo4askstage.StampScheduled:
		if !start.IsZero() && !now.Before(start.Add(-time.Hour)) {
			return 60
		}
		return 300
	default: // ended, cancelled: never
		return 0
	}
}

// ListAnswer is T6b's answer: built from one read of open.
type ListAnswer struct {
	Labels
	// NotYet is true when open is below the asked version (S2): the answer
	// carries only the labels and is not cached.
	NotYet        bool                 `json:"notYet,omitempty"`
	Current       string               `json:"current,omitempty"`
	Entries       []dbo4askstage.Entry `json:"entries,omitempty"`
	StatusOf      map[string]string    `json:"statusOf,omitempty"`
	PageChangedAt map[string]int       `json:"pageChangedAt,omitempty"`
}

// List is T6b, list/{V} (rule S2): one fresh read of open at version W, with
// the show in the same read-only transaction. If W >= V the answer is that
// open's entries that are not hidden, statuses, pageChangedAt and current,
// labelled W; if W < V, "not yet". A cancelled show answers the labels only
// for any V up to W ("not yet" above it, as for any show): no entries, statuses, pages or current (the owner, 2026-11-15:
// the Cancelled page lists no questions; docs/slice8-plan.md). The records
// are kept as they are. The show is read only when mayBeCancelled(open).
func (f *Facade) List(ctx context.Context, show dal4askstage.ShowRef, version int) (*ListAnswer, error) {
	if err := validateShow(show); err != nil {
		return nil, err
	}
	o, s := new(dbo4askstage.OpenDbo), new(dbo4askstage.ShowDbo)
	answer := new(ListAnswer)
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// A retried transaction answers from its last attempt alone.
		*o, *s, *answer = dbo4askstage.OpenDbo{}, dbo4askstage.ShowDbo{}, ListAnswer{}
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewOpenKey(show), o), ErrShowNotFound); err != nil {
			return err
		}
		answer.Labels = labelsOf(o)
		if o.V < version {
			answer.NotYet = true // first, also when cancelled: never cached (S2); the show is not read
			return nil
		}
		return readIfMayBeCancelled(ctx, tx, show, o, s)
	})
	if err != nil {
		return nil, err
	}
	if answer.NotYet || s.State == dbo4askstage.ShowStateCancelled {
		return answer, nil // no questions on a cancelled show's page: the labels only
	}
	answer.Current, answer.StatusOf, answer.PageChangedAt = dbo4askstage.Value(o.Current), o.StatusOf, o.PageChangedAt
	answer.Entries = visible(o.Entries)
	return answer, nil
}

// PageAnswer is T6c's answer.
type PageAnswer struct {
	Labels
	NotYet    bool                 `json:"notYet,omitempty"`
	NotFound  bool                 `json:"notFound,omitempty"`
	ChangedAt int                  `json:"changedAt,omitempty"`
	Entries   []dbo4askstage.Entry `json:"entries,omitempty"`
}

// Page is T6c, page/{k}/{V} (rule S3): open, the show and page k are read in
// one read-only transaction, so the page and its labels come from one moment.
// A cancelled show answers "not found" for every page and V up to W ("not
// yet" above it, as for any show), with its labels (the
// owner, 2026-11-15: no questions on the Cancelled page). The show is read
// only when mayBeCancelled(open).
// Every answer, "not yet" and "not found" included, carries v and removedAt
// from that read (S5). Not built: the instance's memory copy of pages.
func (f *Facade) Page(ctx context.Context, show dal4askstage.ShowRef, k, version int) (*PageAnswer, error) {
	if err := validateShow(show); err != nil {
		return nil, err
	}
	o, s, page := new(dbo4askstage.OpenDbo), new(dbo4askstage.ShowDbo), new(dbo4askstage.PageDbo)
	answer := new(PageAnswer)
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// A retried transaction answers from its last attempt alone.
		*o, *s, *page, *answer = dbo4askstage.OpenDbo{}, dbo4askstage.ShowDbo{}, dbo4askstage.PageDbo{}, PageAnswer{}
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewOpenKey(show), o), ErrShowNotFound); err != nil {
			return err
		}
		answer.Labels = labelsOf(o)
		switch {
		case o.V < version:
			answer.NotYet = true // first, also when cancelled: never cached (S3)
			return nil
		case k < 0 || k >= o.Page:
			answer.NotFound = true
			return nil
		}
		// Only now does the answer depend on the show.
		if err := readIfMayBeCancelled(ctx, tx, show, o, s); err != nil {
			return err
		}
		if s.State == dbo4askstage.ShowStateCancelled {
			answer.NotFound = true // no closed page is shown for a cancelled show
			return nil
		}
		return tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewPageKey(show, k), page))
	})
	if err != nil {
		return nil, err
	}
	if !answer.NotYet && !answer.NotFound {
		answer.ChangedAt, answer.Entries = page.ChangedAt, visible(page.Entries)
	}
	return answer, nil
}

// mayBeCancelled tells, from open alone, whether the show can be cancelled:
// the cancel's bump is a removal (removedAt = v), and on a cancelled show
// every later bump is a removal too (hide, an author's removal; every step
// that bumps without one refuses a cancelled show). So open with removedAt
// below v is never a cancelled show's, and the list and page answers of a
// show that changed since its last removal read no more than open (and the
// page). Only right after a removal, or on a show not yet changed (v 0), is
// the show read as well.
func mayBeCancelled(o *dbo4askstage.OpenDbo) bool {
	return o.RemovedAt == o.V
}

// readIfMayBeCancelled reads S into s when mayBeCancelled(o); otherwise it
// leaves s as it is (not cancelled).
func readIfMayBeCancelled(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef, o *dbo4askstage.OpenDbo, s *dbo4askstage.ShowDbo) error {
	if !mayBeCancelled(o) {
		return nil
	}
	return mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound)
}

// visible leaves out hidden entries: they carry no text and are not listed.
func visible(entries []dbo4askstage.Entry) []dbo4askstage.Entry {
	out := make([]dbo4askstage.Entry, 0, len(entries))
	for _, e := range entries {
		if !e.Hidden {
			out = append(out, e)
		}
	}
	return out
}
