package api4qnastage_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/qnastageext"
	"github.com/sneat-co/qnastage/backend/api4qnastage"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

type clipUploadStore struct {
	facade4qnastage.ClipUploadStore
	facade4qnastage.ClipFiles
	uploads int
}

func (s *clipUploadStore) BeginResumableUpload(_ context.Context, key, _ string, until time.Time) (facade4qnastage.UploadLink, error) {
	s.uploads++
	return facade4qnastage.UploadLink{URL: "https://upload.invalid/" + key, Method: http.MethodPut, ExpiresAt: until}, nil
}

func TestVerifiedVideoIdentityThroughExtension(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	const code = "bcdfgh"
	const stampID = "st_01234567890123456789"
	show := dal4qnastage.ShowRef{SpaceID: "space123", ShowID: "show123"}
	if err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ns := slugs.Namespace{ExtensionID: const4qnastage.ExtensionID, Kind: const4qnastage.ShowSlugKind}
		if _, err := slugs.Claim(ctx, tx, ns, code, string(show.SpaceID)+"/"+show.ShowID, const4qnastage.ShowSlugKind); err != nil {
			return err
		}
		s := &dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, StampID: stampID, Code: code, State: dbo4qnastage.ShowStateScheduled, Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo}}
		if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s)); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewControlsKey(show), &dbo4qnastage.ControlsDbo{StampID: stampID, Submissions: dbo4qnastage.SubmissionsOpen}))
	}); err != nil {
		t.Fatal(err)
	}

	// The trusted verifier alone assigns account type. An anonymous Firebase
	// token can carry a valid UID just like a full account.
	tokens := map[string]*sneatauth.Token{
		"Bearer signed":    {UID: "viewer", Issuer: "test", Original: "password"},
		"Bearer guest":     {UID: "visitor", Issuer: "test", Original: "guest"},
		"Bearer anonymous": {UID: "anon", Issuer: "test", Original: "anonymous"},
	}
	old := apicore.GetAuthTokenFromHttpRequest
	t.Cleanup(func() { apicore.GetAuthTokenFromHttpRequest = old })
	apicore.GetAuthTokenFromHttpRequest = func(r *http.Request, _ bool) (*sneatauth.Token, error) {
		return tokens[r.Header.Get("Authorization")], nil
	}
	check := qnastageext.WithFullSignIn(func(token *sneatauth.Token) bool {
		full := token.Issuer == "test" && token.Original == "password"
		token.UID = "changed-by-checker"
		return full
	})
	store := new(clipUploadStore)
	media := func(o *facade4qnastage.Options) {
		o.Video = &facade4qnastage.VideoOptions{Store: store, Files: store, ClipKeySecret: make([]byte, 32)}
	}
	for _, tc := range []struct {
		name, auth string
		opts       []qnastageext.Option
		status     int
		code       string
		spoof      bool
	}{
		{"verified", "Bearer signed", []qnastageext.Option{media, check}, 200, "", false},
		{"guest", "Bearer guest", []qnastageext.Option{media, check}, 403, "full_sign_in_required", false},
		{"authenticated anonymous", "Bearer anonymous", []qnastageext.Option{media, check}, 403, "full_sign_in_required", false},
		{"unsigned", "", []qnastageext.Option{media, check}, 401, "", false},
		{"forged account status", "Bearer guest", []qnastageext.Option{media, check}, 400, "", true},
		{"unset checker", "Bearer signed", []qnastageext.Option{media}, 403, "full_sign_in_required", false},
		{"unset media", "Bearer signed", []qnastageext.Option{check}, 404, "video_off", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var handler http.HandlerFunc
			qnastageext.Extension(tc.opts...).Register(extension.NewModuleRegistrationArgs(func(method, path string, h http.HandlerFunc) {
				if method == http.MethodPost && path == api4qnastage.RoutePrefix+"*path" {
					handler = h
				}
			}, nil))
			body := `{"code":"bcdfgh","requestID":"record-one"}`
			if tc.spoof {
				body = `{"code":"bcdfgh","requestID":"record-one","fullSignIn":true}`
			}
			req := httptest.NewRequest(http.MethodPost, api4qnastage.RoutePrefix+api4qnastage.PathVideoChoose, strings.NewReader(body))
			req = req.WithContext(facade.WithSneatDB(req.Context(), db))
			req.Header.Set("Authorization", tc.auth)
			req.Header.Set("X-Full-Sign-In", "true")
			req.Header.Set("Content-Type", "application/json")
			before := store.uploads
			w := httptest.NewRecorder()
			handler(w, req)
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.code) {
				t.Fatalf("response %d %s", w.Code, w.Body)
			}
			if w.Code == http.StatusOK {
				var got facade4qnastage.ChooseResult
				if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Clip.URL == "" || got.Still.URL == "" || store.uploads != before+2 {
					t.Fatalf("choose result %v: %s", err, w.Body)
				}
			} else if store.uploads != before {
				t.Fatal("refused request issued an upload")
			}
		})
	}
	var person dbo4qnastage.PersonDbo
	if err := db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewPersonKey(show, "viewer"), &person))
	}); err != nil || person.Draft == nil || person.Draft.RequestID != "record-one" || person.Recordings != 1 {
		t.Fatalf("original viewer draft: %+v, err %v", person.Draft, err)
	}
	if tokens["Bearer signed"].UID != "viewer" {
		t.Fatal("checker modified the verified principal")
	}
}
