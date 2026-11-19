package facade4askstage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/clipcheck4askstage/cliptest"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

var (
	recorder   = Caller{UserID: "u_v1", FullSignIn: true}
	recorder2  = Caller{UserID: "u_v2", FullSignIn: true}
	testSecret = []byte("0123456789abcdef0123456789abcdef")
)

// Unknown but well-formed IDs let tests exercise missing drafts and shows.
const unknownUpload = "up_01234567890123456789"
const unknownCheck = "at_01234567890123456789"

// vEnv is a published show with video switched on.
type vEnv struct {
	uploads map[string]string
	checks  map[string]string
	*env
	store  *fakeStore
	files  *fakeFiles
	writer *spyWriter
	show   *dbo4askstage.ShowDbo
	ctx    context.Context
}

// This draft predates paid publication. Seed its result for the clip tests.
func createVideoFixtureShow(e *env) *dbo4askstage.ShowDbo {
	e.t.Helper()
	s := e.createShow()
	s.Level = &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}
	e.setRecord(dal4askstage.NewShowKey(testShow), s)
	return s
}

// newRecordedQuestionEnv publishes testShow and switches video on, with the AI
// privacy switch as aiOn says and a spy behind it.
func newRecordedQuestionEnv(t *testing.T, aiOn bool) *vEnv {
	t.Helper()
	e := newEnv(t)
	show := createVideoFixtureShow(e)
	files := newFakeFiles()
	v := &vEnv{env: e, store: &fakeStore{files: files}, files: files, writer: &spyWriter{text: "How do you keep your voice steady on long streams?"}, show: show, ctx: context.Background()}
	e.video = &VideoOptions{Store: v.store, Files: files, ClipKeySecret: testSecret, AI: VideoAI{Enabled: aiOn, Writer: v.writer}}
	e.f = e.facade(e.db)
	return v
}

func (v *vEnv) choose(c Caller, rid string) *ChooseResult {
	v.t.Helper()
	v.clock.tick()
	r, err := v.f.VideoChoose(v.ctx, c, VideoRequest{Show: testShow, RequestID: rid})
	if err != nil {
		v.t.Fatalf("VideoChoose: %v", err)
	}
	if v.uploads == nil {
		v.uploads = make(map[string]string)
	}
	v.uploads[c.UserID] = r.UploadID
	delete(v.checks, c.UserID)
	return r
}

func (v *vEnv) take(c Caller) VideoRequest {
	id := v.uploads[c.UserID]
	if id == "" {
		id = unknownUpload
	}
	return VideoRequest{Show: testShow, UploadID: id}
}

// upload puts the phone's two files under the draft's quarantine names.
func (v *vEnv) upload(r *ChooseResult, clip, still []byte) {
	c, s := draftKeys(v.show.StampID, r.UploadID)
	if clip != nil {
		v.files.put(c, clip)
	}
	if still != nil {
		v.files.put(s, still)
	}
}

func (v *vEnv) check(c Caller) (*CheckResult, error) {
	v.clock.tick()
	result, err := v.f.VideoCheck(v.ctx, c, v.take(c))
	if err == nil {
		if v.checks == nil {
			v.checks = make(map[string]string)
		}
		v.checks[c.UserID] = result.CheckID
	}
	return result, err
}

func (v *vEnv) send(c Caller, rid, text string) (*QuestionResult, error) {
	v.clock.tick()
	take := v.take(c)
	take.RequestID = rid
	check := v.checks[c.UserID]
	if check == "" {
		check = unknownCheck
	}
	return v.f.VideoSend(v.ctx, c, SendVideoRequest{VideoRequest: take, CheckID: check, Text: text, DisplayName: "Viewer 12"})
}

// recorded runs V1, the upload, V3 and V5 for c: a waiting video question.
func (v *vEnv) recorded(c Caller, rid, text string) string {
	v.t.Helper()
	r := v.choose(c, rid)
	v.upload(r, cliptest.MP4(21000, 1), cliptest.JPEG(320, 180))
	if _, err := v.check(c); err != nil {
		v.t.Fatalf("VideoCheck: %v", err)
	}
	q, err := v.send(c, rid+"-send", text)
	if err != nil {
		v.t.Fatalf("VideoSend: %v", err)
	}
	v.qids = append(v.qids, q.ID)
	return q.ID
}

func (v *vEnv) showRec() *dbo4askstage.ShowDbo {
	return readRecord[dbo4askstage.ShowDbo](v.t, v.db, dal4askstage.NewShowKey(testShow))
}

func (v *vEnv) approve(q string) (*dbo4askstage.QuestionDbo, error) {
	v.clock.tick()
	qv := v.question(q).Video
	return v.f.ApproveQuestion(v.ctx, modUser, QuestionRequest{Show: testShow, QuestionID: q, ClipTag: qv.ClipTag, StillTag: qv.StillTag})
}

func TestVideo_OffByDefault(t *testing.T) {
	e := newEnv(t)
	createVideoFixtureShow(e)
	ctx := context.Background()
	r := VideoRequest{Show: testShow, RequestID: "r1"}
	_, err := e.f.VideoChoose(ctx, recorder, r)
	wantErr(t, err, ErrVideoOff)
	wantErr(t, e.f.VideoDiscard(ctx, recorder, r), ErrVideoOff)
	_, err = e.f.VideoCheck(ctx, recorder, r)
	wantErr(t, err, ErrVideoOff)
	_, err = e.f.VideoSend(ctx, recorder, SendVideoRequest{VideoRequest: r})
	wantErr(t, err, ErrVideoOff)
	_, err = e.f.RejectAllFromPerson(ctx, modUser, QuestionRequest{Show: testShow})
	wantErr(t, err, ErrVideoOff)
	_, err = e.f.PublicClipByCode(ctx, "x", "q", "p", "mp4")
	wantErr(t, err, ErrVideoOff)
	_, err = e.f.SweepPurgedClips(ctx, testShow)
	wantErr(t, err, ErrVideoOff)
	_, err = e.f.ExpireShowClips(ctx, testShow)
	wantErr(t, err, ErrVideoOff)
	// A store without its secret, or without its files, does not switch it on.
	for _, o := range []*VideoOptions{{Store: &fakeStore{}, Files: newFakeFiles()}, {Store: &fakeStore{}, ClipKeySecret: testSecret}, {Files: newFakeFiles(), ClipKeySecret: testSecret}} {
		f := newFacade(e.db, Options{Video: o})
		if f.video != nil {
			t.Fatal("an unusable video option switched video on")
		}
	}
	// A typed question is moderated with no video store at all (purgeAfter).
	if err := e.f.purgeAfter(ctx, testShow, "q", &dbo4askstage.QuestionDbo{Video: &dbo4askstage.QuestionVideo{Purge: true}}); err != nil {
		t.Fatal(err)
	}
}

