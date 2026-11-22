package askmicext

import (
	"testing"

	"github.com/sneat-co/askmic/backend/facade4askmic"
	"github.com/sneat-co/askmic/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestOrganizerAndStaffHostOptions(t *testing.T) {
	commerce := &struct{ showpurchase.Commerce }{}
	purchases := &struct{ facade4askmic.PurchasedShows }{}
	staff := &struct{ facade4askmic.StaffGrants }{}
	var opts facade4askmic.Options
	WithShowPurchases(commerce)(&opts)
	WithPurchasedShows(purchases)(&opts)
	WithStaffGrants(staff)(&opts)
	require.Same(t, commerce, opts.ShowPurchases)
	require.Same(t, purchases, opts.PurchasedShows)
	require.Same(t, staff, opts.StaffGrants)
}
