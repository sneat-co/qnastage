package api4amastage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/clipcheck4amastage/cliptest"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/stretchr/testify/require"
)

// The signed routes use their actual validator and DAL. Only the private
// object store is local: links name synthetic objects and are never fetched.
type questionObjects struct {
	data map[string][]byte
}

const questionStoreOrigin = "https://r2.test/"

func (o *questionObjects) BeginResumableUpload(_ context.Context, key, mime string, expiry time.Time) (facade4amastage.UploadLink, error) {
	return facade4amastage.UploadLink{URL: questionStoreOrigin + key, Method: http.MethodPut, Headers: map[string]string{"Content-Type": mime}, ExpiresAt: expiry}, nil
}
func (o *questionObjects) Delete(_ context.Context, key string, _ int64) error {
	delete(o.data, key)
	return nil
}
func objectETag(b []byte) string { return fmt.Sprintf(`"%x"`, sha256.Sum256(b)) }
func (o *questionObjects) ReadCapped(_ context.Context, key string, n int64) ([]byte, string, error) {
	b, ok := o.data[key]
	if !ok {
		return nil, "", facade4amastage.ErrClipMissing
	}
	return b[:min(int64(len(b)), n)], objectETag(b), nil
}
func (o *questionObjects) CreateOnly(_ context.Context, key, _ string, b []byte) (string, error) {
	if _, ok := o.data[key]; ok {
		return "", fmt.Errorf("object already exists: %s", key)
	}
	o.data[key] = bytes.Clone(b)
	return objectETag(b), nil
}