func TestVideoIntakeRequiresVideoShow(t *testing.T) {
	for _, tc := range []struct {
		name  string
		level *dbo4askstage.ShowLevel
	}{{"text", &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelText}}, {"legacy", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			v := newRecordedQuestionEnv(t, false)
			setLevel := func(level *dbo4askstage.ShowLevel) {
				s := v.showRec()
				s.Level = level
				v.setRecord(dal4askstage.NewShowKey(testShow), s)
			}
			setLevel(tc.level)
			req := VideoByCodeRequest{Code: v.show.Code, RequestID: "record"}
			_, err := v.f.VideoChooseByCode(v.ctx, recorder, req)
			wantErr(t, err, ErrVideoOff)
			if len(v.store.uploads) != 0 || exists(t, v.db, dal4askstage.NewPersonKey(testShow, recorder.UserID)) {
				t.Fatal("refused capture issued an upload or created a person")
			}
			// A draft from an older writer must not become a new text-show question.
			video := &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}
			setLevel(video)
			r := v.choose(recorder, "draft")
			v.upload(r, cliptest.MP4(1000, 1), cliptest.JPEG(10, 10))
			req.UploadID = r.UploadID
			setLevel(tc.level)
			_, err = v.f.VideoCheckByCode(v.ctx, recorder, req)
			wantErr(t, err, ErrVideoOff)
			setLevel(video)
			if _, err = v.check(recorder); err != nil {
				t.Fatal(err)
			}
			setLevel(tc.level)
			req.CheckID = v.checks[recorder.UserID]
			req.RequestID, req.Text, req.DisplayName = "send", "A question?", "Viewer"
			_, err = v.f.VideoSendByCode(v.ctx, recorder, req)
			wantErr(t, err, ErrVideoOff)
			if v.showRec().ClipsHeld != 0 || len(v.person(recorder.UserID).Pending) != 0 {
				t.Fatal("refused send changed the show or question queue")
			}
			if err = v.f.VideoDiscardByCode(v.ctx, recorder, req); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVideoChoose(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	r := v.choose(recorder, "r1")
	clip, still := draftKeys(v.show.StampID, r.UploadID)
	if !strings.HasPrefix(r.UploadID, "up_") || r.Recordings != 1 || r.Clip.URL != "https://r2.test/"+clip || r.Still.URL != "https://r2.test/"+still {
		t.Fatalf("choose: %+v", r)
	}
	if r.Clip.Method != "PUT" || r.Clip.Headers["Content-Type"] != "video/mp4" || !r.Clip.ExpiresAt.Equal(v.clock.now().Add(5*time.Minute)) {
		t.Fatalf("link: %+v", r.Clip)
	}
	p := v.person(recorder.UserID)
	if p.Draft == nil || p.Draft.State != dbo4askstage.DraftUploading || p.Draft.RequestID != "r1" || !p.Draft.ExpiresAt.Equal(r.ExpiresAt) || p.Recordings != 1 {
		t.Fatalf("person: %+v %+v", p, p.Draft)
	}
	// A retry answers the same draft, without counting a recording.
	again := v.choose(recorder, "r1")
	if again.UploadID != r.UploadID || v.person(recorder.UserID).Recordings != 1 {
		t.Fatalf("retry: %+v", again)
	}
	// One draft at a time.
	v.clock.tick()
	_, err := v.f.VideoChoose(v.ctx, recorder, VideoRequest{Show: testShow, RequestID: "r2"})
	wantErr(t, err, ErrVideoLimit)
	// An expired draft is replaced, and its files deleted.
	v.upload(r, []byte("x"), []byte("y"))
	v.clock.t = v.clock.t.Add(time.Hour)
	r2 := v.choose(recorder, "r2")
	if r2.UploadID == r.UploadID || r2.Recordings != 2 || !v.store.wasDeleted(clip) || v.files.has(clip) {
		t.Fatalf("replace: %+v", r2)
	}
}

func TestVideoChoose_Refusals(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	ctx := v.ctx
	_, err := v.f.VideoChoose(ctx, Caller{}, VideoRequest{Show: testShow, RequestID: "r"})
	wantErr(t, err, ErrUnauthenticated)
	_, err = v.f.VideoChoose(ctx, Caller{UserID: "u_guest"}, VideoRequest{Show: testShow, RequestID: "r"})
	wantErr(t, err, ErrGuestCannotRecord)
	_, err = v.f.VideoChoose(ctx, recorder, VideoRequest{Show: testShow})
	wantErr(t, err, ErrBadRequest)
	_, err = v.f.VideoChoose(ctx, recorder, VideoRequest{RequestID: "r"})
	wantErr(t, err, ErrBadRequest)
	_, err = v.f.VideoChoose(ctx, recorder, VideoRequest{Show: dal4askstage.ShowRef{SpaceID: "space1", ShowID: "sh_none"}, RequestID: "r"})
	wantErr(t, err, ErrShowNotFound)

	// Five recordings per show; a discard does not give one back.
	for i := range dbo4askstage.RecordingsPerPerson {
		v.choose(recorder, "rec"+string(rune('a'+i)))
		v.clock.tick()
		if err := v.f.VideoDiscard(ctx, recorder, v.take(recorder)); err != nil {
			t.Fatal(err)
		}
	}
	v.clock.tick()
	_, err = v.f.VideoChoose(ctx, recorder, VideoRequest{Show: testShow, RequestID: "rec-f"})
	wantErr(t, err, ErrVideoLimit)

	// No more video after "reject all".
	v.setRecord(dal4askstage.NewPersonKey(testShow, recorder2.UserID), &dbo4askstage.PersonDbo{NoVideo: true})
	v.clock.tick()
	_, err = v.f.VideoChoose(ctx, recorder2, VideoRequest{Show: testShow, RequestID: "r"})
	wantErr(t, err, ErrNoVideo)

	// The one-a-second limit.
	v3 := Caller{UserID: "u_v3", FullSignIn: true}
	v.clock.tick()
	if err := v.f.SubmitQuestionFast(v3); err != nil {
		t.Fatal(err)
	}
	_, err = v.f.VideoChoose(ctx, v3, VideoRequest{Show: testShow, RequestID: "r"})
	wantErr(t, err, ErrTooFast)
}

// SubmitQuestionFast submits a typed question without ticking the clock.
func (f *Facade) SubmitQuestionFast(c Caller) error {
	_, err := f.SubmitQuestion(context.Background(), c, SubmitQuestionRequest{Show: testShow, RequestID: "typed-" + c.UserID, Text: "Typed?", DisplayName: "V"})
	return err
}

func TestVideoChoose_ShowState(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.clock.tick()
	if _, err := v.f.SetSubmissions(v.ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: v.controls().Rev, Submissions: dbo4askstage.SubmissionsPaused}); err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	_, err := v.f.VideoChoose(v.ctx, recorder, VideoRequest{Show: testShow, RequestID: "r"})
	wantErr(t, err, ErrSubmissionsClosed)
	v.clock.tick()
	_, err = v.f.VideoSend(v.ctx, recorder, SendVideoRequest{CheckID: unknownCheck, VideoRequest: VideoRequest{UploadID: unknownUpload, Show: testShow, RequestID: "r"}, Text: "Q?", DisplayName: "V"})
	wantErr(t, err, ErrSubmissionsClosed)
	v.endShow()
	v.clock.tick()
	_, err = v.f.VideoChoose(v.ctx, recorder, VideoRequest{Show: testShow, RequestID: "r"})
	wantErr(t, err, ErrShowEnded)
}

