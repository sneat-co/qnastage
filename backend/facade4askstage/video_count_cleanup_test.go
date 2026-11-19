package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

func TestRecordedCountRetiresOnlyPrivateOriginals(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.video.RetryMarkedClips = true
	approved := v.recorded(recorder, "approved", "Approved?")
	if _, err := v.approve(approved); err != nil {
		t.Fatal(err)
	}
	hidden := v.recorded(recorder, "hidden", "Hidden?")
	if _, err := v.approve(hidden); err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	if _, err := v.f.HideQuestion(v.ctx, modUser, qreq(hidden)); err != nil {
		t.Fatal(err)
	}
	rejected := v.recorded(recorder, "rejected", "Rejected?")
	v.clock.tick()
	if _, err := v.f.RejectQuestion(v.ctx, modUser, qreq(rejected)); err != nil {
		t.Fatal(err)
	}
	pending := v.recorded(recorder2, "pending", "Pending?")
	typed := v.submitAs(viewer1, "typed", "Typed?")
	v.endShow()
	v.clock.t = v.clock.t.Add(countWait - time.Nanosecond)
	_, err := v.f.CountUsage(v.ctx, testShow)
	wantErr(t, err, ErrCountNotDue)
	if _, err = v.f.PrivateClipByCode(v.ctx, modUser, v.show.Code, hidden, ClipFileVideo); err != nil {
		t.Fatalf("hidden before count: %v", err)
	}
	v.clock.t = v.clock.t.Add(time.Nanosecond)
	// A store outage does not block the independent terminal count or alter the original paid terms.
	v.store.failDel = true
	f := v.facade(v.db)
	usage, err := f.CountUsage(v.ctx, testShow)
	if err != nil || usage.Questions != 5 || usage.Approved != 2 {
		t.Fatalf("count: %+v %v", usage, err)
	}
	for _, id := range []string{hidden, pending, rejected} {
		if !v.question(id).Video.Purge {
			t.Fatalf("unmarked private question %s", id)
		}
	}
	if v.question(approved).Video.Purge || v.question(typed).Video != nil {
		t.Fatal("an approved or typed question was selected")
	}
	if _, err = f.PublicClipByCode(v.ctx, v.show.Code, approved, v.question(approved).Video.Pub, ClipFileVideo); err != nil {
		t.Fatalf("approved video lost before day 30: %v", err)
	}
	if _, err = f.SweepShows(v.ctx, v.clock.now()); err == nil {
		t.Fatal("store outage was silently ignored")
	}
	// Caller closes their browser and both product instances disappear.
	v.store.failDel = false
	f = v.facade(v.db)
	if _, err = f.SweepShows(v.ctx, v.clock.now()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{hidden, pending, rejected} {
		clip, still := v.clipNames(id)
		if v.question(id).Video.Purge || v.files.has(clip) || v.files.has(still) {
			t.Fatal("undrained private original", id)
		}
		_, err = f.PrivateClipByCode(v.ctx, modUser, v.show.Code, id, ClipFileVideo)
		wantErr(t, err, ErrQuestionNotFound)
	}
	if _, err = f.CountUsage(v.ctx, testShow); err != nil || v.question(hidden).Video.Purge {
		t.Fatal("recount reopened a completed deletion", err)
	}
	v.setPath(questionKey(hidden), "obsolete", dbo4askstage.FieldVideo, dbo4askstage.FieldPub)
	_, err = f.PrivateClipByCode(v.ctx, modUser, v.show.Code, hidden, ClipFileVideo)
	wantErr(t, err, ErrQuestionNotFound)
	v.clock.tick()
	if _, err = f.HideQuestion(v.ctx, modUser, qreq(approved)); err != nil || !v.question(approved).Video.Purge {
		t.Fatal("late hide lost its durable deletion", err)
	}
}

func TestRecordedCountDetectsHideBeforeCountCommit(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.video.RetryMarkedClips = true
	id := v.recorded(recorder, "h", "Before?")
	if _, err := v.approve(id); err != nil {
		t.Fatal(err)
	}
	v.endShow()
	v.clock.t = v.clock.t.Add(countWait)
	db := &afterClipPage{TransactionCoordinator: v.db, after: func() {
		v.clock.tick()
		if _, err := v.f.HideQuestion(v.ctx, modUser, qreq(id)); err != nil {
			t.Fatal(err)
		}
	}}
	_, err := v.facade(db).countUsage(v.ctx, testShow)
	wantErr(t, err, ErrTryAgain)
	if v.showRec().Usage != nil {
		t.Fatal("count retired before the concurrent hide was marked")
	}
	if _, err = v.facade(v.db).CountUsage(v.ctx, testShow); err != nil || !v.question(id).Video.Purge {
		t.Fatal("cold count lost concurrent hide", err)
	}
}

type afterClipPage struct {
	dal.TransactionCoordinator
	after func()
}

func (db *afterClipPage) RunReadwriteTransaction(ctx context.Context, worker dal.RWTxWorker, opts ...dal.TransactionOption) error {
	err := db.TransactionCoordinator.RunReadwriteTransaction(ctx, worker, opts...)
	if err == nil && db.after != nil {
		hook := db.after
		db.after = nil
		hook()
	}
	return err
}

func TestRecordedCountMarkPagesAreScopedAndRetryable(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	id := v.recorded(recorder, "seed", "Private?")
	q := v.question(id)
	for i := range SweepBatch {
		v.setRecord(questionKey(fmt.Sprintf("q_%018d", i)), q)
	}
	other := dal4askstage.ShowRef{SpaceID: "space2", ShowID: testShow.ShowID}
	v.setRecord(dal4askstage.NewQuestionKey(other, id), q)
	v.endShow()
	v.clock.t = v.clock.t.Add(countWait)
	// Interrupt after the first committed page. The usage/scheduler deadline survives.
	ctx, cancel := context.WithCancel(v.ctx)
	defer cancel()
	db := &afterClipPage{TransactionCoordinator: v.db, after: cancel}
	f := v.facade(db)
	err := f.markEndedPrivateClips(ctx, testShow, v.show.StampID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted page returned %v", err)
	}
	if v.showRec().Usage != nil || !v.question("q_000000000000000000").Video.Purge || v.question(id).Video.Purge {
		t.Fatal("interruption failed to preserve only the first committed page")
	}
	// Withdrawn recordings remain the responsibility of their own removal mark.
	for i := range SweepBatch {
		kept := *q
		kept.Status = dbo4askstage.QuestionWithdrawn
		v.setRecord(questionKey(fmt.Sprintf("q_%018d", i+1000)), &kept)
	}
	if err = v.f.markEndedPrivateClips(v.ctx, testShow, v.show.StampID); err != nil {
		t.Fatal(err)
	}
	if !v.question(id).Video.Purge || !v.question(fmt.Sprintf("q_%018d", SweepBatch-1)).Video.Purge || readRecord[dbo4askstage.QuestionDbo](t, v.db, dal4askstage.NewQuestionKey(other, id)).Video.Purge {
		t.Fatal("paged cleanup lost its originals or crossed Spaces")
	}
}

func TestRecordedCountChecksOriginalAndWriteFailures(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.video.RetryMarkedClips = true
	id := v.recorded(recorder, "seed", "Original?")
	wantErr(t, v.f.markEndedPrivateClips(v.ctx, testShow, v.show.StampID), ErrInvalidState)
	v.endShow()
	wantErr(t, v.f.markEndedPrivateClips(v.ctx, testShow, v.show.StampID), ErrCountNotDue)
	v.clock.t = v.clock.t.Add(countWait)
	for i := 1; ; i++ {
		v.setPath(questionKey(id), false, dbo4askstage.FieldVideo, dbo4askstage.FieldPurge)
		db := &faultyDB{inner: v.db, failAt: i}
		err := v.facade(db).markEndedPrivateClips(v.ctx, testShow, v.show.StampID)
		if db.ops < i {
			if err != nil {
				t.Fatal(err)
			}
			break
		}
		wantErr(t, err, errFault)
		if v.question(id).Video.Purge {
			t.Fatalf("fault %d partially committed a private mark", i)
		}
	}
	if _, err := v.f.CountUsage(v.ctx, testShow); err != nil {
		t.Fatal(err)
	}
	if err := v.f.markEndedPrivateClips(v.ctx, testShow, v.show.StampID); err != nil {
		t.Fatal(err)
	}
}

func TestRecordedCountRetriesBeforeRetiringDiscoveryOnDBFault(t *testing.T) {
	for _, failAt := range []int{3, 5} {
		v := newRecordedQuestionEnv(t, false)
		v.video.RetryMarkedClips = true
		v.recorded(recorder, "one", "Question?")
		v.endShow()
		v.clock.t = v.clock.t.Add(countWait)
		_, err := v.facade(&faultyDB{inner: v.db, failAt: failAt}).countUsage(v.ctx, testShow)
		wantErr(t, err, errFault)
		if s := v.showRec(); s.Usage != nil || s.SweepAt == nil {
			t.Fatal("DB fault retired terminal count discovery")
		}
	}
}

func TestRecordedCountKeepsDeadlineForMissingOriginalStamp(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.video.RetryMarkedClips = true
	v.recorded(recorder, "missing-stamp", "Private?")
	v.endShow()
	v.clock.t = v.clock.t.Add(countWait)
	v.setPath(dal4askstage.NewShowKey(testShow), "", dbo4askstage.FieldStampID)
	_, err := v.f.CountUsage(v.ctx, testShow)
	wantErr(t, err, ErrInvalidState)
	if s := v.showRec(); s.Usage != nil || s.SweepAt == nil {
		t.Fatal("missing original stamp retired the count")
	}
}

func TestRecordedCountFromPaidScheduledShow(t *testing.T) {
	paid := newPaidPlan(t)
	paid.publish()
	paid.start()
	files := newFakeFiles()
	store := &fakeStore{files: files}
	paid.f.video = &VideoOptions{Store: store, Files: files, ClipKeySecret: testSecret, RetryMarkedClips: true}
	paid.env.f = paid.f
	clip := &vEnv{env: paid.env, store: store, files: files, show: paid.stored(), ctx: t.Context()}
	id := clip.recorded(recorder, "ask", "Private recording?")
	paid.store.delivered = true
	paid.clock.tick()
	_, err := paid.f.EndShow(t.Context(), organiser, paid.show)
	wantErr(t, err, nil)
	booked := raw(t, paid.db, reservationKey(paid.show))
	if !paid.booking().Book[0].Uses[0].Delivered {
		t.Fatal("ordinary End did not resolve the original booking")
	}
	paid.clock.t = *paid.stored().SweepAt
	store.failDel = true
	sum, err := paid.f.SweepShows(t.Context(), paid.clock.now())
	if err == nil || sum.Counted != 1 || paid.stored().Usage == nil || !clip.question(id).Video.Purge {
		t.Fatalf("scheduled count did not keep the failed deletion: %+v %v", sum, err)
	}
	store.failDel = false
	sum, err = paid.f.SweepShows(t.Context(), paid.clock.now())
	if err != nil || sum.Counted != 0 || clip.question(id).Video.Purge || raw(t, paid.db, reservationKey(paid.show)) != booked {
		t.Fatalf("subsequent tick changed the original booking or missed its clip: %+v %v", sum, err)
	}
}

func TestRecordedCountAndLaterHideWithoutObjectWorker(t *testing.T) {
	for _, bound := range []bool{false, true} {
		v := newRecordedQuestionEnv(t, false)
		pending := v.recorded(recorder, "pending", "Pending?")
		approved := v.recorded(recorder2, "later", "Hide later?")
		if _, err := v.approve(approved); err != nil {
			t.Fatal(err)
		}
		v.endShow()
		v.clock.t = v.clock.t.Add(countWait)
		writer := v.facade(v.db)
		if !bound {
			writer.video = nil
		}
		if _, err := writer.CountUsage(v.ctx, testShow); err != nil || !v.question(pending).Video.Purge || v.question(approved).Video.Purge {
			t.Fatal("original count did not persist the right mark", bound, err)
		}
		v.clock.tick()
		if _, err := writer.HideQuestion(v.ctx, modUser, qreq(approved)); err != nil || !v.question(approved).Video.Purge {
			t.Fatal("late hide lost its durable mark", bound, err)
		}
		if _, err := writer.SweepShows(v.ctx, v.clock.now()); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{pending, approved} {
			clip, still := v.clipNames(id)
			if !v.files.has(clip) || !v.files.has(still) {
				t.Fatal("non-deleting writer erased original", bound, id)
			}
		}
		v.video.RetryMarkedClips = true
		if _, err := v.facade(v.db).SweepShows(v.ctx, v.clock.now()); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{pending, approved} {
			clip, still := v.clipNames(id)
			if v.files.has(clip) || v.files.has(still) || v.question(id).Video.Purge {
				t.Fatal("new worker missed the saved original", bound, id)
			}
		}
	}
}
