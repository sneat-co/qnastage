package api4askstage

import (
	"context"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/stretchr/testify/require"
)

// viewersHTTPPort lists the show's viewers with their contact names.
type viewersHTTPPort struct{ staffHTTPPort }

func (*viewersHTTPPort) RoleHolderBriefs(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) ([]f.RoleHolderBrief, error) {
	return []f.RoleHolderBrief{{ContactID: "contact1", Name: "Ann Viewer"}}, nil
}

// showViewersScenario: GET show_viewers for the owner, and not found for a
// member who is neither host nor owner/admin.
func showViewersScenario(t *testing.T) []recorded {
	e := newEnv(t)
	o := options(e.clock, 2)
	o.StaffGrants = &viewersHTTPPort{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	s := e.storedShow(showID)
	s.Level = &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}
	require.NoError(t, e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(testShow), s))
	}))
	path := PathShowViewers + "?code=" + e.code
	return []recorded{
		{"show_viewers", e.must(http.MethodGet, path, uidOwner, "")},
		{"show_viewers_not_found", e.do(http.MethodGet, path, uidMember, "")},
	}
}

func TestShowViewersRoute(t *testing.T) {
	r := showViewersScenario(t)
	require.JSONEq(t, `{"viewers":[{"contactID":"contact1","name":"Ann Viewer"}],"limit":20}`, r[0].w.Body.String())
	require.Equal(t, http.StatusNotFound, r[1].w.Code)
}
