// Package dal4qnastage builds the keys of QnAStage's records, exactly at the
// paths of STORAGE_SHEETS.md "Where everything hangs" (backstage
// docs/qnastage, revision 13 at a45ce170) and SHOW_RECORD_SHEET.md (Sheet 1a,
// R1 and R2, approved 2026-11-15): the show is its own record under the
// QnAStage space record, and everything under a show moved beneath it
// unchanged.
package dal4qnastage

import (
	"strconv"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/sneat-core-modules/userus/dal4userus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ShowRef names one show: its Space and its ID. Once a show is dated, its
// calendar entry spaces/{space}/ext/calendarius/happenings/{showID} has the
// same ID (Sheet 1a, F11), so nothing links them.
type ShowRef struct {
	SpaceID coretypes.SpaceID
	ShowID  string
}

// NewSpaceRecordKey is spaces/{space}/ext/qnastage, the QnAStage space record
// (revision 14, Appendix B; Sheet 1a, R3).
// spaceID must have passed coretypes.ValidateSpaceID: NewSpaceKey panics.
func NewSpaceRecordKey(spaceID coretypes.SpaceID) *record.Key {
	return record.NewKeyWithParentAndID(coretypes.NewSpaceKey(spaceID), const4qnastage.ExtCollection, const4qnastage.ExtensionIDString)
}

// NewShowKey is spaces/{space}/ext/qnastage/shows/{showID}, the show record
// (Sheet 1a, R1).
func NewShowKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(show.SpaceID), const4qnastage.ShowsCollection, show.ShowID)
}

// NewPurchaseKey identifies one settled purchase inside the original Space.
func NewPurchaseKey(spaceID coretypes.SpaceID, purchaseID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(spaceID), const4qnastage.PurchasesCollection, purchaseID)
}

func NewPurchasesRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4qnastage.PurchasesCollection, "", NewSpaceRecordKey(spaceID))
}

// NewFreeShowGrantKey is spaces/{space}/ext/qnastage/freeShowGrants/{codeID},
// the free shows one code granted the Space (storage F2).
func NewFreeShowGrantKey(spaceID coretypes.SpaceID, codeID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(spaceID), const4qnastage.FreeShowGrantsCollection, codeID)
}

// NewFreeShowGrantsRef is the collection of a Space's free-show grants.
func NewFreeShowGrantsRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4qnastage.FreeShowGrantsCollection, "", NewSpaceRecordKey(spaceID))
}

// NewShowsRef is the collection spaces/{space}/ext/qnastage/shows, for T0's
// count of shows not started and the list of plans (Sheet 1a, R2: the state
// index).
func NewShowsRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4qnastage.ShowsCollection, "", NewSpaceRecordKey(spaceID))
}

// NewQuestionKey is …/shows/{showID}/questions/{questionID} (Sheet A).
func NewQuestionKey(show ShowRef, questionID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4qnastage.QuestionsCollection, questionID)
}

// NewPersonKey is …/shows/{showID}/people/{userID} (Sheet A).
func NewPersonKey(show ShowRef, userID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4qnastage.PeopleCollection, userID)
}

// NewVoteCountKey is …/shows/{showID}/voteCounts/{n} (Sheet A).
func NewVoteCountKey(show ShowRef, n int) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4qnastage.VoteCountsCollection, strconv.Itoa(n))
}

// NewControlsKey is …/shows/{showID}/board/controls (Sheet A).
func NewControlsKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4qnastage.BoardCollection, const4qnastage.BoardControlsID)
}

// NewOpenKey is …/shows/{showID}/board/open (Sheet A).
func NewOpenKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4qnastage.BoardCollection, const4qnastage.BoardOpenID)
}

// NewPageKey is …/shows/{showID}/board/page-{k} (Sheet A).
func NewPageKey(show ShowRef, k int) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4qnastage.BoardCollection, const4qnastage.BoardPageIDPrefix+strconv.Itoa(k))
}

// NewStampKey is ext/qnastage/showStamps/{stampID}, the public note
// (decisions 2a, 2b).
func NewStampKey(stampID string) *record.Key {
	root := record.NewKeyWithID(const4qnastage.ExtCollection, const4qnastage.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4qnastage.ShowStampsCollection, stampID)
}

// DemoIDTime is the time part of a demo claim's ID: the go-live time in UTC.
const DemoIDTime = "20060102T150405Z"

