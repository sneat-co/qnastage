package facade4amastage

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/sneat-co/amastage/backend/clipcheck4amastage/cliptest"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

func (v *vEnv) clipNames(q string) (string, string) {
	return clipKeys(v.show.StampID, v.question(q).Video.ClipKey)
}

func TestVideoApprove(t *testing.T) {
	v := newRecordedQuestionEnv(t, true)
	q := v.recorded(recorder, "r1", "My own words?")
	// Tags other than the record's are refused.
	v.clock.tick()
	_, err := v.f.ApproveQuestion(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: q, ClipTag: "x", StillTag: "y"})
	wantErr(t, err, ErrClipChanged)
	if v.question(q).Status != dbo4amastage.QuestionPending {
		t.Fatal("a refused approve wrote")
	}
	got, err := v.approve(q)
	if err != nil {
		t.Fatal(err)
	}
	pub := got.Video.Pub
	if got.Status != dbo4amastage.QuestionApproved || len(pub) != dbo4amastage.ClipPubChars || v.question(q).Video.Pub != pub {
		t.Fatalf("approve: %+v", got.Video)
	}
	e := v.open().Entries[0]
	if e.Clip != pub || e.Sec != 21 || e.Src != dbo4amastage.TextSourceViewer || e.AI != v.writer.text || e.Validate() != nil {
		t.Fatalf("entry: %+v", e)
	}
	if s := v.showRec(); s.ClipsHeld != 1 || s.ClipsWaiting != 0 {
		t.Fatalf("counters: %+v", s)
	}
	// The public gate plays it.
	file, err := v.f.PublicClipByCode(v.ctx, v.show.Code, q, pub, ClipFileVideo)
	if err != nil || file.ContentType != "video/mp4" || file.Tag != got.Video.ClipTag || len(file.Bytes) == 0 {
		t.Fatalf("gate: %+v %v", file, err)
	}
	still, err := v.f.PublicClipByCode(v.ctx, v.show.Code, q, pub, ClipFileStill)
	if err != nil || still.ContentType != "image/jpeg" {
		t.Fatalf("still: %v", err)
	}
	// Present and finish keep the public name (T5).
	v.clock.tick()
	if _, err := v.f.PresentQuestion(v.ctx, hostUser, QuestionRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	if _, err := v.f.PublicClipByCode(v.ctx, v.show.Code, q, pub, ClipFileVideo); err != nil {
		t.Fatalf("presenting: %v", err)
	}
	// Hide: the name dies in the transaction; the entry keeps only its ID
	// and number; the held place is freed; the private file stays.
	v.clock.tick()
	if _, err := v.f.HideQuestion(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	if v.question(q).Video.Pub != "" || v.question(q).Video.Purge {
		t.Fatalf("hidden: %+v", v.question(q).Video)
	}
	if e := v.open().Entries[0]; e.Clip != "" || e.AI != "" || e.Src != "" || !e.Hidden {
		t.Fatalf("hidden entry: %+v", e)
	}
	_, err = v.f.PublicClipByCode(v.ctx, v.show.Code, q, pub, ClipFileVideo)
	wantErr(t, err, ErrQuestionNotFound)
	if s := v.showRec(); s.ClipsHeld != 0 {
		t.Fatalf("held after hide: %+v", s)
	}
	c, _ := v.clipNames(q)
	if !v.files.has(c) {
		t.Fatal("hide deleted the private file")
	}
	// A moderator still plays it on the private gate.
	if _, err := v.f.PrivateClipByCode(v.ctx, modUser, v.show.Code, q, ClipFileVideo); err != nil {
		t.Fatalf("moderator: %v", err)
	}
	// The author removes it: purge, files deleted, purge cleared.
	v.clock.tick()
	if _, err := v.f.RemoveOwnQuestion(v.ctx, recorder, QuestionRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	rq := v.question(q)
	if rq.Text != dbo4amastage.RemovedText || rq.AIText != "" || rq.TextSource != dbo4amastage.TextSourceViewer || rq.Video.Purge || v.files.has(c) {
		t.Fatalf("removed: %+v %+v", rq, rq.Video)
	}
	if s := v.showRec(); s.ClipsHeld != 0 {
		t.Fatalf("removal of a hidden one freed again: %+v", s)
	}
}

func TestVideoApprove_Faults(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	q := v.recorded(recorder, "r1", "Q?")
	qv := v.question(q).Video
	f := newFacade(v.db, Options{Now: v.clock.now, Random: &failingReader{}, Roles: defaultRoles(), Video: v.video})
	v.clock.tick()
	_, err := f.ApproveQuestion(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: q, ClipTag: qv.ClipTag, StillTag: qv.StillTag})
	wantErr(t, err, errFault)
	setupApproved := func(approve bool) func(e *env) {
		return func(e *env) {
			ve := &vEnv{env: e, ctx: context.Background()}
			store, files := videoOn(e)
			ve.store, ve.files = store, files
			ve.show = createVideoFixtureShow(e)
			q := ve.recorded(recorder, "r1", "Q?")
			if approve {
				if _, err := ve.approve(q); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	tags := func(e *env) QuestionRequest {
		qid := questionID(recorder.UserID, "r1-send")
		qv := e.question(qid).Video
		return QuestionRequest{Show: testShow, QuestionID: qid, ClipTag: qv.ClipTag, StillTag: qv.StillTag}
	}
	everyFault(t, setupApproved(false), func(e *env, f *Facade) error {
		_, err := f.ApproveQuestion(context.Background(), modUser, tags(e))
		return err
	})
	everyFaultOrPurgeKept(t, setupApproved(false), func(e *env, f *Facade) error {
		_, err := f.RejectQuestion(context.Background(), modUser, tags(e))
		return err
	}, questionID(recorder.UserID, "r1-send"))
	everyFault(t, setupApproved(true), func(e *env, f *Facade) error {
		_, err := f.HideQuestion(context.Background(), modUser, tags(e))
		return err
	})
	everyFaultOrPurgeKept(t, setupApproved(false), func(e *env, f *Facade) error {
		_, err := f.RemoveOwnQuestion(context.Background(), recorder, tags(e))
		return err
	}, questionID(recorder.UserID, "r1-send"))
}

func TestVideoReject(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	q := v.recorded(recorder, "r1", "Q?")
	c, s := v.clipNames(q)
	v.clock.tick()
	got, err := v.f.RejectQuestion(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: q})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != dbo4amastage.QuestionRejected || v.files.has(c) || v.files.has(s) || v.question(q).Video.Purge {
		t.Fatalf("reject: %+v", v.question(q).Video)
	}
	if sh := v.showRec(); sh.ClipsHeld != 0 || sh.ClipsWaiting != 0 {
		t.Fatalf("counters: %+v", sh)
	}
	// The person may record again (one video at a time is freed).
	v.choose(recorder, "r2")
	// A failed delete leaves purge set for the sweep.
	v2 := newRecordedQuestionEnv(t, false)
	q2 := v2.recorded(recorder, "r1", "Q?")
	v2.store.failDel = true
	v2.clock.tick()
	_, err = v2.f.RejectQuestion(v2.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: q2})
	wantErr(t, err, errFault)
	if !v2.question(q2).Video.Purge {
		t.Fatal("purge not kept")
	}
	v2.store.failDel = false
	n, err := v2.f.SweepPurgedClips(v2.ctx, testShow)
	if err != nil || n != 1 || v2.question(q2).Video.Purge {
		t.Fatalf("sweep: %d %v", n, err)
	}
	if n, err := v2.f.SweepPurgedClips(v2.ctx, testShow); err != nil || n != 0 {
		t.Fatalf("second sweep: %d %v", n, err)
	}
}

func TestVideoRemove_Waiting(t *testing.T) {
	v := newRecordedQuestionEnv(t, true)
	q := v.recorded(recorder, "r1", "Q?")
	v.clock.tick()
	if _, err := v.f.RemoveOwnQuestion(v.ctx, recorder, QuestionRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	if s := v.showRec(); s.ClipsHeld != 0 || s.ClipsWaiting != 0 {
		t.Fatalf("counters: %+v", s)
	}
	// Removing an approved one frees only its held place.
	v2 := newRecordedQuestionEnv(t, false)
	q2 := v2.recorded(recorder, "r1", "Q?")
	if _, err := v2.approve(q2); err != nil {
		t.Fatal(err)
	}
	pub := v2.question(q2).Video.Pub
	v2.clock.tick()
	if _, err := v2.f.RemoveOwnQuestion(v2.ctx, recorder, QuestionRequest{Show: testShow, QuestionID: q2}); err != nil {
		t.Fatal(err)
	}
	if e := v2.open().Entries[0]; e.Clip != "" || e.Sec != 0 || e.Text != dbo4amastage.RemovedText {
		t.Fatalf("entry: %+v", e)
	}
	_, err := v2.f.PublicClipByCode(v2.ctx, v2.show.Code, q2, pub, ClipFileVideo)
	wantErr(t, err, ErrQuestionNotFound)
	if s := v2.showRec(); s.ClipsHeld != 0 {
		t.Fatalf("counters: %+v", s)
	}
}

func TestRejectAllFromPerson(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	q := v.recorded(recorder, "r1", "Video?")
	v.clock.tick()
	typed, err := v.f.SubmitQuestion(v.ctx, recorder, SubmitQuestionRequest{Show: testShow, RequestID: "t1", Text: "Typed?", DisplayName: "V"})
	if err != nil {
		t.Fatal(err)
	}
	approvedTyped := ""
	v.clock.tick()
	at, err := v.f.SubmitQuestion(v.ctx, recorder, SubmitQuestionRequest{Show: testShow, RequestID: "t2", Text: "Approved?", DisplayName: "V"})
	if err != nil {
		t.Fatal(err)
	}
	approvedTyped = at.ID
	v.clock.tick()
	if _, err := v.f.ApproveQuestion(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: approvedTyped}); err != nil {
		t.Fatal(err)
	}
	// Someone else's waiting question is untouched.
	v.clock.tick()
	other, err := v.f.SubmitQuestion(v.ctx, viewer2, SubmitQuestionRequest{Show: testShow, RequestID: "o1", Text: "Other?", DisplayName: "O"})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := v.clipNames(q)
	v.clock.tick()
	n, err := v.f.RejectAllFromPerson(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: typed.ID})
	if err != nil || n != 2 {
		t.Fatalf("reject all: %d %v", n, err)
	}
	if v.question(q).Status != dbo4amastage.QuestionRejected || v.question(typed.ID).Status != dbo4amastage.QuestionRejected ||
		v.question(approvedTyped).Status != dbo4amastage.QuestionApproved || v.question(other.ID).Status != dbo4amastage.QuestionPending {
		t.Fatal("statuses")
	}
	p := v.person(recorder.UserID)
	if !p.NoVideo || len(p.Pending) != 0 || p.Mine[q] != dbo4amastage.QuestionRejected || v.files.has(c) {
		t.Fatalf("person: %+v", p)
	}
	if s := v.showRec(); s.ClipsHeld != 0 || s.ClipsWaiting != 0 {
		t.Fatalf("counters: %+v", s)
	}
	// They can still type, not record.
	v.clock.tick()
	if _, err := v.f.SubmitQuestion(v.ctx, recorder, SubmitQuestionRequest{Show: testShow, RequestID: "t3", Text: "Still typing?", DisplayName: "V"}); err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	_, err = v.f.VideoChoose(v.ctx, recorder, VideoRequest{Show: testShow, RequestID: "again"})
	wantErr(t, err, ErrNoVideo)
	// A draft is cleared too, and its files deleted.
	v2 := newRecordedQuestionEnv(t, false)
	v2.clock.tick()
	t1, _ := v2.f.SubmitQuestion(v2.ctx, recorder, SubmitQuestionRequest{Show: testShow, RequestID: "t1", Text: "T?", DisplayName: "V"})
	r := v2.choose(recorder, "r1")
	v2.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	v2.clock.tick()
	if n, err := v2.f.RejectAllFromPerson(v2.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: t1.ID}); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	dc, _ := draftKeys(v2.show.StampID, r.UploadID)
	if v2.person(recorder.UserID).Draft != nil || v2.files.has(dc) {
		t.Fatal("draft kept")
	}
	// Refusals: a viewer, a missing question, a failing purge.
	v2.clock.tick()
	_, err = v2.f.RejectAllFromPerson(v2.ctx, viewer2, QuestionRequest{Show: testShow, QuestionID: t1.ID})
	wantErr(t, err, ErrForbidden)
	_, err = v2.f.RejectAllFromPerson(v2.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: "q_nonexistent0000000"})
	wantErr(t, err, ErrQuestionNotFound)
	v3 := newRecordedQuestionEnv(t, false)
	q3 := v3.recorded(recorder, "r1", "V?")
	v3.store.failDel = true
	v3.clock.tick()
	_, err = v3.f.RejectAllFromPerson(v3.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: q3})
	wantErr(t, err, errFault)
	// A stale pending entry whose question was decided is skipped.
	v4 := newRecordedQuestionEnv(t, false)
	v4.clock.tick()
	t4, _ := v4.f.SubmitQuestion(v4.ctx, recorder, SubmitQuestionRequest{Show: testShow, RequestID: "t1", Text: "T?", DisplayName: "V"})
	v4.setField(questionKey(t4.ID), dbo4amastage.FieldStatus, dbo4amastage.QuestionRejected)
	v4.clock.tick()
	if n, err := v4.f.RejectAllFromPerson(v4.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: t4.ID}); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	everyFaultOrPurgeKept(t, func(e *env) {
		ve := &vEnv{env: e, ctx: context.Background()}
		ve.store, ve.files = videoOn(e)
		ve.show = createVideoFixtureShow(e)
		ve.recorded(recorder, "r1", "V?")
		e.clock.tick()
		if _, err := e.f.SubmitQuestion(context.Background(), recorder, SubmitQuestionRequest{Show: testShow, RequestID: "t1", Text: "T?", DisplayName: "V"}); err != nil {
			t.Fatal(err)
		}
		e.qids = append(e.qids, questionID(recorder.UserID, "t1"))
		r := ve.choose(recorder2, "x")
		_ = r
	}, func(e *env, f *Facade) error {
		_, err := f.RejectAllFromPerson(context.Background(), modUser, QuestionRequest{Show: testShow, QuestionID: questionID(recorder.UserID, "t1")})
		return err
	}, questionID(recorder.UserID, "r1-send"))
}