func TestVideoChoose_WaitingVideoBlocks(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.recorded(recorder, "r1", "My question?")
	v.clock.tick()
	_, err := v.f.VideoChoose(v.ctx, recorder, VideoRequest{Show: testShow, RequestID: "r9"})
	wantErr(t, err, ErrVideoLimit)
}

func TestVideoChoose_Faults(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.store.failLink = 1
	v.clock.tick()
	_, err := v.f.VideoChoose(v.ctx, recorder, VideoRequest{Show: testShow, RequestID: "r1"})
	wantErr(t, err, errFault)
	v.store.failLink = 3 // the retry's second link
	v.clock.tick()
	_, err = v.f.VideoChoose(v.ctx, recorder, VideoRequest{Show: testShow, RequestID: "r1"})
	wantErr(t, err, errFault)
	// The random source fails.
	v.random = nil
	f := newFacade(v.db, Options{Now: v.clock.now, Random: &failingReader{}, Video: v.video})
	v.clock.tick()
	_, err = f.VideoChoose(v.ctx, recorder2, VideoRequest{Show: testShow, RequestID: "r1"})
	wantErr(t, err, errFault)

	everyFault(t, func(e *env) { videoOn(e); createVideoFixtureShow(e) }, func(e *env, f *Facade) error {
		_, err := f.VideoChoose(context.Background(), recorder, VideoRequest{Show: testShow, RequestID: "r1"})
		return err
	})
	// The person record exists already: the update path.
	everyFault(t, func(e *env) {
		videoOn(e)
		createVideoFixtureShow(e)
		e.setRecord(dal4askstage.NewPersonKey(testShow, recorder.UserID), &dbo4askstage.PersonDbo{DisplayName: "V"})
	}, func(e *env, f *Facade) error {
		_, err := f.VideoChoose(context.Background(), recorder, VideoRequest{Show: testShow, RequestID: "r1"})
		return err
	})
}

// videoOn switches video on in an env with fresh fakes.
func videoOn(e *env) (*fakeStore, *fakeFiles) {
	files := newFakeFiles()
	store := &fakeStore{files: files}
	e.video = &VideoOptions{Store: store, Files: files, ClipKeySecret: testSecret, AI: VideoAI{Writer: &spyWriter{}}}
	e.f = e.facade(e.db)
	return store, files
}