// DemoID is a demo claim's ID: the go-live time, yyyyMMddTHHmmssZ, then
// "-{showID}", so two demos live in the same second do not collide and IDs
// sort by time (L36).
func DemoID(liveAt time.Time, showID string) string {
	return liveAt.UTC().Format(DemoIDTime) + "-" + showID
}

// NewDemoKey is ext/qnastage/demos/{demoID}, one demo's claim (L36).
func NewDemoKey(demoID string) *record.Key {
	root := record.NewKeyWithID(const4qnastage.ExtCollection, const4qnastage.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4qnastage.DemosCollection, demoID)
}

// NewDemosRef is the collection ext/qnastage/demos, for the free-pool and
// per-account counts and the slot list.
func NewDemosRef() dal.CollectionRef {
	root := record.NewKeyWithID(const4qnastage.ExtCollection, const4qnastage.ExtensionIDString)
	return dal.NewCollectionRef(const4qnastage.DemosCollection, "", root)
}

// NewQuestionsRef is the collection …/shows/{showID}/questions, for the count
// of question records (Appendix E).
func NewQuestionsRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4qnastage.QuestionsCollection, "", NewShowKey(show))
}

// NewPeopleRef is the collection …/shows/{showID}/people, for the count of
// person records (Appendix E).
func NewPeopleRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4qnastage.PeopleCollection, "", NewShowKey(show))
}

func NewFollowUpKey(show ShowRef, roomID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4qnastage.FollowUpsCollection, roomID)
}
func NewFollowUpsRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4qnastage.FollowUpsCollection, "", NewShowKey(show))
}

// NewAskQuestionKey identifies a submission to a Space's permanent Ask page.
func NewAskQuestionKey(spaceID coretypes.SpaceID, id string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(spaceID), const4qnastage.AskQuestionsCollection, id)
}

func NewAskQuestionsRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4qnastage.AskQuestionsCollection, "", NewSpaceRecordKey(spaceID))
}

// NewPrivatePackOfferKey names a server-only offer for a single buyer.
func NewPrivatePackOfferKey(userID, offerID string) *record.Key {
	return record.NewKeyWithParentAndID(dal4userus.NewUserExtKey(userID, const4qnastage.ExtensionID), "privatePackOffers", offerID)
}

// NewUserExtKey is users/{userID}/ext/qnastage.
func NewUserExtKey(userID string) *record.Key {
	return dal4userus.NewUserExtKey(userID, const4qnastage.ExtensionID)
}

// NewFoundingConfigKey is ext/qnastage/foundingConfig/{campaignID}.
func NewFoundingConfigKey(campaignID string) *record.Key {
	root := record.NewKeyWithID(const4qnastage.ExtCollection, const4qnastage.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4qnastage.FoundingConfigCollection, campaignID)
}

// FoundingTierKeyID returns the composite document ID {campaignID}_{tier}.
func FoundingTierKeyID(campaignID, tier string) string {
	return campaignID + "_" + tier
}

// NewFoundingTierKey is ext/qnastage/foundingTiers/{campaignID}_{tier}.
func NewFoundingTierKey(campaignID, tier string) *record.Key {
	root := record.NewKeyWithID(const4qnastage.ExtCollection, const4qnastage.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4qnastage.FoundingTiersCollection, FoundingTierKeyID(campaignID, tier))
}

// NewFoundingDirectoryKey is ext/qnastage/foundingDirectory/{membershipID}.
func NewFoundingDirectoryKey(membershipID string) *record.Key {
	root := record.NewKeyWithID(const4qnastage.ExtCollection, const4qnastage.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4qnastage.FoundingDirectoryCollection, membershipID)
}

// NewFoundingDirectoryRef is the collection ext/qnastage/foundingDirectory.
func NewFoundingDirectoryRef() dal.CollectionRef {
	root := record.NewKeyWithID(const4qnastage.ExtCollection, const4qnastage.ExtensionIDString)
	return dal.NewCollectionRef(const4qnastage.FoundingDirectoryCollection, "", root)
}

// NewFoundingOrderKey is spaces/{spaceID}/ext/qnastage/foundingOrders/{orderID}.
func NewFoundingOrderKey(spaceID coretypes.SpaceID, orderID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(spaceID), const4qnastage.FoundingOrdersCollection, orderID)
}

// NewFoundingOrdersRef is the collection spaces/{spaceID}/ext/qnastage/foundingOrders.
func NewFoundingOrdersRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4qnastage.FoundingOrdersCollection, "", NewSpaceRecordKey(spaceID))
}