// everyFaultOrPurgeKept is everyFault for a step that deletes files after
// its commit: a fault before the commit leaves every record as it was; a
// fault after it (in the purge) leaves the step committed with video.purge
// still set on q, for the sweep. Either way the fault is returned.
func everyFaultOrPurgeKept(t *testing.T, setup func(e *env), step func(e *env, f *Facade) error, q string) {
	t.Helper()
	for n := 1; ; n++ {
		e := newEnv(t)
		setup(e)
		e.clock.tick()
		before := e.snapshot()
		db := &faultyDB{inner: e.db, failAt: n}
		err := step(e, e.facade(db))
		if db.ops < n {
			if err != nil {
				t.Fatalf("without a fault the step failed: %v", err)
			}
			return
		}
		wantErr(t, err, errFault)
		after := e.snapshot()
		changed := false
		for k, v := range before {
			if after[k] != v {
				changed = true
			}
		}
		if changed && !e.question(q).Video.Purge {
			t.Fatalf("fault %d: committed, but purge was cleared before the files were deleted", n)
		}
	}
}

func TestVideoGate(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	q := v.recorded(recorder, "r1", "Q?")
	code := v.show.Code
	// Public: only with the public name, a valid file and question ID.
	for _, tc := range []struct {
		q, pub, file string
		want         error
	}{
		{"bad", "x", ClipFileVideo, ErrBadRequest},
		{q, "x", "gif", ErrBadRequest},
		{q, "short", ClipFileVideo, ErrQuestionNotFound},
		{q, "Hd8Qm2vX7pLk4Rt9Zs1Nc6Wy3Bf5Ju0E", ClipFileVideo, ErrQuestionNotFound}, // waiting: no pub
		{"q_nonexistent0000000", "Hd8Qm2vX7pLk4Rt9Zs1Nc6Wy3Bf5Ju0E", ClipFileVideo, ErrQuestionNotFound},
	} {
		_, err := v.f.PublicClipByCode(v.ctx, code, tc.q, tc.pub, tc.file)
		wantErr(t, err, tc.want)
	}
	_, err := v.f.PublicClipByCode(v.ctx, "zzzzzz", q, "Hd8Qm2vX7pLk4Rt9Zs1Nc6Wy3Bf5Ju0E", ClipFileVideo)
	wantErr(t, err, ErrShowNotFound)

	// Private: the author sees their own waiting question; another viewer
	// is refused; a moderator sees it.
	if _, err := v.f.PrivateClipByCode(v.ctx, recorder, code, q, ClipFileStill); err != nil {
		t.Fatalf("author: %v", err)
	}
	_, err = v.f.PrivateClipByCode(v.ctx, viewer2, code, q, ClipFileVideo)
	wantErr(t, err, ErrForbidden)
	if _, err := v.f.PrivateClipByCode(v.ctx, modUser, code, q, ClipFileVideo); err != nil {
		t.Fatalf("moderator: %v", err)
	}
	// Once approved, the author is refused on the private route.
	if _, err := v.approve(q); err != nil {
		t.Fatal(err)
	}
	_, err = v.f.PrivateClipByCode(v.ctx, recorder, code, q, ClipFileVideo)
	wantErr(t, err, ErrForbidden)
	// A changed file tag is not served (G4).
	c, _ := v.clipNames(q)
	v.files.put(c, []byte("replaced"))
	_, err = v.f.PublicClipByCode(v.ctx, code, q, v.question(q).Video.Pub, ClipFileVideo)
	wantErr(t, err, ErrQuestionNotFound)
	v.files.remove(c)
	_, err = v.f.PublicClipByCode(v.ctx, code, q, v.question(q).Video.Pub, ClipFileVideo)
	wantErr(t, err, ErrClipMissing)
	// The draft: only a checked one, only the author's.
	_, err = v.f.PrivateClipByCode(v.ctx, recorder2, code, DraftClip, ClipFileVideo)
	wantErr(t, err, ErrNoDraft)
	r := v.choose(recorder2, "d1")
	_, err = v.f.PrivateClipByCode(v.ctx, recorder2, code, DraftClip, ClipFileVideo)
	wantErr(t, err, ErrNoDraft)
	v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	if _, err := v.check(recorder2); err != nil {
		t.Fatal(err)
	}
	if f, err := v.f.PrivateClipByCode(v.ctx, recorder2, code, DraftClip, ClipFileVideo); err != nil || len(f.Bytes) == 0 {
		t.Fatalf("draft: %v", err)
	}
	// Refusals before any read.
	_, err = v.f.PrivateClipByCode(v.ctx, Caller{}, code, q, ClipFileVideo)
	wantErr(t, err, ErrUnauthenticated)
	_, err = v.f.PrivateClipByCode(v.ctx, recorder, code, "bad", ClipFileVideo)
	wantErr(t, err, ErrBadRequest)
	_, err = v.f.PrivateClipByCode(v.ctx, recorder, code, q, "gif")
	wantErr(t, err, ErrBadRequest)
	_, err = v.f.PrivateClipByCode(v.ctx, recorder, "zzzzzz", q, ClipFileVideo)
	wantErr(t, err, ErrShowNotFound)
	_, err = v.f.PrivateClipByCode(v.ctx, modUser, code, "q_nonexistent0000000", ClipFileVideo)
	wantErr(t, err, ErrQuestionNotFound)
	// A purged question's files are gone: not found.
	v.clock.tick()
	typed, _ := v.f.SubmitQuestion(v.ctx, viewer2, SubmitQuestionRequest{Show: testShow, RequestID: "t", Text: "T?", DisplayName: "V"})
	_, err = v.f.PrivateClipByCode(v.ctx, modUser, code, typed.ID, ClipFileVideo)
	wantErr(t, err, ErrQuestionNotFound)
	// A failing person read.
	fdb := &faultyDB{inner: v.db, failAt: 2}
	_, err = v.facade(fdb).PrivateClipByCode(v.ctx, recorder2, code, DraftClip, ClipFileVideo)
	wantErr(t, err, errFault)
	fdb = &faultyDB{inner: v.db, failAt: 1}
	_, err = v.facade(fdb).PrivateClipByCode(v.ctx, recorder2, code, DraftClip, ClipFileVideo)
	wantErr(t, err, errFault)
	fdb = &faultyDB{inner: v.db, failAt: 2}
	_, err = v.facade(fdb).PrivateClipByCode(v.ctx, modUser, code, q, ClipFileVideo)
	wantErr(t, err, errFault)
	fdb = &faultyDB{inner: v.db, failAt: 2}
	_, err = v.facade(fdb).PublicClipByCode(v.ctx, code, q, "Hd8Qm2vX7pLk4Rt9Zs1Nc6Wy3Bf5Ju0E", ClipFileVideo)
	wantErr(t, err, errFault)
}

