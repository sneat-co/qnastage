package facade4amastage

import (
	"testing"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

func TestCountLegacyVideoWithTypedQuestionsAndOriginalBoardStamp(t *testing.T) {
	for _, stamp := range []string{"", "legacy"} {
		v := newRecordedQuestionEnv(t, false)
		id := v.submitAs(viewer1, "typed", "A typed question?")
		v.endShow()
		v.clock.t = v.clock.t.Add(countWait)
		v.setPath(dal4amastage.NewShowKey(testShow), stamp, dbo4amastage.FieldStampID)
		writer := v.facade(v.db)
		writer.video = nil
		boardStamp := v.open().StampID
		usage, err := writer.CountUsage(v.ctx, testShow)
		if err != nil || usage.Questions != 1 || usage.Participants != 1 {
			t.Fatalf("legacy show stamp %q: usage=%+v err=%v", stamp, usage, err)
		}
		if v.open().StampID != boardStamp || v.stamp().State != dbo4amastage.StampEnded || v.question(id).Video != nil || v.showRec().Usage == nil {
			t.Fatal("terminal count changed the original board stamp or typed question")
		}
	}
}

func TestCountMissingShowStampRetainsHiddenOriginal(t *testing.T) {
	for _, marked := range []bool{false, true} {
		v := newRecordedQuestionEnv(t, false)
		id := v.recorded(recorder, "hidden", "Private?")
		if _, err := v.approve(id); err != nil {
			t.Fatal(err)
		}
		v.clock.tick()
		if _, err := v.f.HideQuestion(v.ctx, modUser, qreq(id)); err != nil {
			t.Fatal(err)
		}
		if v.showRec().ClipsHeld != 0 || v.question(id).Video.Pub != "" {
			t.Fatal("hidden original still held or public")
		}
		v.endShow()
		v.clock.t = v.clock.t.Add(countWait)
		v.setPath(dal4amastage.NewShowKey(testShow), "legacy", dbo4amastage.FieldStampID)
		v.setPath(questionKey(id), marked, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge)
		v.store.failDel = true
		writer := v.facade(v.db)
		writer.video = nil
		_, err := writer.CountUsage(v.ctx, testShow)
		wantErr(t, err, ErrInvalidState)
		clip, still := v.clipNames(id)
		if s := v.showRec(); s.Usage != nil || s.SweepAt == nil || !v.files.has(clip) || !v.files.has(still) || v.question(id).Video.Purge != marked {
			t.Fatal("invalid original consumed the count or changed the stored files or purge mark")
		}
	}
}

func TestCountLegacyVideoCannotProveAbsenceOnReadError(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.submitAs(viewer1, "typed", "Typed question?")
	v.endShow()
	v.clock.t = v.clock.t.Add(countWait)
	v.setPath(dal4amastage.NewShowKey(testShow), "", dbo4amastage.FieldStampID)
	// Fail each bounded recording lookup after the show and question count.
	for _, failAt := range []int{3, 4} {
		_, err := v.facade(&faultyDB{inner: v.db, failAt: failAt}).CountUsage(v.ctx, testShow)
		wantErr(t, err, errFault)
		if s := v.showRec(); s.Usage != nil || s.SweepAt == nil {
			t.Fatal("unproved clip absence retired discovery")
		}
	}
}