func TestVideoDiscard(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	// Nothing to discard.
	if err := v.f.VideoDiscard(v.ctx, recorder, v.take(recorder)); err != nil {
		t.Fatal(err)
	}
	r := v.choose(recorder, "r1")
	v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	if _, err := v.check(recorder); err != nil {
		t.Fatal(err)
	}
	d := v.person(recorder.UserID).Draft
	cKey, _ := clipKeys(v.show.StampID, v.f.clipKey(d.UploadID, d.Attempt))
	if !v.files.has(cKey) {
		t.Fatal("no checked clip")
	}
	v.clock.tick()
	if err := v.f.VideoDiscard(v.ctx, recorder, v.take(recorder)); err != nil {
		t.Fatal(err)
	}
	p := v.person(recorder.UserID)
	if p.Draft != nil || p.Recordings != 1 || v.files.has(cKey) {
		t.Fatalf("discard: %+v", p)
	}
	wantErr(t, v.f.VideoDiscard(v.ctx, recorder, VideoRequest{}), ErrBadRequest)
	wantErr(t, v.f.VideoDiscard(v.ctx, recorder, VideoRequest{UploadID: unknownUpload, Show: dal4askstage.ShowRef{SpaceID: "space1", ShowID: "sh_x"}}), ErrShowNotFound)
	everyFault(t, func(e *env) {
		videoOn(e)
		createVideoFixtureShow(e)
		e.clock.tick()
		if _, err := e.f.VideoChoose(context.Background(), recorder, VideoRequest{Show: testShow, RequestID: "r1"}); err != nil {
			t.Fatal(err)
		}
	}, func(e *env, f *Facade) error {
		return f.VideoDiscard(context.Background(), recorder, VideoRequest{Show: testShow, UploadID: e.person(recorder.UserID).Draft.UploadID})
	})
}

func TestVideoCheck_PassAndMockAI(t *testing.T) {
	v := newRecordedQuestionEnv(t, false) // the privacy switch is off
	r := v.choose(recorder, "r1")
	clip := cliptest.MP4(20400, 1)
	v.upload(r, clip, cliptest.JPEG(320, 180))
	res, err := v.check(recorder)
	if err != nil {
		t.Fatal(err)
	}
	if res.State != dbo4askstage.DraftChecked || res.Seconds != 21 || res.AIText != "" {
		t.Fatalf("check: %+v", res)
	}
	// PRIVACY: with the switch off, no clip reached the AI writer, and no AI
	// text was granted.
	if v.writer.n() != 0 {
		t.Fatalf("a viewer clip reached the AI writer %d times with the switch off", v.writer.n())
	}
	p := v.person(recorder.UserID)
	if p.AITexts != 0 || v.showRec().AIRuns != 0 {
		t.Fatalf("AI granted while off: %d %d", p.AITexts, v.showRec().AIRuns)
	}
	d := p.Draft
	if d.Bytes != int64(len(clip)) || d.ClipSha != sha256Hex(clip) || len(d.StillSha) != 64 || d.ClipTag == "" || d.StillTag == "" {
		t.Fatalf("draft: %+v", d)
	}
	cKey, sKey := clipKeys(v.show.StampID, v.f.clipKey(d.UploadID, d.Attempt))
	dc, ds := draftKeys(v.show.StampID, d.UploadID)
	if !v.files.has(cKey) || !v.files.has(sKey) || v.files.has(dc) || v.files.has(ds) {
		t.Fatal("files after the check")
	}
	// A repeat answers the stored result.
	again, err := v.check(recorder)
	if err != nil || *again != *res {
		t.Fatalf("repeat: %+v %v", again, err)
	}
}

func TestVideoCheck_AIOn(t *testing.T) {
	v := newRecordedQuestionEnv(t, true)
	r := v.choose(recorder, "r1")
	v.upload(r, cliptest.MP4(21000, 1), cliptest.JPEG(320, 180))
	res, err := v.check(recorder)
	if err != nil {
		t.Fatal(err)
	}
	if res.AIText != v.writer.text || v.writer.n() != 1 {
		t.Fatalf("ai: %+v, %d calls", res, v.writer.n())
	}
	in := v.writer.calls[0]
	if in.UserID != recorder.UserID || in.SpaceID != string(testShow.SpaceID) || in.Seconds != 21 || len(in.Clip) == 0 {
		t.Fatalf("input: %+v", in)
	}
	p := v.person(recorder.UserID)
	if p.AITexts != 1 || v.showRec().AIRuns != 1 || p.Draft.AIText != v.writer.text {
		t.Fatalf("counted: %+v", p)
	}
	// The viewer keeps the AI's text: source ai, stored once.
	q, err := v.send(recorder, "s1", v.writer.text)
	if err != nil {
		t.Fatal(err)
	}
	if q.Question.TextSource != dbo4askstage.TextSourceAI || q.Question.AIText != "" {
		t.Fatalf("ai source: %+v", q.Question)
	}
}

func TestVideoCheck_AILimitsAndFailures(t *testing.T) {
	v := newRecordedQuestionEnv(t, true)
	// Two AI texts per person: the third recording gets none.
	for i := range 3 {
		v.clock.tick()
		_ = v.f.VideoDiscard(v.ctx, recorder, v.take(recorder))
		r := v.choose(recorder, "r"+string(rune('a'+i)))
		v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
		res, err := v.check(recorder)
		if err != nil {
			t.Fatal(err)
		}
		if (i < 2) != (res.AIText != "") {
			t.Fatalf("recording %d: %+v", i, res)
		}
	}
	if v.writer.n() != 2 {
		t.Fatalf("writer calls %d", v.writer.n())
	}
	// 400 per show.
	v.setRecord(dal4askstage.NewShowKey(testShow), func() *dbo4askstage.ShowDbo { s := v.showRec(); s.AIRuns = dbo4askstage.AIRunsPerShow; return s }())
	r := v.choose(recorder2, "x")
	v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	if res, err := v.check(recorder2); err != nil || res.AIText != "" || v.writer.n() != 2 {
		t.Fatalf("show limit: %+v %v", res, err)
	}
	// A failing, empty or slow writer: the viewer types.
	for name, w := range map[string]*spyWriter{"fails": {err: errFault}, "empty": {text: "  "}, "slow": {wait: true}} {
		e := newRecordedQuestionEnv(t, true)
		e.video.AI.Writer = w
		e.f = e.facade(e.db)
		r := e.choose(recorder, "r1")
		e.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
		ctx, cancel := context.WithTimeout(e.ctx, 50*time.Millisecond)
		e.ctx = ctx
		res, err := e.check(recorder)
		cancel()
		if err != nil || res.AIText != "" || w.n() != 1 {
			t.Fatalf("%s: %+v %v", name, res, err)
		}
	}
	// The draft changed while the AI wrote: its text is dropped.
	e := newRecordedQuestionEnv(t, true)
	e.video.AI.Writer = writerFunc(func(ctx context.Context, _ QuestionWriterInput) (string, error) {
		e.clock.tick()
		if err := e.f.VideoDiscard(ctx, recorder, e.take(recorder)); err != nil {
			t.Fatal(err)
		}
		return "Late?", nil
	})
	e.f = e.facade(e.db)
	r = e.choose(recorder, "r1")
	e.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	if res, err := e.check(recorder); err != nil || res.AIText != "" {
		t.Fatalf("changed: %+v %v", res, err)
	}
	// A too-long AI text is cut at 300 characters.
	e = newRecordedQuestionEnv(t, true)
	e.writer.text = strings.Repeat("é", 400)
	r = e.choose(recorder, "r1")
	e.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	if res, err := e.check(recorder); err != nil || len([]rune(res.AIText)) != 300 {
		t.Fatalf("cut: %d %v", len([]rune(res.AIText)), err)
	}
}