func TestVideoPurgeAndSweepFaults(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	q := v.recorded(recorder, "r1", "Q?")
	v.setPath(questionKey(q), true, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge)
	for n := 1; n <= 4; n++ {
		fdb := &faultyDB{inner: v.db, failAt: n}
		if err := v.facade(fdb).purgeClip(v.ctx, testShow, q); err == nil && n <= 3 {
			t.Fatalf("fault %d swallowed", n)
		}
	}
	// The sweep's query fails.
	fdb := &faultyDB{inner: v.db, failAt: 1}
	_, err := v.facade(fdb).SweepPurgedClips(v.ctx, testShow)
	wantErr(t, err, errFault)
	// Its purge fails.
	v2 := newRecordedQuestionEnv(t, false)
	q2 := v2.recorded(recorder, "r1", "Q?")
	v2.setPath(questionKey(q2), true, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge)
	v2.store.failDel = true
	n, err := v2.f.SweepPurgedClips(v2.ctx, testShow)
	wantErr(t, err, errFault)
	if n != 0 {
		t.Fatal(n)
	}
	// A question purged by another worker meanwhile is left as it is.
	v3 := newRecordedQuestionEnv(t, false)
	q3 := v3.recorded(recorder, "r1", "Q?")
	v3.setPath(questionKey(q3), true, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge)
	v3.store.files = v3.files
	hook := &deleteHook{fakeStore: v3.store, after: func() {
		v3.setPath(questionKey(q3), false, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge)
	}}
	v3.video.Store = hook
	v3.f = v3.facade(v3.db)
	if err := v3.f.purgeClip(v3.ctx, testShow, q3); err != nil {
		t.Fatal(err)
	}
	// Not purging: nothing to do.
	if err := v3.f.purgeClip(v3.ctx, testShow, q3); err != nil {
		t.Fatal(err)
	}
	_, err = v3.f.SweepPurgedClips(v3.ctx, testShow)
	if err != nil {
		t.Fatal(err)
	}
	if err := v3.f.purgeClip(v3.ctx, testShow, "q_nonexistent0000000"); err == nil {
		t.Fatal("a missing question purged")
	}
}

