package api4askstage

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

func seedDemoClaim(t *testing.T, db dal.DB, by string, at time.Time) {
	t.Helper()
	c := &dbo4askstage.DemoClaimDbo{By: by, Space: "space-secret", Show: "sh_secret", At: at, RTMP: true, LiveSeconds: 600, Participants: 4}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewDemoKey(dal4askstage.DemoID(at, "sh_secret")), c))
	}); err != nil {
		t.Fatal(err)
	}
}

// demoSlotsScenario: GET demo_slots and a free demo's refused Go live
// (contract items 3 and 8).
func demoSlotsScenario(t *testing.T) []recorded {
	e, _, opts, id, _ := videoStartEnv(t)
	opts.UnpaidVideoSpaces = []coretypes.SpaceID{"another"}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	seedDemoClaim(t, e.db, uidOwner, e.clock.t.Add(-time.Hour))
	slots := e.must(http.MethodGet, PathDemoSlots, uidOwner, "")
	s := e.storedShow(id)
	s.Level.Demo = true
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(dal4askstage.ShowRef{SpaceID: spaceID, ShowID: id}), s))
	}); err != nil {
		t.Fatal(err)
	}
	used := e.do(http.MethodPost, PathStartVideoShow, uidOwner, fmt.Sprintf(`{"spaceID":%q,"showID":%q}`, spaceID, id))
	return []recorded{{"demo_slots", slots}, {"error_room_not_open", used}}
}

func TestDemoSlotsRoute(t *testing.T) {
	r := demoSlotsScenario(t)
	body := r[0].w.Body.String()
	if !strings.Contains(body, `"limit":12`) || !strings.Contains(body, `"eligible":false`) || strings.Contains(body, "secret") || strings.Contains(body, uidOwner) {
		t.Fatal(body)
	}
	if w := r[1].w; w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"code":"room_not_open"`) {
		t.Fatal(w.Code, w.Body)
	}
	var d ErrorDetail
	demoRefusalTimes(&facade4askstage.DemoUnavailable{Reason: facade4askstage.ErrDemoPoolFull, NextAt: time.Unix(0, 0)}, &d)
	if d.NextFreeAt != "1970-01-01T00:00:00Z" || d.NextEligibleAt != "" {
		t.Fatal(d)
	}
	d = ErrorDetail{}
	demoRefusalTimes(&facade4askstage.DemoUnavailable{Reason: facade4askstage.ErrDemoAccountUsed, NextAt: time.Unix(0, 0)}, &d)
	if d.NextEligibleAt == "" || d.NextFreeAt != "" || classify(facade4askstage.ErrDemoAccountUsed).Code != "demo_account_used" || classify(facade4askstage.ErrDemoPoolFull).Code != "demo_pool_full" {
		t.Fatal(d)
	}
}
