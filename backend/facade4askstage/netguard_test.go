package facade4askstage

import (
	"errors"
	"net/http"
	"os"
	"testing"
)

// errNoNetwork: the facade's tests never reach a network; every port is a
// fake and the database is in memory.
var errNoNetwork = errors.New("facade4askstage tests: network access refused")

type noNetwork struct{}

func (noNetwork) RoundTrip(*http.Request) (*http.Response, error) { return nil, errNoNetwork }

func TestMain(m *testing.M) {
	http.DefaultTransport = noNetwork{}
	http.DefaultClient = &http.Client{Transport: noNetwork{}}
	os.Exit(m.Run())
}

func TestNetworkGuard(t *testing.T) {
	res, err := http.Get("https://guard.invalid/")
	if res != nil {
		_ = res.Body.Close()
	}
	if !errors.Is(err, errNoNetwork) {
		t.Fatal("network guard not installed:", err)
	}
}