type writerFunc func(context.Context, QuestionWriterInput) (string, error)

func (w writerFunc) WriteQuestion(ctx context.Context, in QuestionWriterInput) (string, error) {
	return w(ctx, in)
}

func TestVideoCheck_Refusals(t *testing.T) {
	for name, tc := range map[string]struct {
		clip, still []byte
		reason      string
	}{
		"too long":       {cliptest.MP4(31500, 1), cliptest.JPEG(10, 10), RefusedTooLong},
		"too large":      {make([]byte, dbo4askstage.ClipMaxBytes+1), cliptest.JPEG(10, 10), RefusedTooLarge},
		"webm":           {[]byte("\x1aE\xdf\xa3 webm"), cliptest.JPEG(10, 10), RefusedFormat},
		"no clip":        {nil, cliptest.JPEG(10, 10), RefusedNoUpload},
		"no still":       {cliptest.MP4(5000, 1), nil, RefusedNoUpload},
		"still too wide": {cliptest.MP4(5000, 1), cliptest.JPEG(1300, 10), RefusedTooLarge},
		"still not jpeg": {cliptest.MP4(5000, 1), []byte("png?"), RefusedFormat},
	} {
		v := newRecordedQuestionEnv(t, true)
		r := v.choose(recorder, "r1")
		v.upload(r, tc.clip, tc.still)
		_, err := v.check(recorder)
		var refusal *ClipRefusal
		if !errors.As(err, &refusal) || refusal.Reason != tc.reason || !errors.Is(err, ErrClipRefused) || !strings.Contains(err.Error(), tc.reason) {
			t.Fatalf("%s: %v", name, err)
		}
		p := v.person(recorder.UserID)
		dc, _ := draftKeys(v.show.StampID, r.UploadID)
		if p.Draft != nil || p.Recordings != 1 || v.files.has(dc) || v.writer.n() != 0 {
			t.Fatalf("%s: after refusal %+v", name, p)
		}
	}
}

func TestVideoCheck_ClaimsAndRaces(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	_, err := v.check(recorder)
	wantErr(t, err, ErrNoDraft)
	wantErrCheck := func(c Caller, want error) {
		t.Helper()
		_, err := v.check(c)
		wantErr(t, err, want)
	}
	r := v.choose(recorder, "r1")
	v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	// Another attempt holds the claim: still checking, until 60 s pass.
	claimed := v.clock.now()
	setDraft(v.env, recorder.UserID, func(d *dbo4askstage.ClipDraft) {
		d.State, d.Attempt, d.ClaimedAt = dbo4askstage.DraftChecking, "at_other", &claimed
	})
	wantErrCheck(recorder, ErrStillChecking)
	v.clock.t = v.clock.t.Add(time.Minute)
	if res, err := v.check(recorder); err != nil || res.State != dbo4askstage.DraftChecked {
		t.Fatalf("take over: %+v %v", res, err)
	}
	// The draft is discarded while the files are read: this attempt deletes
	// its own clip files and changes nothing.
	v2 := newRecordedQuestionEnv(t, false)
	r = v2.choose(recorder, "r1")
	v2.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	v2.files.failWrite = "" // CreateOnly runs; discard from inside it
	v2.video.Files = &hookFiles{fakeFiles: v2.files, after: func() {
		v2.clock.tick()
		_ = v2.f.VideoDiscard(context.Background(), recorder, v2.take(recorder))
	}}
	v2.f = v2.facade(v2.db)
	_, err = v2.check(recorder)
	wantErr(t, err, ErrNoDraft)
	for _, k := range v2.files.writes {
		if v2.files.has(k) {
			t.Fatalf("an abandoned attempt left %s", k)
		}
	}
	// A refusal after a discard changes nothing either.
	v3 := newRecordedQuestionEnv(t, false)
	r = v3.choose(recorder, "r1")
	v3.upload(r, []byte("bad"), cliptest.JPEG(10, 10))
	v3.video.Files = &hookFiles{fakeFiles: v3.files, beforeRead: func() {
		v3.clock.tick()
		_ = v3.f.VideoDiscard(context.Background(), recorder, v3.take(recorder))
	}}
	v3.f = v3.facade(v3.db)
	_, err = v3.check(recorder)
	wantErr(t, err, ErrNoDraft)
}

// setField writes one field without Validate (a record written by hand, or
// by an older build).
func (e *env) setField(key *record.Key, field string, value any) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, key, []update.Update{update.ByFieldName(field, value)})
	}); err != nil {
		e.t.Fatal(err)
	}
}

// setPath writes one nested field without Validate.
func (e *env) setPath(key *record.Key, value any, path ...string) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, key, []update.Update{update.ByFieldPath(path, value)})
	}); err != nil {
		e.t.Fatal(err)
	}
}

