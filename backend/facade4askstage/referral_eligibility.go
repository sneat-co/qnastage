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
//
// Why this one check is complete for old data, too: create_show is the only
// production writer of AskStage show records and of show-code claims, and it
// has claimed each new show's code with WithClaimedBy since its first commit
// (9d4be6a, 2026-11-14, "T0 create show with stamp and code claim in one
// transaction"); every other slugs.Claim of this namespace in the history is
// in a _test.go file. So no show predates claimedBy, and no claim is ever
// deleted (Release leaves a tombstone). A check of show records instead would
// be incomplete (DeleteShow removes the record) and need a cross-Space
// collection-group query; Space membership would need a scan per Space.
//
// The slugs package exports neither its collection names nor its field
// name; TestFirstShowReferralEligibilityFollowsSlugsStorage fails when they
// change.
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
