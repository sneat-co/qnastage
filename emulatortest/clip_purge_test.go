//go:build emulator

package emulatortest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
)

type purgeObjects struct {
	f.ClipFiles
	f.ClipUploadStore
	present map[string]bool
	failKey string
}

func (o *purgeObjects) Delete(_ context.Context, key string, _ int64) error {
	if key == o.failKey {
		return errors.New("synthetic still delete failure")
	}
	delete(o.present, key)
	return nil
}

func TestRecordedPurgeAfterColdRestartAndAcrossSpaces(t *testing.T) {
	ctx := context.Background()
	db := emulatorDB(t)
	clock := start()
	first := dal4amastage.ShowRef{SpaceID: "space1", ShowID: "same-show"}
	second := dal4amastage.ShowRef{SpaceID: "space2", ShowID: first.ShowID}
	id := "q_" + strings.Repeat("q", 18)
	clipKey := "k_" + strings.Repeat("k", 32)
	stamp := func(letter string) string { return "st_" + strings.Repeat(letter, 20) }
	path := func(letter string) string { return "clip/" + stamp(letter) + "/" + clipKey }
	store := &purgeObjects{present: map[string]bool{}, failKey: path("a") + ".jpg"}
	o := f.Options{Now: clock.now, Video: &f.VideoOptions{Files: store, Store: store, ClipKeySecret: bytes.Repeat([]byte{1}, 32), RetryMarkedClips: true}}
	marked := &dbo4amastage.QuestionDbo{Text: "Recorded?", Status: dbo4amastage.QuestionRejected, TextSource: dbo4amastage.TextSourceViewer,
		Video: &dbo4amastage.QuestionVideo{ClipKey: clipKey, Purge: true, Seconds: 5, Bytes: 128, ClipTag: "clip", StillTag: "still", ClipSha: strings.Repeat("a", 64), StillSha: strings.Repeat("b", 64)}}
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for i := range f.SweepBatch {
			// A different extension has identically named collections and fields.
			foreignParent := record.NewKeyWithID("arbitrary", fmt.Sprint(i))
			key := record.NewKeyWithParentAndID(foreignParent, "questions", id)
			if err := tx.Set(ctx, record.NewRecordWithData(key, marked)); err != nil {
				return err
			}
		}
		for i, show := range []dal4amastage.ShowRef{first, second} {
			letter := []string{"a", "b"}[i]
			showRecord := &dbo4amastage.ShowDbo{Kind: dbo4amastage.ShowKind, State: dbo4amastage.ShowStateEnded, EndedAt: &clock.t, StampID: stamp(letter), Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}}
			if err := tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(show), showRecord)); err != nil {
				return err
			}
			if err := tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewQuestionKey(show, id), marked)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".jpg", ".mp4"} {
		for _, letter := range []string{"a", "b"} {
			store.present[path(letter)+ext] = true
		}
	}
	for run := range 2 {
		worker := f.NewFacade(db, o)
		_, err := worker.SweepShows(ctx, clock.t)
		if run == 0 {
			if err == nil || !store.present[store.failKey] || store.present[path("a")+".mp4"] || store.present[path("b")+".jpg"] ||
				read[dbo4amastage.QuestionDbo](t, db, dal4amastage.NewQuestionKey(second, id)).Video.Purge {
				t.Fatalf("wrong first-pass disposition: err=%v files=%v", err, store.present)
			}
			store.failKey = ""
		} else if err != nil || len(store.present) != 0 || read[dbo4amastage.QuestionDbo](t, db, dal4amastage.NewQuestionKey(first, id)).Video.Purge {
			t.Fatalf("lost original mark after restart: %v, files %v", err, store.present)
		}
	}
}