// setDraft changes a person's stored draft.
func setDraft(e *env, user string, change func(*dbo4askstage.ClipDraft)) {
	p := e.person(user)
	change(p.Draft)
	e.setRecord(dal4askstage.NewPersonKey(testShow, user), p)
}

// hookFiles runs a hook inside the file operations, to race a step.
type hookFiles struct {
	*fakeFiles
	after      func()
	beforeRead func()
	once       bool
}

func (h *hookFiles) ReadCapped(ctx context.Context, key string, max int64) ([]byte, string, error) {
	if h.beforeRead != nil && !h.once {
		h.once = true
		h.beforeRead()
	}
	return h.fakeFiles.ReadCapped(ctx, key, max)
}

func (h *hookFiles) CreateOnly(ctx context.Context, key, ct string, b []byte) (string, error) {
	tag, err := h.fakeFiles.CreateOnly(ctx, key, ct, b)
	if h.after != nil && strings.HasSuffix(key, ".jpg") {
		h.after()
	}
	return tag, err
}

func TestVideoCheck_StoreFaults(t *testing.T) {
	for _, tc := range []struct{ failRead, failWrite string }{{failRead: ".mp4"}, {failRead: ".jpg"}, {failWrite: ".mp4"}, {failWrite: ".jpg"}} {
		v := newRecordedQuestionEnv(t, false)
		r := v.choose(recorder, "r1")
		v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
		v.files.failRead, v.files.failWrite = tc.failRead, tc.failWrite
		_, err := v.check(recorder)
		wantErr(t, err, errFault)
		// The claim stays, for a later check to take over; no clip file is left.
		if d := v.person(recorder.UserID).Draft; d == nil || d.State != dbo4askstage.DraftChecking {
			t.Fatalf("%+v: draft %+v", tc, d)
		}
		for k := range v.files.b {
			if strings.HasPrefix(k, "clip/") {
				t.Fatalf("%+v: left %s", tc, k)
			}
		}
	}
	// The claim's attempt cannot be drawn.
	v := newRecordedQuestionEnv(t, false)
	r := v.choose(recorder, "r1")
	v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	f := newFacade(v.db, Options{Now: v.clock.now, Random: &failingReader{}, Video: v.video})
	_, err := f.VideoCheck(v.ctx, recorder, v.take(recorder))
	wantErr(t, err, errFault)
	_, err = v.f.VideoCheck(v.ctx, recorder, VideoRequest{})
	wantErr(t, err, ErrBadRequest)
	_, err = v.f.VideoCheck(v.ctx, recorder, VideoRequest{UploadID: unknownUpload, Show: dal4askstage.ShowRef{SpaceID: "space1", ShowID: "sh_x"}})
	wantErr(t, err, ErrShowNotFound)

	// Every storage fault of the claim and of the close leaves no partial write.
	setup := func(e *env) {
		videoOn(e)
		createVideoFixtureShow(e)
		e.clock.tick()
		r, err := e.f.VideoChoose(context.Background(), recorder, VideoRequest{Show: testShow, RequestID: "r1"})
		if err != nil {
			t.Fatal(err)
		}
		s := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow))
		c, st := draftKeys(s.StampID, r.UploadID)
		files := e.video.Files.(*fakeFiles)
		files.put(c, cliptest.MP4(5000, 1))
		files.put(st, cliptest.JPEG(10, 10))
		e.video.AI = VideoAI{Enabled: true, Writer: &spyWriter{text: "Q?"}}
	}
	for n := 1; ; n++ {
		e := newEnv(t)
		setup(e)
		e.clock.tick()
		db := &faultyDB{inner: e.db, failAt: n}
		_, err := e.facade(db).VideoCheck(context.Background(), recorder, VideoRequest{Show: testShow, UploadID: e.person(recorder.UserID).Draft.UploadID})
		if db.ops < n {
			if err != nil {
				t.Fatal(err)
			}
			break
		}
		// The AI text's own write may fail: the check still passes, without text.
		if err != nil && !errors.Is(err, errFault) {
			t.Fatalf("fault %d: %v", n, err)
		}
	}
}

func TestVideoCheck_InvalidCounters(t *testing.T) {
	// A show record already over its AI limit (written by hand) refuses the
	// close: Validate guards every write.
	v := newRecordedQuestionEnv(t, true)
	v.setField(dal4askstage.NewShowKey(testShow), dbo4askstage.FieldClipsWaiting, 99)
	r := v.choose(recorder, "r1")
	v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	_, err := v.check(recorder)
	wantErr(t, err, dbo4askstage.ErrInvalidRecord)
	// So does a person over a limit.
	v = newRecordedQuestionEnv(t, true)
	r = v.choose(recorder, "r1")
	v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	v.setField(dal4askstage.NewPersonKey(testShow, recorder.UserID), dbo4askstage.FieldRecordings, 9)
	_, err = v.check(recorder)
	wantErr(t, err, dbo4askstage.ErrInvalidRecord)
	// And a draft whose AI text would be invalid is not written.
	v = newRecordedQuestionEnv(t, true)
	v.writer.text = "ok"
	r = v.choose(recorder, "r1")
	v.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	v.video.AI.Writer = writerFunc(func(context.Context, QuestionWriterInput) (string, error) {
		v.setPath(dal4askstage.NewPersonKey(testShow, recorder.UserID), "bad", dbo4askstage.FieldDraft, "clipSha")
		return "Q?", nil
	})
	v.f = v.facade(v.db)
	if res, err := v.check(recorder); err != nil || res.AIText != "" {
		t.Fatalf("%+v %v", res, err)
	}
	// A choose over the limit by hand.
	v = newRecordedQuestionEnv(t, false)
	v.setRecord(dal4askstage.NewPersonKey(testShow, recorder.UserID), &dbo4askstage.PersonDbo{Recordings: 3})
	v.setField(dal4askstage.NewPersonKey(testShow, recorder.UserID), dbo4askstage.FieldAITexts, 3)
	v.clock.tick()
	_, err = v.f.VideoChoose(v.ctx, recorder, VideoRequest{Show: testShow, RequestID: "r"})
	wantErr(t, err, dbo4askstage.ErrInvalidRecord)
}

