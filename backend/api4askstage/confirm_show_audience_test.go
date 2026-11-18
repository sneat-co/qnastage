package api4askstage

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

func TestPilotAudienceRouteRequiresBoundOperatorAndServerOnlyEvidence(t *testing.T) {
	e := newEnv(t)
	route := PathConfirmShowAudience
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, route, uidOwner, "{}").Code)
	id, _ := e.plan(uidOwner, "rq-operator-pilot-0001")
	e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video"))
	opts := options(e.clock, 2)
	opts.RequireAudienceOperator = func(_ context.Context, _ dal.ReadTransaction, uid string, staffSpace coretypes.SpaceID, role string) error {
		if uid != "operator" || staffSpace != "askstage" || role != "audience_verifier" {
			return f.ErrForbidden
		}
		return nil
	}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	body := strings.TrimSuffix(refBody(id), "}") + `,"channel":{"platform":"youtube","handle":"@example-channel"},"subscribers":250}`
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, route, "", body).Code)
	for _, field := range []string{`"band":"up to 999"`, `"confirmedBy":"operator"`, `"confirmedAt":"2026-01-01T00:00:00Z"`, `"source":"read"`} {
		require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, route, uidOwner, strings.TrimSuffix(body, "}")+","+field+"}").Code)
	}
	require.Equal(t, http.StatusForbidden, e.do(http.MethodPost, route, uidOwner, body).Code)
	require.Equal(t, http.StatusConflict, e.do(http.MethodPost, route, "operator", strings.Replace(body, "@example-channel", "@changed", 1)).Code)
	require.Empty(t, e.storedShow(id).Level.Source)
	e.must(http.MethodPost, route, "operator", body)
	require.Equal(t, "operator", *e.storedShow(id).Level.ConfirmedBy)
}
