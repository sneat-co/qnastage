package dbo4amastage

import (
	"testing"
	"time"
)

func TestFreeShowGrantValidate(t *testing.T) {
	at := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	good := func() FreeShowGrantDbo {
		return FreeShowGrantDbo{CodeID: "FREECODE22", GrantedByUserID: "u-admin", ClaimantUserID: "u-bob",
			Target: FreeShowTarget{Kind: "email", Email: "bob@example.com"}, Units: 2, Band: "3",
			Uses: []PurchaseUse{{ShowID: "a"}}, Revision: 1, ClaimedAt: at, PeriodEnd: at.Add(FreeShowGrantPeriod)}
	}
	g := good()
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	g.Target = FreeShowTarget{Kind: "twitch", Platform: "twitch", ChannelID: "4455"}
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*FreeShowGrantDbo){
		"no code":         func(g *FreeShowGrantDbo) { g.CodeID = "" },
		"lower-case code": func(g *FreeShowGrantDbo) { g.CodeID = "freecode22" },
		"no units":        func(g *FreeShowGrantDbo) { g.Units = 0 },
		"too many units":  func(g *FreeShowGrantDbo) { g.Units = 6 },
		"uses over units": func(g *FreeShowGrantDbo) { g.Units = 1; g.Uses = []PurchaseUse{{ShowID: "a"}, {ShowID: "b"}} },
		"band":            func(g *FreeShowGrantDbo) { g.Band = "6" },
		"band length":     func(g *FreeShowGrantDbo) { g.Band = "" },
		"revision":        func(g *FreeShowGrantDbo) { g.Revision = 0 },
		"period":          func(g *FreeShowGrantDbo) { g.PeriodEnd = at },
		"email channel":   func(g *FreeShowGrantDbo) { g.Target.ChannelID = "x" },
		"no email":        func(g *FreeShowGrantDbo) { g.Target.Email = "" },
		"email platform":  func(g *FreeShowGrantDbo) { g.Target.Platform = "youtube" },
		"channel email": func(g *FreeShowGrantDbo) {
			g.Target = FreeShowTarget{Kind: "youtube", Platform: "youtube", ChannelID: "UC", Email: "a@b.c"}
		},
		"platform mismatch": func(g *FreeShowGrantDbo) {
			g.Target = FreeShowTarget{Kind: "youtube", Platform: "twitch", ChannelID: "UC"}
		},
		"kind":          func(g *FreeShowGrantDbo) { g.Target = FreeShowTarget{Kind: "kick"} },
		"empty use":     func(g *FreeShowGrantDbo) { g.Uses = []PurchaseUse{{}} },
		"duplicate use": func(g *FreeShowGrantDbo) { g.Uses = []PurchaseUse{{ShowID: "a"}, {ShowID: "a"}} },
	} {
		g := good()
		edit(&g)
		if g.Validate() == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