func TestVideoSend(t *testing.T) {
	v := newRecordedQuestionEnv(t, true)
	r := v.choose(recorder, "r1")
	v.upload(r, cliptest.MP4(21000, 1), cliptest.JPEG(10, 10))
	if _, err := v.check(recorder); err != nil {
		t.Fatal(err)
	}
	// The draft's quarantine names get rewritten by a stale link: send
	// deletes them again.
	v.upload(r, []byte("late"), []byte("late"))
	d := v.person(recorder.UserID).Draft
	res, err := v.send(recorder, "s1", "  How do you keep your voice steady through a three-hour stream?  ")
	if err != nil {
		t.Fatal(err)
	}
	q := res.Question
	if q.Status != dbo4askstage.QuestionPending || q.TextSource != dbo4askstage.TextSourceViewer || q.AIText != v.writer.text ||
		q.Text != "How do you keep your voice steady through a three-hour stream?" || q.Video.ClipKey != v.f.clipKey(d.UploadID, d.Attempt) ||
		q.Video.Seconds != 21 || q.Video.ClipTag != d.ClipTag || q.Video.Pub != "" {
		t.Fatalf("question: %+v %+v", q, q.Video)
	}
	stored := v.question(res.ID)
	if stored.Video == nil || stored.AIText != q.AIText {
		t.Fatalf("stored: %+v", stored)
	}
	p := v.person(recorder.UserID)
	if p.Draft != nil || !p.Pending[res.ID].V || p.Mine[res.ID] != dbo4askstage.QuestionPending || p.DisplayName != "Viewer 12" {
		t.Fatalf("person: %+v", p)
	}
	if s := v.showRec(); s.ClipsHeld != 1 || s.ClipsWaiting != 1 {
		t.Fatalf("counters: %+v", s)
	}
	dc, _ := draftKeys(v.show.StampID, d.UploadID)
	if v.files.has(dc) {
		t.Fatal("send left the quarantine file")
	}
	// A retry answers the same question and changes nothing.
	before := v.snapshot()
	again, err := v.send(recorder, "s1", "anything")
	if err != nil || again.ID != res.ID {
		t.Fatalf("retry: %+v %v", again, err)
	}
	after := v.snapshot()
	for k := range before {
		if before[k] != after[k] {
			t.Fatalf("retry changed %s", k)
		}
	}
	// The host board shows the card's video part.
	v.clock.tick()
	board, err := v.f.HostBoardByCode(v.ctx, modUser, v.show.Code)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Queue) != 1 || board.Queue[0].Video == nil || board.Queue[0].Video.AIText != v.writer.text || board.Queue[0].Video.ClipTag != d.ClipTag {
		t.Fatalf("board: %+v", board.Queue)
	}
}

func TestVideoSend_Refusals(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	_, err := v.send(recorder, "s", "")
	wantErr(t, err, ErrBadRequest)
	_, err = v.send(recorder, "", "Q?")
	wantErr(t, err, ErrBadRequest)
	_, err = v.send(recorder, "s", "Q?")
	wantErr(t, err, ErrNoDraft)
	v.clock.tick()
	_, err = v.f.VideoSend(v.ctx, recorder, SendVideoRequest{CheckID: unknownCheck, VideoRequest: VideoRequest{UploadID: unknownUpload, Show: dal4askstage.ShowRef{SpaceID: "space1", ShowID: "sh_x"}, RequestID: "s"}, Text: "Q", DisplayName: "V"})
	wantErr(t, err, ErrShowNotFound)
	// Not yet checked.
	v.choose(recorder, "r1")
	_, err = v.send(recorder, "s", "Q?")
	wantErr(t, err, ErrNoDraft)
	// The one-a-second limit.
	_, err = v.f.VideoSend(v.ctx, recorder, SendVideoRequest{CheckID: unknownCheck, VideoRequest: VideoRequest{UploadID: unknownUpload, Show: testShow, RequestID: "s2"}, Text: "Q", DisplayName: "V"})
	wantErr(t, err, ErrTooFast)

	// Three waiting questions in all, typed ones included.
	v2 := newRecordedQuestionEnv(t, false)
	for i := range const4askstage.WaitingQuestionsPerPerson {
		v2.clock.tick()
		if _, err := v2.f.SubmitQuestion(v2.ctx, recorder, SubmitQuestionRequest{Show: testShow, RequestID: "t" + string(rune('a'+i)), Text: "Typed?", DisplayName: "V"}); err != nil {
			t.Fatal(err)
		}
	}
	r := v2.choose(recorder, "r1")
	v2.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	if _, err := v2.check(recorder); err != nil {
		t.Fatal(err)
	}
	_, err = v2.send(recorder, "s", "Q?")
	wantErr(t, err, ErrTooManyWaiting)

	// The show's places: 30 waiting, 300 held.
	for _, s := range []func(*dbo4askstage.ShowDbo){
		func(s *dbo4askstage.ShowDbo) { s.ClipsHeld, s.ClipsWaiting = 30, dbo4askstage.ClipsWaitingPerShow },
		func(s *dbo4askstage.ShowDbo) { s.ClipsHeld = dbo4askstage.ClipsHeldPerShow },
	} {
		v3 := newRecordedQuestionEnv(t, false)
		show := v3.showRec()
		s(show)
		v3.setRecord(dal4askstage.NewShowKey(testShow), show)
		r := v3.choose(recorder, "r1")
		v3.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
		if _, err := v3.check(recorder); err != nil {
			t.Fatal(err)
		}
		_, err := v3.send(recorder, "s", "Q?")
		wantErr(t, err, ErrVideoLimit)
	}
	// An invalid record is never written (Validate before the write).
	v4 := newRecordedQuestionEnv(t, false)
	r = v4.choose(recorder, "r1")
	v4.upload(r, cliptest.MP4(5000, 1), cliptest.JPEG(10, 10))
	if _, err := v4.check(recorder); err != nil {
		t.Fatal(err)
	}
	v4.setPath(dal4askstage.NewPersonKey(testShow, recorder.UserID), 99, dbo4askstage.FieldDraft, "seconds")
	_, err = v4.send(recorder, "s", "Q?")
	wantErr(t, err, dbo4askstage.ErrInvalidRecord)

	everyFault(t, func(e *env) {
		store, files := videoOn(e)
		_ = store
		createVideoFixtureShow(e)
		e.clock.tick()
		r, err := e.f.VideoChoose(context.Background(), recorder, VideoRequest{Show: testShow, RequestID: "r1"})
		if err != nil {
			t.Fatal(err)
		}
		s := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow))
		c, st := draftKeys(s.StampID, r.UploadID)
		files.put(c, cliptest.MP4(5000, 1))
		files.put(st, cliptest.JPEG(10, 10))
		e.clock.tick()
		if _, err := e.f.VideoCheck(context.Background(), recorder, VideoRequest{Show: testShow, UploadID: r.UploadID}); err != nil {
			t.Fatal(err)
		}
		e.qids = append(e.qids, questionID(recorder.UserID, "s1"))
	}, func(e *env, f *Facade) error {
		_, err := f.VideoSend(context.Background(), recorder, SendVideoRequest{CheckID: e.person(recorder.UserID).Draft.Attempt, VideoRequest: VideoRequest{UploadID: e.person(recorder.UserID).Draft.UploadID, Show: testShow, RequestID: "s1"}, Text: "Q?", DisplayName: "V"})
		return err
	})
}

