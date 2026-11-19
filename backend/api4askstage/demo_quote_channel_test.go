package api4askstage

import (
	"encoding/json"
	"testing"

	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// A demo has no channel and no tier: its quote answer carries neither, not an
// empty channel object and an empty tier (the page would print them).
func TestQuoteChannelOmittedWhenEmpty(t *testing.T) {
	if got := quoteChannel(dbo4askstage.ShowChannel{}); got != nil {
		t.Fatalf("%+v", got)
	}
	if got := quoteChannel(dbo4askstage.ShowChannel{Platform: "youtube", Handle: "@x"}); got == nil || got.Handle != "@x" {
		t.Fatalf("%+v", got)
	}
	b, err := json.Marshal(singleShowCheckoutQuoteAnswer{PriceCents: 500, Demo: true, Channel: quoteChannel(dbo4askstage.ShowChannel{})})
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