type deleteHook struct {
	*fakeStore
	after func()
	done  bool
}

func (d *deleteHook) Delete(ctx context.Context, key string, gen int64) error {
	err := d.fakeStore.Delete(ctx, key, gen)
	if !d.done {
		d.done = true
		d.after()
	}
	return err
}

func TestExpireShowClips(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	q := v.recorded(recorder, "r1", "Q?")
	if _, err := v.approve(q); err != nil {
		t.Fatal(err)
	}
	// A typed approved question shares the page.
	v.clock.tick()
	typed, _ := v.f.SubmitQuestion(v.ctx, viewer2, SubmitQuestionRequest{Show: testShow, RequestID: "t", Text: "T?", DisplayName: "V"})
	v.clock.tick()
	if _, err := v.f.ApproveQuestion(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: typed.ID}); err != nil {
		t.Fatal(err)
	}
	_, err := v.f.ExpireShowClips(v.ctx, testShow)
	wantErr(t, err, ErrInvalidState) // not ended
	v.endShow()
	_, err = v.f.ExpireShowClips(v.ctx, testShow)
	wantErr(t, err, ErrInvalidState) // under 30 days
	v.clock.t = v.clock.t.Add(dbo4amastage.ClipRetentionDays * 24 * time.Hour)
	before := v.open().V
	c, _ := v.clipNames(q)
	n, err := v.f.ExpireShowClips(v.ctx, testShow)
	if err != nil || n != 1 {
		t.Fatalf("expire: %d %v", n, err)
	}
	o := v.open()
	if o.V != before+1 || o.RemovedAt != o.V || o.Entries[0].Clip != "" || o.Entries[0].Sec != 0 || o.Entries[0].Text == "" {
		t.Fatalf("open: %+v", o)
	}
	if qq := v.question(q); qq.Video.Pub != "" || qq.Video.Purge || v.files.has(c) {
		t.Fatalf("question: %+v", qq.Video)
	}
	// A repeat changes nothing.
	if n, err := v.f.ExpireShowClips(v.ctx, testShow); err != nil || n != 0 || v.open().V != o.V {
		t.Fatalf("repeat: %d %v", n, err)
	}
	_, err = v.f.ExpireShowClips(v.ctx, dal4amastage.ShowRef{SpaceID: "space1", ShowID: "sh_x"})
	wantErr(t, err, ErrShowNotFound)
}

