package api4askstage_test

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
	"github.com/sneat-co/askstage/backend/api4askstage"
	"github.com/sneat-co/askstage/backend/askstageext"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

type clipUploadStore struct {
	facade4askstage.ClipUploadStore
	facade4askstage.ClipFiles
	uploads int
}

func (s *clipUploadStore) BeginResumableUpload(_ context.Context, key, _ string, until time.Time) (facade4askstage.UploadLink, error) {
	s.uploads++
	return facade4askstage.UploadLink{URL: "https://upload.invalid/" + key, Method: http.MethodPut, ExpiresAt: until}, nil
}

func TestVerifiedVideoIdentityThroughExtension(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	const code = "bcdfgh"
	const stampID = "st_01234567890123456789"
	show := dal4askstage.ShowRef{SpaceID: "space123", ShowID: "show123"}
	if err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ns := slugs.Namespace{ExtensionID: const4askstage.ExtensionID, Kind: const4askstage.ShowSlugKind}
		if _, err := slugs.Claim(ctx, tx, ns, code, string(show.SpaceID)+"/"+show.ShowID, const4askstage.ShowSlugKind); err != nil {
			return err
		}
		s := &dbo4askstage.ShowDbo{Kind: dbo4askstage.ShowKind, StampID: stampID, Code: code, State: dbo4askstage.ShowStateScheduled, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}}
		if err := tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s)); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewControlsKey(show), &dbo4askstage.ControlsDbo{StampID: stampID, Submissions: dbo4askstage.SubmissionsOpen}))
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
	check := askstageext.WithFullSignIn(func(token *sneatauth.Token) bool {
		full := token.Issuer == "test" && token.Original == "password"
		token.UID = "changed-by-checker"
		return full
	})
	store := new(clipUploadStore)
	media := func(o *facade4askstage.Options) {
		o.Video = &facade4askstage.VideoOptions{Store: store, Files: store, ClipKeySecret: make([]byte, 32)}
	}
	for _, tc := range []struct {
		name, auth string
		opts       []askstageext.Option
		status     int
		code       string
		spoof      bool
	}{
		{"verified", "Bearer signed", []askstageext.Option{media, check}, 200, "", false},
		{"guest", "Bearer guest", []askstageext.Option{media, check}, 403, "full_sign_in_required", false},
		{"authenticated anonymous", "Bearer anonymous", []askstageext.Option{media, check}, 403, "full_sign_in_required", false},
		{"unsigned", "", []askstageext.Option{media, check}, 401, "", false},
		{"forged account status", "Bearer guest", []askstageext.Option{media, check}, 400, "", true},
		{"unset checker", "Bearer signed", []askstageext.Option{media}, 403, "full_sign_in_required", false},
		{"unset media", "Bearer signed", []askstageext.Option{check}, 404, "video_off", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var handler http.HandlerFunc
			askstageext.Extension(tc.opts...).Register(extension.NewModuleRegistrationArgs(func(method, path string, h http.HandlerFunc) {
				if method == http.MethodPost && path == api4askstage.RoutePrefix+"*path" {
					handler = h
				}
			}, nil))
			body := `{"code":"bcdfgh","requestID":"record-one"}`
			if tc.spoof {
				body = `{"code":"bcdfgh","requestID":"record-one","fullSignIn":true}`
			}
			req := httptest.NewRequest(http.MethodPost, api4askstage.RoutePrefix+api4askstage.PathVideoChoose, strings.NewReader(body))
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
				var got facade4askstage.ChooseResult
				if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Clip.URL == "" || got.Still.URL == "" || store.uploads != before+2 {
					t.Fatalf("choose result %v: %s", err, w.Body)
				}
			} else if store.uploads != before {
				t.Fatal("refused request issued an upload")
			}
		})
	}
	var person dbo4askstage.PersonDbo
	if err := db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewPersonKey(show, "viewer"), &person))
	}); err != nil || person.Draft == nil || person.Draft.RequestID != "record-one" || person.Recordings != 1 {
		t.Fatalf("original viewer draft: %+v, err %v", person.Draft, err)
	}
	if tokens["Bearer signed"].UID != "viewer" {
		t.Fatal("checker modified the verified principal")
	}
}
