package api4askstage

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/purchase4askstage"
	"github.com/stretchr/testify/require"
)

type knownShowTier string

func (tier knownShowTier) AudienceTier(context.Context, dal.ReadTransaction, dal4askstage.ShowRef, *dbo4askstage.ShowDbo) (string, error) {
	return string(tier), nil
}

func singleShowScenario(t *testing.T) recorded {
	e, o := purchaseEnv(t)
	o.SingleShowAudience = knownShowTier("0")
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	id, _ := e.plan(uidOwner, "rq-single-show-offer")
	e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video"))
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	body := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"tier":"0"}`, spaceID, id)
	for _, uid := range []string{"", uidMember} {
		require.NotEqual(t, http.StatusOK, e.do(http.MethodPost, PathSingleShowOffer, uid, body).Code)
	}
	mismatch := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"tier":"1"}`, spaceID, id)
	require.Equal(t, http.StatusConflict, e.do(http.MethodPost, PathSingleShowOffer, uidOwner, mismatch).Code)
	reply := e.must(http.MethodPost, PathSingleShowOffer, uidOwner, body)
	o.SingleShowAudience = purchase4askstage.RecordedShowEvidence{MaxAudienceAge: time.Hour}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	unverified := e.do(http.MethodPost, PathSingleShowOffer, uidOwner, body)
	require.Equal(t, http.StatusConflict, unverified.Code)
	require.Contains(t, unverified.Body.String(), "purchase_audience_unverified")
	require.Nil(t, e.storedShow(id).Charge)
	return recorded{PathSingleShowOffer, reply}
}
