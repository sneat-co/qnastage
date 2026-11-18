package askstageext

import (
	"testing"

	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestOrganizerAndStaffHostOptions(t *testing.T) {
	commerce := &struct{ showpurchase.Commerce }{}
	purchases := &struct{ facade4askstage.PurchasedShows }{}
	staff := &struct{ facade4askstage.StaffGrants }{}
	var opts facade4askstage.Options
	WithShowPurchases(commerce)(&opts)
	WithPurchasedShows(purchases)(&opts)
	WithStaffGrants(staff)(&opts)
	require.Same(t, commerce, opts.ShowPurchases)
	require.Same(t, purchases, opts.PurchasedShows)
	require.Same(t, staff, opts.StaffGrants)
}
