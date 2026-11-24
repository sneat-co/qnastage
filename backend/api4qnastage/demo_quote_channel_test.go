package api4qnastage

import (
	"encoding/json"
	"testing"

	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// A demo has no channel and no tier: its quote answer carries neither, not an
// empty channel object and an empty tier (the page would print them).
func TestQuoteChannelOmittedWhenEmpty(t *testing.T) {
	if got := quoteChannel(dbo4qnastage.ShowChannel{}); got != nil {
		t.Fatalf("%+v", got)
	}
	if got := quoteChannel(dbo4qnastage.ShowChannel{Platform: "youtube", Handle: "@x"}); got == nil || got.Handle != "@x" {
		t.Fatalf("%+v", got)
	}
	b, err := json.Marshal(singleShowCheckoutQuoteAnswer{PriceCents: 500, Demo: true, Channel: quoteChannel(dbo4qnastage.ShowChannel{})})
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