func TestExpireShowClips_ClosedPage(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	q := v.recorded(recorder, "r1", "Q?")
	if _, err := v.approve(q); err != nil {
		t.Fatal(err)
	}
	// Close page 0 by hand: the entries move to page-0.
	o := v.open()
	v.setRecord(dal4amastage.NewPageKey(testShow, 0), &dbo4amastage.PageDbo{Entries: o.Entries, ChangedAt: o.V})
	o.Entries, o.Page = []dbo4amastage.Entry{}, 1
	v.setRecord(dal4amastage.NewOpenKey(testShow), o)
	v.endShow()
	v.clock.t = v.clock.t.Add(31 * 24 * time.Hour)
	n, err := v.f.ExpireShowClips(v.ctx, testShow)
	if err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	page := v.page(0)
	if page.Entries[0].Clip != "" || page.ChangedAt != v.open().V || v.open().PageChangedAt["0"] != v.open().V {
		t.Fatalf("page: %+v", page)
	}
	// Faults: every one fails the step, none is swallowed.
	setup := func(e *env) {
		ve := &vEnv{env: e, ctx: context.Background()}
		ve.store, ve.files = videoOn(e)
		ve.show = createVideoFixtureShow(e)
		q := ve.recorded(recorder, "r1", "Q?")
		if _, err := ve.approve(q); err != nil {
			t.Fatal(err)
		}
		o := e.open()
		e.setRecord(dal4amastage.NewPageKey(testShow, 0), &dbo4amastage.PageDbo{Entries: o.Entries, ChangedAt: o.V})
		o.Entries, o.Page = []dbo4amastage.Entry{}, 1
		e.setRecord(dal4amastage.NewOpenKey(testShow), o)
		e.endShow()
		e.clock.t = e.clock.t.Add(31 * 24 * time.Hour)
	}
	for k := 1; ; k++ {
		e := newEnv(t)
		setup(e)
		db := &faultyDB{inner: e.db, failAt: k}
		_, err := e.facade(db).ExpireShowClips(context.Background(), testShow)
		if db.ops < k {
			if err != nil {
				t.Fatal(err)
			}
			break
		}
		wantErr(t, err, errFault)
	}
	// An entry with a clip whose question has none is an error.
	v2 := newRecordedQuestionEnv(t, false)
	v2.clock.tick()
	typed, _ := v2.f.SubmitQuestion(v2.ctx, viewer2, SubmitQuestionRequest{Show: testShow, RequestID: "t", Text: "T?", DisplayName: "V"})
	v2.clock.tick()
	if _, err := v2.f.ApproveQuestion(v2.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: typed.ID}); err != nil {
		t.Fatal(err)
	}
	o2 := v2.open()
	o2.Entries[0].Clip, o2.Entries[0].Sec, o2.Entries[0].Src = "Hd8Qm2vX7pLk4Rt9Zs1Nc6Wy3Bf5Ju0E", 5, dbo4amastage.TextSourceViewer
	v2.setRecord(dal4amastage.NewOpenKey(testShow), o2)
	v2.endShow()
	v2.clock.t = v2.clock.t.Add(31 * 24 * time.Hour)
	if _, err := v2.f.ExpireShowClips(v2.ctx, testShow); err == nil {
		t.Fatal("an inconsistent entry passed")
	}
	// A failing purge after the commit.
	v3 := newRecordedQuestionEnv(t, false)
	q3 := v3.recorded(recorder, "r1", "Q?")
	if _, err := v3.approve(q3); err != nil {
		t.Fatal(err)
	}
	v3.endShow()
	v3.clock.t = v3.clock.t.Add(31 * 24 * time.Hour)
	v3.store.failDel = true
	_, err = v3.f.ExpireShowClips(v3.ctx, testShow)
	wantErr(t, err, errFault)
}

