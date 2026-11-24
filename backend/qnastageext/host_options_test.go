package qnastageext

import (
	"testing"

	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestOrganizerAndStaffHostOptions(t *testing.T) {
	commerce := &struct{ showpurchase.Commerce }{}
	purchases := &struct{ facade4qnastage.PurchasedShows }{}
	staff := &struct{ facade4qnastage.StaffGrants }{}
	var opts facade4qnastage.Options
	WithShowPurchases(commerce)(&opts)
	WithPurchasedShows(purchases)(&opts)
	WithStaffGrants(staff)(&opts)
	require.Same(t, commerce, opts.ShowPurchases)
	require.Same(t, purchases, opts.PurchasedShows)
	require.Same(t, staff, opts.StaffGrants)
}
