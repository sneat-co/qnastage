package api4amastage

import (
	"encoding/json"
	"testing"

	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// A demo has no channel and no tier: its quote answer carries neither, not an
// empty channel object and an empty tier (the page would print them).
func TestQuoteChannelOmittedWhenEmpty(t *testing.T) {
	if got := quoteChannel(dbo4amastage.ShowChannel{}); got != nil {
		t.Fatalf("%+v", got)
	}
	if got := quoteChannel(dbo4amastage.ShowChannel{Platform: "youtube", Handle: "@x"}); got == nil || got.Handle != "@x" {
		t.Fatalf("%+v", got)
	}
	b, err := json.Marshal(singleShowCheckoutQuoteAnswer{PriceCents: 500, Demo: true, Channel: quoteChannel(dbo4amastage.ShowChannel{})})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"channel", "tier"} {
		if _, ok := m[k]; ok {
			t.Fatalf("%s present: %s", k, b)
		}
	}
}