func TestVideoByCode(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	code := v.show.Code
	ctx := v.ctx
	v.clock.tick()
	r, err := v.f.VideoChooseByCode(ctx, recorder, VideoByCodeRequest{Code: code, RequestID: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	v.clock.tick()
	checked, err := v.f.VideoCheckByCode(ctx, recorder, VideoByCodeRequest{Code: code, UploadID: r.UploadID})
	if err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	q, err := v.f.VideoSendByCode(ctx, recorder, VideoByCodeRequest{Code: code, UploadID: r.UploadID, CheckID: checked.CheckID, RequestID: "s1", Text: "Q?", DisplayName: "V"})
	if err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	if n, err := v.f.RejectAllFromPersonByCode(ctx, modUser, QuestionByCodeRequest{Code: code, QuestionID: q.ID}); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	v.clock.tick()
	r2, err := v.f.VideoChooseByCode(ctx, recorder2, VideoByCodeRequest{Code: code, RequestID: "r1"})
	if err != nil || r2 == nil {
		t.Fatal(err)
	}
	v.clock.tick()
	if err := v.f.VideoDiscardByCode(ctx, recorder2, VideoByCodeRequest{Code: code, UploadID: r2.UploadID}); err != nil {
		t.Fatal(err)
	}
	// Unknown code, sign-in, video off.
	_, err = v.f.VideoChooseByCode(ctx, recorder, VideoByCodeRequest{Code: "zzzzzz", RequestID: "r"})
	wantErr(t, err, ErrShowNotFound)
	wantErr(t, v.f.VideoDiscardByCode(ctx, Caller{}, VideoByCodeRequest{Code: code}), ErrUnauthenticated)
	_, err = v.f.VideoCheckByCode(ctx, recorder, VideoByCodeRequest{Code: "zzzzzz"})
	wantErr(t, err, ErrShowNotFound)
	_, err = v.f.VideoSendByCode(ctx, recorder, VideoByCodeRequest{Code: "zzzzzz"})
	wantErr(t, err, ErrShowNotFound)
	off := newEnv(t)
	_, err = off.f.VideoCheckByCode(ctx, recorder, VideoByCodeRequest{Code: code})
	wantErr(t, err, ErrVideoOff)
}

func TestRejectAllFromPerson_RecheckAndLimit(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.clock.tick()
	t1, _ := v.f.SubmitQuestion(v.ctx, recorder, SubmitQuestionRequest{Show: testShow, RequestID: "t1", Text: "T?", DisplayName: "V"})
	// A waiting text whose own-list status moved on is skipped.
	v.setPath(dal4amastage.NewPersonKey(testShow, recorder.UserID), dbo4amastage.QuestionApproved, dbo4amastage.FieldMine, t1.ID)
	v.clock.tick()
	if n, err := v.f.RejectAllFromPerson(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: t1.ID}); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	// Within the second, another action: too fast.
	v.clock.tick()
	t2, _ := v.f.SubmitQuestion(v.ctx, viewer2, SubmitQuestionRequest{Show: testShow, RequestID: "t2", Text: "T?", DisplayName: "V"})
	if _, err := v.f.RejectQuestion(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: t2.ID}); err != nil {
		t.Fatal(err)
	}
	_, err := v.f.RejectAllFromPerson(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: t1.ID})
	wantErr(t, err, ErrTooFast)
	// The role is checked again on a retried attempt.
	roles := &flipRoles{}
	f := newFacade(&retryDB{inner: v.db}, Options{Now: v.clock.now, Roles: roles, Video: v.f.video})
	v.clock.tick()
	_, err = f.RejectAllFromPerson(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: t1.ID})
	wantErr(t, err, ErrForbidden)
}