func TestVideoTakeMatchesViewerSelectionAndCommittedRetry(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	first := v.choose(recorder, "first")
	v.upload(first, cliptest.MP4(3000, 1), cliptest.JPEG(12, 12))
	checkA, err := v.check(recorder)
	if err != nil {
		t.Fatal(err)
	}
	takeA := VideoByCodeRequest{Code: v.show.Code, UploadID: first.UploadID, CheckID: checkA.CheckID, RequestID: "consent", Text: "First question?", DisplayName: "Viewer"}
	if err := v.f.VideoDiscardByCode(v.ctx, recorder, takeA); err != nil {
		t.Fatal(err)
	}
	second := v.choose(recorder, "second")
	v.upload(second, cliptest.MP4(4000, 1), cliptest.JPEG(12, 12))
	_, err = v.f.VideoCheckByCode(v.ctx, recorder, takeA)
	wantErr(t, err, ErrClipChanged)
	wantErr(t, v.f.VideoDiscardByCode(v.ctx, recorder, takeA), ErrClipChanged)
	takeB := takeA
	takeB.UploadID = second.UploadID
	checkB, err := v.f.VideoCheckByCode(v.ctx, recorder, takeB)
	if err != nil {
		t.Fatal(err)
	}
	if checkB.UploadID != second.UploadID || checkB.CheckID == "" || checkB.CheckID == checkA.CheckID {
		t.Fatalf("wrong check result: %+v", checkB)
	}
	send := func(req VideoByCodeRequest) (*QuestionResult, error) {
		v.clock.tick()
		return v.f.VideoSendByCode(v.ctx, recorder, req)
	}
	_, err = send(takeA)
	wantErr(t, err, ErrClipChanged)
	_, err = send(takeB)
	wantErr(t, err, ErrClipChanged)
	if v.showRec().ClipsHeld != 0 || v.person(recorder.UserID).Draft.UploadID != second.UploadID {
		t.Fatal("stale operation changed the current take")
	}
	takeB.CheckID = checkB.CheckID
	takeB.Text = "Second question?"
	q, err := send(takeB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = send(takeA); !errors.Is(err, ErrClipChanged) {
		t.Fatalf("reused request ID with a different take: %v", err)
	}
	replayed, err := send(takeB)
	if err != nil || replayed.ID != q.ID || v.showRec().ClipsHeld != 1 {
		t.Fatalf("exact replay: %+v %v", replayed, err)
	}
}

func TestVideoSendRefusesRequestIDUsedForText(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	v.clock.tick()
	_, err := v.f.SubmitQuestion(v.ctx, recorder, SubmitQuestionRequest{Show: testShow, RequestID: "already-sent", Text: "Typed question?", DisplayName: "Viewer"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = v.send(recorder, "already-sent", "Video question?")
	wantErr(t, err, ErrBadRequest)
	if v.showRec().ClipsHeld != 0 {
		t.Fatal("typed question acquired a recording")
	}
}

func TestVideoTakeRequiresIssuedIDShape(t *testing.T) {
	v := newRecordedQuestionEnv(t, false)
	req := VideoByCodeRequest{Code: v.show.Code, RequestID: "s", Text: "Q?", DisplayName: "Viewer", UploadID: "up_abcdefghijklmnopqrs/"}
	_, err := v.f.VideoCheckByCode(v.ctx, recorder, req)
	wantErr(t, err, ErrBadRequest)
	req.UploadID = ""
	wantErr(t, v.f.VideoDiscardByCode(v.ctx, recorder, req), ErrBadRequest)
	_, err = v.f.VideoSendByCode(v.ctx, recorder, req)
	wantErr(t, err, ErrBadRequest)
	req.UploadID = unknownUpload
	_, err = v.f.VideoSendByCode(v.ctx, recorder, req)
	wantErr(t, err, ErrBadRequest)
}
