package dal4askstage

import (
	"testing"
	"time"
)

func TestDemoKeys(t *testing.T) {
	id := DemoID(time.Date(2026, 11, 19, 14, 0, 5, 0, time.FixedZone("x", 3600)), "sh_x")
	if id != "20261119T130005Z-sh_x" {
		t.Fatal(id)
	}
	if k := NewDemoKey(id); k.String() == "" || k.ID != id {
		t.Fatal(k)
	}
	if r := NewDemosRef(); r.Name() != "demos" {
		t.Fatal(r)
	}
}