func TestRecordedCountAndColdWorkerUseCommittedPrivateMarks(t *testing.T) {
	ctx := context.Background()
	db := emulatorDB(t)
	c := start()
	store := &purgeObjects{present: map[string]bool{}}
	o := f.Options{Now: c.now, Roles: roles{}, Happenings: happenings{}, SpaceRoles: spaceRoles{}, ShowEntries: showEntries{},
		Video: &f.VideoOptions{Store: store, Files: store, ClipKeySecret: bytes.Repeat([]byte{1}, 32), RetryMarkedClips: true}}
	product := f.NewFacade(db, o)
	show, original := publish(t, ctx, product, db, "recorded-v12-terminal-count", friday)
	id := "q_" + strings.Repeat("p", 18)
	key := "k_" + strings.Repeat("q", 32)
	q := &dbo4amastage.QuestionDbo{Text: "Private?", TextSource: dbo4amastage.TextSourceViewer, Status: dbo4amastage.QuestionPending, Video: &dbo4amastage.QuestionVideo{
		ClipKey: key, Seconds: 10, Bytes: 100, ClipTag: "clip", StillTag: "still", ClipSha: strings.Repeat("a", 64), StillSha: strings.Repeat("b", 64)}}
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Update(ctx, dal4amastage.NewShowKey(show), []update.Update{update.ByFieldName("state", dbo4amastage.ShowStateLive), update.ByFieldName("level", &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo})}); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewQuestionKey(show, id), q))
	}); err != nil {
		t.Fatal(err)
	}
	prefix := "clip/" + original.StampID + "/" + key
	for _, ext := range []string{".mp4", ".jpg"} {
		store.present[prefix+ext] = true
	}
	store.failKey = prefix + ".mp4"
	c.tick()
	if _, err := product.EndShow(ctx, organiser, show); err != nil {
		t.Fatal(err)
	}
	c.add(time.Minute)
	writerOptions := o
	writerOptions.Video = nil
	writer := f.NewFacade(db, writerOptions)
	usage, err := writer.CountUsage(ctx, show)
	if err != nil || usage.Questions != 1 || !read[dbo4amastage.QuestionDbo](t, db, dal4amastage.NewQuestionKey(show, id)).Video.Purge {
		t.Fatal("terminal count lost private marker", usage, err)
	}
	cold := f.NewFacade(db, o)
	if _, err = cold.SweepShows(ctx, c.now()); err == nil || !store.present[store.failKey] {
		t.Fatal("transient object deletion was acknowledged")
	}
	store.failKey = ""
	cold = f.NewFacade(db, o)
	if _, err = cold.SweepShows(ctx, c.now()); err != nil || len(store.present) != 0 || read[dbo4amastage.QuestionDbo](t, db, dal4amastage.NewQuestionKey(show, id)).Video.Purge {
		t.Fatal("cold recovery did not drain original", err)
	}
}

func TestRecordedCountLegacyBoardStampOnPhysicalQuestions(t *testing.T) {
	ctx := t.Context()
	db := emulatorDB(t)
	c := start()
	product := f.NewFacade(db, f.Options{Now: c.now, Roles: roles{}, Happenings: happenings{}, SpaceRoles: spaceRoles{}, ShowEntries: showEntries{}})
	for _, kind := range []string{"typed", "hidden", "marked"} {
		show, _ := publish(t, ctx, product, db, "legacy-typed-count-"+kind, friday)
		key := dal4amastage.NewShowKey(show)
		q := &dbo4amastage.QuestionDbo{Text: "Typed question?", Status: dbo4amastage.QuestionPending}
		if kind != "typed" {
			q.Status = dbo4amastage.QuestionHidden
			q.TextSource = dbo4amastage.TextSourceViewer
			q.Video = &dbo4amastage.QuestionVideo{ClipKey: "k_" + strings.Repeat("a", 32), Seconds: 10, Bytes: 100, ClipTag: "clip", StillTag: "still", ClipSha: strings.Repeat("a", 64), StillSha: strings.Repeat("b", 64), Purge: kind == "marked"}
		}
		if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			if err := tx.Update(ctx, key, []update.Update{update.ByFieldName("state", dbo4amastage.ShowStateLive), update.ByFieldName("level", &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo})}); err != nil {
				return err
			}
			return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewQuestionKey(show, "q_"+strings.Repeat("b", 18)), q))
		}); err != nil {
			t.Fatal(err)
		}
		c.tick()
		if _, err := product.EndShow(ctx, organiser, show); err != nil {
			t.Fatal(err)
		}
		c.add(time.Minute)
		if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, key, []update.Update{update.DeleteByFieldName(dbo4amastage.FieldStampID)})
		}); err != nil {
			t.Fatal(err)
		}
		usage, err := product.CountUsage(ctx, show)
		if kind == "typed" {
			if err != nil || usage.Questions != 1 {
				t.Fatalf("typed legacy count: %+v %v", usage, err)
			}
		} else if !errors.Is(err, f.ErrInvalidState) || read[dbo4amastage.ShowDbo](t, db, key).Usage != nil {
			t.Fatalf("%s original lost its recovery fence: %+v %v", kind, usage, err)
		}
	}
}
