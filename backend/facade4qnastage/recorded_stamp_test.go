package facade4qnastage

import (
	"errors"
	"maps"
	"testing"

	"github.com/sneat-co/qnastage/backend/clipcheck4qnastage/cliptest"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

const otherRecordingStamp = "st_01234567890123456789"

func TestRecordingAdmissionStamp(t *testing.T) {
	for _, tc := range []struct{ name, controls, show string }{
		{"missing_show", "original", ""},
		{"missing_controls", "", "original"},
		{"empty", "", ""},
		{"malformed", "st_short", "st_short"},
		{"invalid_character", "st_1234567890123456789/", "st_1234567890123456789/"},
		{"other_controls", otherRecordingStamp, "original"},
		{"other_show", "original", otherRecordingStamp},
	} {
		for _, stage := range []string{"choose", "choose_replay", "check", "check_replay", "send", "send_replay"} {
			t.Run(tc.name+"/"+stage, func(t *testing.T) {
				v := newRecordedQuestionEnv(t, true)
				req := VideoByCodeRequest{Code: v.show.Code, RequestID: "take", Text: "A question?", DisplayName: "Viewer"}
				if stage != "choose" {
					draft := v.choose(recorder, req.RequestID)
					req.UploadID = draft.UploadID
					v.upload(draft, cliptest.MP4(1000, 1), cliptest.JPEG(10, 10))
				}
				if stage == "send" || stage == "send_replay" || stage == "check_replay" {
					check, err := v.check(recorder)
					if err != nil {
						t.Fatal(err)
					}
					req.CheckID = check.CheckID
				}
				if stage == "send_replay" {
					if _, err := v.f.VideoSendByCode(v.ctx, recorder, req); err != nil {
						t.Fatal(err)
					}
				}
				if tc.controls != "original" {
					v.setPath(dal4qnastage.NewControlsKey(testShow), tc.controls, dbo4qnastage.FieldStampID)
				}
				if tc.show != "original" {
					v.setPath(dal4qnastage.NewShowKey(testShow), tc.show, dbo4qnastage.FieldStampID)
				}
				qid := questionID(recorder.UserID, req.RequestID)
				records := func() map[string]string {
					return v.snapshot(dal4qnastage.NewPersonKey(testShow, recorder.UserID), dal4qnastage.NewQuestionKey(testShow, qid))
				}
				before := records()
				links, writes, deletes, ai := len(v.store.uploads), len(v.files.writes), len(v.store.deleted), v.writer.n()
				var err error
				switch stage {
				case "choose", "choose_replay":
					_, err = v.f.VideoChooseByCode(v.ctx, recorder, req)
				case "check", "check_replay":
					_, err = v.f.VideoCheckByCode(v.ctx, recorder, req)
				default:
					q, sendErr := v.f.VideoSendByCode(v.ctx, recorder, req)
					err = sendErr
					if stage == "send_replay" && (q == nil || q.ID != qid) {
						t.Fatalf("lost original committed answer: %v", err)
					}
				}
				want := ErrInvalidState
				if stage == "send_replay" {
					want = nil
				}
				if !errors.Is(err, want) || !maps.Equal(before, records()) || links != len(v.store.uploads) || writes != len(v.files.writes) || deletes != len(v.store.deleted) || ai != v.writer.n() {
					t.Fatalf("got %v, want %v; new links=%d copies=%d deletes=%d AI calls=%d persisted change=%t", err, want, len(v.store.uploads)-links, len(v.files.writes)-writes, len(v.store.deleted)-deletes, v.writer.n()-ai, !maps.Equal(before, records()))
				}
			})
		}
	}
}

func TestRecordingStampChangedBeforeCheckCommit(t *testing.T) {
	for _, changeBoth := range []bool{false, true} {
		v := newRecordedQuestionEnv(t, true)
		r := v.choose(recorder, "take")
		v.upload(r, cliptest.MP4(1000, 1), cliptest.JPEG(10, 10))
		v.video.Files = &hookFiles{fakeFiles: v.files, after: func() {
			v.setPath(dal4qnastage.NewControlsKey(testShow), otherRecordingStamp, dbo4qnastage.FieldStampID)
			if changeBoth {
				v.setPath(dal4qnastage.NewShowKey(testShow), otherRecordingStamp, dbo4qnastage.FieldStampID)
			}
		}}
		v.f = v.facade(v.db)
		_, err := v.check(recorder)
		wantErr(t, err, ErrInvalidState)
		p := v.person(recorder.UserID)
		if p.Draft == nil || p.Draft.State != dbo4qnastage.DraftChecking || p.Recordings != 1 || p.AITexts != 0 || v.showRec().AIRuns != 0 || v.writer.n() != 0 {
			t.Fatal("changed stamp committed checked draft or AI allowance")
		}
		for _, key := range v.files.writes {
			if v.files.has(key) {
				t.Fatalf("uncommitted private copy retained: %s", key)
			}
		}
	}
}

// A failed recording submission on an incomplete historical show must leave
// its normal text-only usage count deliverable by the stock host.
func TestRefusedRecordingPreservesStockCount(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.submitAs(viewer1, "typed", "A typed question?")
	r := v.choose(recorder, "take")
	v.upload(r, cliptest.MP4(1000, 1), cliptest.JPEG(10, 10))
	if _, err := v.check(recorder); err != nil {
		t.Fatal(err)
	}
	v.setPath(dal4qnastage.NewShowKey(testShow), "", dbo4qnastage.FieldStampID)
	_, err := v.send(recorder, "submit", "A recorded question?")
	if !errors.Is(err, ErrInvalidState) {
		t.Errorf("send with missing stamp: %v", err)
	}
	v.endShow()
	v.clock.t = v.clock.t.Add(countWait)
	stock := v.facade(v.db)
	stock.video = nil
	usage, err := stock.CountUsage(v.ctx, testShow)
	if err != nil || usage.Questions != 1 {
		t.Fatalf("stock count: %+v, %v", usage, err)
	}
}