func recordedQuestionScenario(t *testing.T) []recorded {
	t.Helper()
	e := newEnv(t)
	files := &questionObjects{data: map[string][]byte{}}
	o := options(e.clock, 2)
	o.ShowEntries, o.Happenings = e.cal, e.cal
	o.Video = &facade4amastage.VideoOptions{Store: files, Files: files, ClipKeySecret: bytes.Repeat([]byte{1}, 32)}
	o.FullSignIn = func(token *sneatauth.Token) bool { return token.UID == uidViewerA }
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	e.update(dal4amastage.NewShowKey(testShow), update.ByFieldName("level", dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}))
	encode := func(body any) string {
		t.Helper()
		b, err := json.Marshal(body)
		require.NoError(t, err)
		return string(b)
	}
	choose := func(id string) (facade4amastage.ChooseResult, *httptest.ResponseRecorder) {
		t.Helper()
		w := e.must(http.MethodPost, PathVideoChoose, uidViewerA, encode(VideoBody{Code: e.code, RequestID: id}))
		var r facade4amastage.ChooseResult
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &r))
		return r, w
	}
	discard, _ := choose("discard-original")
	discarded := e.must(http.MethodPost, PathVideoDiscard, uidViewerA, encode(VideoBody{Code: e.code, UploadID: discard.UploadID}))
	require.JSONEq(t, `{"done":true}`, discarded.Body.String())

	bad, _ := choose("invalid-media")
	files.data[strings.TrimPrefix(bad.Clip.URL, questionStoreOrigin)] = []byte("not an MP4")
	files.data[strings.TrimPrefix(bad.Still.URL, questionStoreOrigin)] = cliptest.JPEG(20, 10)
	refused := e.do(http.MethodPost, PathVideoCheck, uidViewerA, encode(VideoBody{Code: e.code, UploadID: bad.UploadID}))
	require.Equal(t, http.StatusUnprocessableEntity, refused.Code, refused.Body.String())
	require.Contains(t, refused.Body.String(), "clip_refused")
	e.must(http.MethodPost, PathVideoDiscard, uidViewerA, encode(VideoBody{Code: e.code, UploadID: bad.UploadID}))
	take, chosen := choose("selected-take")
	clip := cliptest.MP4(30000, 1)
	files.data[strings.TrimPrefix(take.Clip.URL, questionStoreOrigin)] = clip
	files.data[strings.TrimPrefix(take.Still.URL, questionStoreOrigin)] = cliptest.JPEG(160, 100)
	checked := e.must(http.MethodPost, PathVideoCheck, uidViewerA, encode(VideoBody{Code: e.code, UploadID: take.UploadID}))
	var check facade4amastage.CheckResult
	require.NoError(t, json.Unmarshal(checked.Body.Bytes(), &check))
	require.Equal(t, 30, check.Seconds)
	require.NotEmpty(t, check.CheckID)
	question := VideoBody{Code: e.code, UploadID: take.UploadID, CheckID: check.CheckID, RequestID: "submitted-take", Text: "How do you record?", DisplayName: "Viewer"}
	wrong := question
	wrong.CheckID = "at_wrong"
	require.GreaterOrEqual(t, e.do(http.MethodPost, PathVideoSend, uidViewerA, encode(wrong)).Code, 400)
	sent := e.must(http.MethodPost, PathVideoSend, uidViewerA, encode(question))
	replay := e.must(http.MethodPost, PathVideoSend, uidViewerA, encode(question))
	require.JSONEq(t, sent.Body.String(), replay.Body.String())
	var result SubmitQuestionAnswer
	require.NoError(t, json.Unmarshal(sent.Body.Bytes(), &result))
	require.NotEmpty(t, result.ID)
	private := "clip/" + e.code + "/" + result.ID
	require.Equal(t, http.StatusUnauthorized, e.do(http.MethodGet, private+".mp4", "", "").Code)
	require.GreaterOrEqual(t, e.do(http.MethodGet, private+".mp4", uidViewerB, "").Code, 400)
	require.GreaterOrEqual(t, e.do(http.MethodGet, private+".txt", uidModerator, "").Code, 400)
	privateClip := e.must(http.MethodGet, private+".mp4", uidModerator, "")
	still := e.must(http.MethodGet, private+".jpg", uidModerator, "")
	require.Equal(t, clip, privateClip.Body.Bytes())
	require.Equal(t, "private, no-store", privateClip.Header().Get("Cache-Control"))
	require.Empty(t, privateClip.Header().Get("CDN-Cache-Control"))
	approve := QuestionCommandBody{Code: e.code, QuestionID: result.ID, RequestID: "approve-take", ClipTag: privateClip.Header().Get("ETag"), StillTag: still.Header().Get("ETag")}
	e.must(http.MethodPost, PathApproveQuestion, uidModerator, encode(approve))
	var row dbo4amastage.QuestionDbo
	require.NoError(t, e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4amastage.NewQuestionKey(testShow, result.ID), &row))
	}))
	require.NotNil(t, row.Video)
	require.NotEmpty(t, row.Video.Pub)
	public := "c/" + e.code + "/" + result.ID + "/"
	for _, name := range []string{"wrong.mp4", "malformed"} {
		require.GreaterOrEqual(t, e.do(http.MethodGet, public+name, "", "").Code, 400)
	}
	shown := e.must(http.MethodGet, public+row.Video.Pub+".mp4", "", "")
	require.Equal(t, clip, shown.Body.Bytes())
	require.Equal(t, "no-store", shown.Header().Get("Cache-Control"))
	require.Equal(t, "public, max-age=60", shown.Header().Get("CDN-Cache-Control"))
	// A stale public name must not expose a pending, hidden or purging clip.
	key := dal4amastage.NewQuestionKey(testShow, result.ID)
	for _, status := range []string{dbo4amastage.QuestionPending, dbo4amastage.QuestionHidden, dbo4amastage.QuestionRejected} {
		e.update(key, update.ByFieldName("status", status))
		hidden := e.do(http.MethodGet, public+row.Video.Pub+".mp4", "", "")
		require.Equal(t, http.StatusNotFound, hidden.Code)
		require.Empty(t, hidden.Header().Get("ETag"))
	}
	e.update(key, update.ByFieldName("status", dbo4amastage.QuestionApproved), update.ByFieldPath([]string{"video", "purge"}, true))
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, public+row.Video.Pub+".jpg", "", "").Code)
	e.update(key, update.ByFieldPath([]string{"video", "purge"}, false))
	// A second take and a typed question remain waiting. Installed recording
	// enables bulk moderation without configuring the optional AI transcriber.
	next, _ := choose("waiting-take")
	files.data[strings.TrimPrefix(next.Clip.URL, questionStoreOrigin)] = clip
	files.data[strings.TrimPrefix(next.Still.URL, questionStoreOrigin)] = cliptest.JPEG(160, 100)
	nextChecked := e.must(http.MethodPost, PathVideoCheck, uidViewerA, encode(VideoBody{Code: e.code, UploadID: next.UploadID}))
	require.NoError(t, json.Unmarshal(nextChecked.Body.Bytes(), &check))
	question.UploadID, question.CheckID, question.RequestID = next.UploadID, check.CheckID, "second-question"
	e.must(http.MethodPost, PathVideoSend, uidViewerA, encode(question))
	e.submit(uidViewerA, "typed-pending", "A typed question")
	reject := QuestionCommandBody{Code: e.code, QuestionID: result.ID, RequestID: strings.Repeat("x", facade4amastage.MaxRequestIDBytes+1)}
	require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, PathRejectAllFromPerson, uidModerator, encode(reject)).Code)
	reject.RequestID = "reject-all"
	denied := e.do(http.MethodPost, PathRejectAllFromPerson, uidViewerB, encode(reject))
	require.GreaterOrEqual(t, denied.Code, 400)
	answer := e.must(http.MethodPost, PathRejectAllFromPerson, uidModerator, encode(reject))
	require.JSONEq(t, `{"rejected":2}`, answer.Body.String())
	return []recorded{{PathVideoChoose, chosen}, {PathVideoCheck, checked}, {PathVideoSend, sent}, {PathVideoDiscard, discarded}}
}

func TestRecordedBulkModerationOffLeavesTypedQuestionsPending(t *testing.T) {
	e := newEnv(t)
	first := e.submit(uidViewerA, "first", "First queued question")
	second := e.submit(uidViewerA, "second", "Second queued question")
	person := func() dbo4amastage.PersonDbo {
		t.Helper()
		var p dbo4amastage.PersonDbo
		require.NoError(t, e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
			return tx.Get(ctx, record.NewRecordWithData(dal4amastage.NewPersonKey(testShow, uidViewerA), &p))
		}))
		return p
	}
	before := person()
	res := e.do(http.MethodPost, PathRejectAllFromPerson, uidModerator, e.questionBody(first))
	require.Equal(t, http.StatusNotFound, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), "video_off")
	require.Equal(t, before, person())
	e.command(PathApproveQuestion, uidModerator, first)
	e.command(PathRejectQuestion, uidModerator, second)
}
