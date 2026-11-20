package facade4askstage

import (
	"context"
	"reflect"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
)

// The show-code claims: every show create_show ever made claims its code at
// ext/askstage/slugNamespaces/show/claims/{code} with claimedBy = its
// creator (slugs.WithClaimedBy). Deleting a plan releases the code to a
// tombstone, which keeps claimedBy, so the claims are durable show-creation
// history per creator.
const (
	showClaimsNamespaces = "slugNamespaces" // slugs' namespace collection
	showClaimsCollection = "claims"         // slugs' claims collection
	showClaimedByField   = "claimedBy"      // slugs' claimedBy field
)

func showClaimsRef() dal.CollectionRef {
	namespace := record.NewKeyWithParentAndID(record.NewKeyWithID(const4askstage.ExtCollection, const4askstage.ExtensionIDString), showClaimsNamespaces, const4askstage.ShowSlugKind)
	return dal.NewCollectionRef(showClaimsCollection, "", namespace)
}

// FirstShowReferralEligibility is referral4invitus's FixPointEligibility for
// AskStage (referral.go): userID is eligible only while they have never
// created a show, i.e. no show code was ever claimed by them, live or
// released. create_show calls the Referrals port before it claims the new
// show's code, so the creator's first ever new show is eligible and every
// later one is not; an account whose first show succeeded without referral
// work stays ineligible. It reads only in tx (one equality query, at most
// one key) and writes nothing. Another product is never eligible.
func FirstShowReferralEligibility(ctx context.Context, tx dal.ReadSession, productID, userID string) (bool, error) {
	if productID != DiscountProductID || userID == "" {
		return false, nil
	}
	query := dal.NewQueryBuilder(dal.From(showClaimsRef())).
		WhereField(showClaimedByField, dal.Equal, userID).
		Limit(1).
		SelectKeysOnly(reflect.String)
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
	if err != nil {
		return false, err
	}
	return len(records) == 0, nil
}
