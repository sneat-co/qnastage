package api4askstage

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

type backedReview struct {
	scope        s.Scope
	id, revision string
}

func (r *backedReview) Review(_ context.Context, scope s.Scope, id string) (s.RenewalQuote, error) {
	r.scope = scope
	r.id = id
	return s.RenewalQuote{PurchaseID: id}, nil
}
func (r *backedReview) Accept(ctx context.Context, scope s.Scope, id, revision string) (s.RenewalQuote, error) {
	r.revision = revision
	return r.Review(ctx, scope, id)
}
func TestRenewalRoutesUseSignedOriginalPayer(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	backend := new(backedReview)
	rev := strings.Repeat("a", 64)
	for _, enabled := range []bool{false, true} {
		if enabled {
			o.PurchaseRenewals = backend
		}
		e.api = New(db, o)
		for _, path := range []string{PathReviewShowRenewal, PathAcceptShowRenewal} {
			body := fmt.Sprintf(`{"spaceID":%q,"purchaseID":"in_private"}`, spaceID)
			if path == PathAcceptShowRenewal {
				body = fmt.Sprintf(`{"spaceID":%q,"purchaseID":"in_private","revision":%q}`, spaceID, rev)
			}
			require.Equal(t, 400, e.do(http.MethodPost, path, uidOwner, `{"spaceID":"?"}`).Code)
			require.Equal(t, 400, e.do(http.MethodPost, path, uidOwner, fmt.Sprintf(`{"spaceID":%q}`, spaceID)).Code)
			if !enabled {
				require.Equal(t, 503, e.do(http.MethodPost, path, uidOwner, body).Code)
				continue
			}
			e.must(http.MethodPost, path, uidOwner, body)
			require.Equal(t, string(spaceID), backend.scope.SpaceID)
			require.Equal(t, uidOwner, backend.scope.PayerUserID)
			require.Equal(t, "in_private", backend.id)
		}
	}
	require.Equal(t, rev, backend.revision)
}
