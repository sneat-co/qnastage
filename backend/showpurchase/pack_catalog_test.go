package showpurchase

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestDeliveredUnitUsesEntireOriginalPackOffer(t *testing.T) {
	for _, plan := range []string{"pack5", "pack10"} {
		for _, tier := range []string{"0", "1", "2", "3", "4", "5"} {
			o, err := packOfferV1(plan, tier)
			require.NoError(t, err)
			unit, err := o.PackUnitCentsV1()
			require.NoError(t, err)
			require.Equal(t, o.PaidCents, unit*o.Units)
			require.Less(t, unit, o.SingleCents)
		}
	}
	o, err := packOfferV1("pack5", "0")
	require.NoError(t, err)
	for _, change := range []func(*Offer){
		func(o *Offer) { o.Plan = "monthly" },
		func(o *Offer) { o.Tier = "unknown" },
		func(o *Offer) { o.Units++ },
		func(o *Offer) { o.PaidCents += o.Units },
		func(o *Offer) { o.SingleCents++ },
	} {
		q := o
		change(&q)
		_, err := q.PackUnitCentsV1()
		require.Error(t, err)
	}
}
