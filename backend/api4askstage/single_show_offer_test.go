package api4askstage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/askstage/backend/purchase4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

func singleShowScenario(t *testing.T) recorded {
	e, o := purchaseEnv(t)
	route := PathSingleShowOffer
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, route, uidOwner, "{}").Code)
	o.SingleShowAudience = purchase4askstage.RecordedShowEvidence{MaxAudienceAge: time.Hour, Now: e.clock.now}
	o.RequireAudienceOperator = func(_ context.Context, _ dal.ReadTransaction, uid string, space coretypes.SpaceID, role string) error {
		if uid == "operator" && space == "askstage" && role == "audience_verifier" {
			return nil
		}
		return f.ErrForbidden
	}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	id, _ := e.plan(uidOwner, "rq-single-show-offer")
	e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video"))
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	body := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"tier":"0"}`, spaceID, id)
	for _, uid := range []string{"", uidMember, uidHost} {
		require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, route, uid, body).Code)
	}
	unverified := e.do(http.MethodPost, route, uidOwner, body)
	require.Equal(t, http.StatusConflict, unverified.Code)
	require.Contains(t, unverified.Body.String(), "purchase_audience_unverified")
	confirmation := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"channel":{"platform":"youtube","handle":"@example-channel"},"subscribers":250}`, spaceID, id)
	e.must(http.MethodPost, PathConfirmShowAudience, "operator", confirmation)
	reply := e.must(http.MethodPost, route, uidOwner, body)
	higherSelection := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"tier":"1"}`, spaceID, id)
	stale := e.do(http.MethodPost, route, uidOwner, higherSelection)
	require.Equal(t, http.StatusConflict, stale.Code)
	require.Contains(t, stale.Body.String(), "purchase_quote_changed")
	fresh := e.must(http.MethodPost, route, uidAdmin, refBody(id))
	var quote singleShowQuote
	require.NoError(t, json.Unmarshal(fresh.Body.Bytes(), &quote))
	require.Equal(t, "0", quote.Tier)
	require.Equal(t, 1900, quote.PriceCents)
	demoSelection := e.do(http.MethodPost, route, uidOwner, fmt.Sprintf(`{"spaceID":%q,"showID":%q,"demo":true}`, spaceID, id))
	require.Equal(t, http.StatusConflict, demoSelection.Code) // a demo selection must match the show
	require.Nil(t, e.storedShow(id).Charge)
	return recorded{route, reply}
}

func TestRedemptionAudienceRefusalKeepsItsOwnCode(t *testing.T) {
	e := newEnv(t)
	host := &syntheticHost{db: e.db, now: e.clock.now}
	store, err := purchase4askstage.NewStore(e.db, host, e.clock.now)
	require.NoError(t, err)
	bookings, err := store.ShowReservations(host)
	require.NoError(t, err)
	err = e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return bookings.Reserve(ctx, tx, testShow, f.Caller{UserID: uidOwner}, &dbo4askstage.ShowDbo{}, e.clock.now(), e.clock.now().Add(time.Hour))
	})
	require.ErrorIs(t, err, showpurchase.ErrAudienceUnverified)
	require.Equal(t, "redemption_audience_unverified", classify(err).Code)
}
