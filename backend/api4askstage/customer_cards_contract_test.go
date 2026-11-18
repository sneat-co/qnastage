package api4askstage

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/stretchr/testify/require"
)

// Paymentus owns the enabled HTTP protocol and AskStage owns its authenticated
// router. The replay is generated from Paymentus's actual handler, including
// its public DTOs and errors. See testdata/card-provider/README.md.
func customerCardScenario(t *testing.T) []recorded {
	t.Helper()
	e, o := purchaseEnv(t)
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	e.api = New(db, o)
	out := []recorded{{"card_withdrawals_disabled", e.must(http.MethodGet, "card_withdrawals", uidOwner, "")}}
	type exchange struct {
		Name, Method, Route       string
		Request                   json.RawMessage
		Status                    int
		CacheControl, ContentType string
		Response                  json.RawMessage
	}
	data, err := os.ReadFile("testdata/card-provider/exchanges.json")
	require.NoError(t, err)
	var exchanges []exchange
	require.NoError(t, json.Unmarshal(data, &exchanges))
	for _, x := range exchanges {
		var called bool
		o.TestCustomerCards = cardHandler(func(w http.ResponseWriter, r *http.Request, uid, action string) {
			called = true
			require.Equal(t, uidOwner, uid)
			require.Equal(t, x.Method, r.Method)
			require.Equal(t, RoutePrefix+x.Route, r.URL.RequestURI())
			route, _, _ := strings.Cut(x.Route, "?")
			require.Equal(t, route, action)
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			if x.Request != nil {
				require.JSONEq(t, string(x.Request), string(body))
			} else {
				require.Empty(t, body)
			}
			w.Header().Set("Cache-Control", x.CacheControl)
			w.Header().Set("Content-Type", x.ContentType)
			w.WriteHeader(x.Status)
			_, err = w.Write(x.Response)
			require.NoError(t, err)
		})
		e.api = New(db, o)
		response := e.do(x.Method, x.Route, uidOwner, string(x.Request))
		require.True(t, called, x.Name)
		require.Equal(t, x.Status, response.Code, x.Name)
		out = append(out, recorded{x.Name, response})
	}
	return out
}
