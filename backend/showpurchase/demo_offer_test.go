package showpurchase

import "testing"

func TestSingleShowSelectionCents(t *testing.T) {
	if c, err := SingleShowSelectionCents("", true); err != nil || c != 500 {
		t.Fatal(c, err)
	}
	if c, err := SingleShowSelectionCents("2", false); err != nil || c != 3900 {
		t.Fatal(c, err)
	}
}
