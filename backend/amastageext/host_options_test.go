package amastageext

import (
	"testing"

	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/amastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestOrganizerAndStaffHostOptions(t *testing.T) {
	commerce := &struct{ showpurchase.Commerce }{}
	purchases := &struct{ facade4amastage.PurchasedShows }{}
	staff := &struct{ facade4amastage.StaffGrants }{}
	var opts facade4amastage.Options
	WithShowPurchases(commerce)(&opts)
	WithPurchasedShows(purchases)(&opts)
	WithStaffGrants(staff)(&opts)
	require.Same(t, commerce, opts.ShowPurchases)
	require.Same(t, purchases, opts.PurchasedShows)
	require.Same(t, staff, opts.StaffGrants)
}