// flipRoles answers moderator once, then nothing.
type flipRoles struct{ n int }

func (r *flipRoles) ParticipantRoles(context.Context, coretypes.SpaceID, string, string) ([]string, error) {
	r.n++
	if r.n == 1 {
		return []string{ParticipantRoleModerator}, nil
	}
	return nil, nil
}

// retryDB runs each transaction function twice, as a store does on a
// conflict; the first attempt's error is dropped.
type retryDB struct{ inner dal.DB }

func (d *retryDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	_ = d.inner.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = f(ctx, tx)
		return errFault // roll back the first attempt
	}, options...)
	return d.inner.RunReadwriteTransaction(ctx, f, options...)
}

func (d *retryDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadonlyTransaction(ctx, f, options...)
}

func TestPrivateClip_EveryReadFault(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	q := v.recorded(recorder, "r1", "Q?")
	for _, target := range []string{q, DraftClip} {
		for n := 1; n <= 8; n++ {
			fdb := &faultyDB{inner: v.db, failAt: n}
			_, err := v.facade(fdb).PrivateClipByCode(v.ctx, recorder, v.show.Code, target, ClipFileVideo)
			if fdb.ops >= n {
				wantErr(t, err, errFault)
			}
		}
	}
}

func TestScheduledRecordedQuestionPurgeAfterRestart(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	id := v.recorded(recorder, "first", "First?")
	keep := v.recorded(recorder2, "kept", "Keep?")
	if _, err := v.approve(keep); err != nil {
		t.Fatal(err)
	}
	video, still := v.clipNames(id)
	keepVideo, keepStill := v.clipNames(keep)
	v.store.failDel = true
	v.clock.tick()
	_, err := v.f.RejectQuestion(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: id})
	wantErr(t, err, errFault)
	v.endShow()
	v.clock.t = v.clock.t.Add(2 * time.Minute)
	if _, err := v.f.CountUsage(v.ctx, testShow); err != nil || v.showRec().SweepAt != nil {
		t.Fatalf("expected terminal counted show: %v", err)
	}
	// Turning off the global reader leaves a denied clip private and marked.
	if _, err := v.f.SweepShows(v.ctx, v.clock.now()); err != nil || !v.question(id).Video.Purge {
		t.Fatalf("disabled recovery: %v", err)
	}
	v.video.RetryMarkedClips = true
	f := v.facade(v.db)
	_, err = f.SweepShows(v.ctx, v.clock.now())
	wantErr(t, err, errFault)
	if !v.question(id).Video.Purge || !v.files.has(video) || !v.files.has(still) {
		t.Fatal("failed removal lost its marker or original files")
	}
	v.store.failDel = false
	f = v.facade(v.db)
	if _, err := f.SweepShows(v.ctx, v.clock.now()); err != nil {
		t.Fatal(err)
	}
	if v.question(id).Video.Purge || v.files.has(video) || v.files.has(still) || !v.files.has(keepVideo) || !v.files.has(keepStill) {
		t.Fatal("scheduled sweep must remove only the marked original files")
	}
}

func TestExpiredApprovedClipDeniedBeforeDeletion(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	id := v.recorded(recorder, "approved", "Question?")
	q, err := v.approve(id)
	if err != nil {
		t.Fatal(err)
	}
	v.endShow()
	fault := v.facade(&faultyDB{inner: v.db, failAt: 2})
	fault.codes.put(v.show.Code, testShow, v.clock.now(), v.clock.now())
	_, err = fault.PublicClipByCode(v.ctx, v.show.Code, id, q.Video.Pub, ClipFileVideo)
	wantErr(t, err, errFault)
	deadline := v.showRec().EndedAt.Add(dbo4amastage.ClipRetentionDays * 24 * time.Hour)
	for _, early := range []bool{true, false} {
		v.clock.t = deadline
		if early {
			v.clock.t = deadline.Add(-time.Nanosecond)
		}
		for _, file := range []string{ClipFileVideo, ClipFileStill} {
			_, publicErr := v.f.PublicClipByCode(v.ctx, v.show.Code, id, q.Video.Pub, file)
			_, staffErr := v.f.PrivateClipByCode(v.ctx, modUser, v.show.Code, id, file)
			if early {
				if publicErr != nil || staffErr != nil {
					t.Fatalf("before retention deadline: %v, %v", publicErr, staffErr)
				}
			} else {
				wantErr(t, publicErr, ErrQuestionNotFound)
				wantErr(t, staffErr, ErrQuestionNotFound)
			}
		}
	}
	clip, _ := v.clipNames(id)
	if !v.files.has(clip) {
		t.Fatal("a playback request must never delete the original")
	}
}

func TestV13RemovalSurvivesStorageFailureAtDeadline(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	id := v.recorded(recorder, "original", "Keep the written question?")
	q, err := v.approve(id)
	if err != nil {
		t.Fatal(err)
	}
	v.endShow()
	v.clock.t = v.showRec().EndedAt.Add(dbo4amastage.ClipRetentionDays * 24 * time.Hour)
	v.store.failDel = true
	_, err = v.f.ExpireShowClips(v.ctx, testShow)
	wantErr(t, err, errFault)
	after := v.question(id)
	if !after.Video.Purge || after.Video.Pub != "" || after.Text != q.Text || v.open().Entries[0].Clip != "" {
		t.Fatal("retention transaction failed to retire only the approved playback")
	}
	v.video.RetryMarkedClips = true
	v.store.failDel = false
	fresh := v.facade(v.db)
	if _, err := fresh.SweepShows(v.ctx, v.clock.now()); err != nil {
		t.Fatal(err)
	}
	clip, still := v.clipNames(id)
	if v.question(id).Video.Purge || v.files.has(clip) || v.files.has(still) {
		t.Fatal("cold tick failed to finish V13's marked deletion")
	}
}

func TestMarkedClipSweepBoundsAndInvalidOriginal(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.video.RetryMarkedClips = true
	f := v.facade(v.db)
	id := v.recorded(recorder, "clip", "Clip?")
	v.setPath(questionKey(id), true, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge)
	v.setPath(questionKey(id), "../other", dbo4amastage.FieldVideo, "clipKey")
	wantErr(t, f.retryMarkedClips(v.ctx), ErrInvalidState)
	if !v.question(id).Video.Purge {
		t.Fatal("malformed original must remain marked for repair")
	}
	cancelled, cancel := context.WithCancel(v.ctx)
	cancel()
	wantErr(t, f.retryMarkedClips(cancelled), context.Canceled)
	f = v.facade(&faultyDB{inner: v.db, failAt: 1})
	wantErr(t, f.retryMarkedClips(v.ctx), errFault)
}

func TestMarkedClipSweepWalksPastUnrelatedPage(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	marked := map[string]any{"video": map[string]any{"purge": true}}
	for i := range SweepBatch {
		parent := record.NewKeyWithID("anotherExtension", fmt.Sprint(i))
		v.setRecord(record.NewKeyWithParentAndID(parent, "questions", "shared"), &marked)
	}
	v.setRecord(record.NewKeyWithID("questions", "loose"), &marked)
	id := v.recorded(recorder, "owned", "Original?")
	v.setPath(questionKey(id), true, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge)
	if err := v.facade(v.db).retryMarkedClips(v.ctx); err != nil {
		t.Fatal(err)
	}
	if v.question(id).Video.Purge {
		t.Fatal("foreign keys used the allowance for the original")
	}

}

func TestMarkedClipSweepInterruptsBetweenOriginals(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	id := v.recorded(recorder, "one", "First?")
	other := v.recorded(recorder2, "two", "Second?")
	for _, name := range []string{id, other} {
		v.setPath(questionKey(name), true, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge)
	}
	ctx, cancel := context.WithCancel(v.ctx)
	defer cancel()
	v.video.Store = &deleteHook{fakeStore: v.store, after: cancel}
	f := v.facade(v.db)
	wantErr(t, f.retryMarkedClips(ctx), context.Canceled)
}

// A malformed key must never construct an object path outside this show.
func TestPurgeRefusesMalformedStoredStamp(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	id := v.recorded(recorder, "original", "Question?")
	v.setPath(questionKey(id), true, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge)
	v.setPath(dal4amastage.NewShowKey(testShow), strings.Repeat("/", 23), dbo4amastage.FieldStampID)
	wantErr(t, v.f.purgeClip(v.ctx, testShow, id), ErrInvalidState)
}

func TestMarkedClipSweepBoundsSuccessfulOriginals(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	question := v.recorded(recorder, "template", "Question?")
	q := v.question(question)
	q.Video.Purge = true
	for i := 0; i < SweepBatch+1; i++ {
		id := fmt.Sprintf("q_%018d", i)
		q.Video.ClipKey = fmt.Sprintf("k_%032d", i)
		v.setRecord(questionKey(id), q)
	}
	if err := v.f.retryMarkedClips(v.ctx); err != nil {
		t.Fatal(err)
	}
	last := fmt.Sprintf("q_%018d", SweepBatch)
	if !v.question(last).Video.Purge || v.question("q_000000000000000000").Video.Purge {
		t.Fatal("tick exceeded or failed to use its allowance")
	}
	if err := v.facade(v.db).retryMarkedClips(v.ctx); err != nil || v.question(last).Video.Purge {
		t.Fatalf("next cold sweep: %v", err)
	}
}
