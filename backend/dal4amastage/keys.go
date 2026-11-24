// Package dal4amastage builds the keys of AMAStage's records, exactly at the
// paths of STORAGE_SHEETS.md "Where everything hangs" (backstage
// docs/amastage, revision 13 at a45ce170) and SHOW_RECORD_SHEET.md (Sheet 1a,
// R1 and R2, approved 2026-11-15): the show is its own record under the
// AMAStage space record, and everything under a show moved beneath it
// unchanged.
package dal4amastage

import (
	"strconv"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ShowRef names one show: its Space and its ID. Once a show is dated, its
// calendar entry spaces/{space}/ext/calendarius/happenings/{showID} has the
// same ID (Sheet 1a, F11), so nothing links them.
type ShowRef struct {
	SpaceID coretypes.SpaceID
	ShowID  string
}

// NewSpaceRecordKey is spaces/{space}/ext/amastage, the AMAStage space record
// (revision 14, Appendix B; Sheet 1a, R3).
// spaceID must have passed coretypes.ValidateSpaceID: NewSpaceKey panics.
func NewSpaceRecordKey(spaceID coretypes.SpaceID) *record.Key {
	return record.NewKeyWithParentAndID(coretypes.NewSpaceKey(spaceID), const4amastage.ExtCollection, const4amastage.ExtensionIDString)
}

// NewShowKey is spaces/{space}/ext/amastage/shows/{showID}, the show record
// (Sheet 1a, R1).
func NewShowKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(show.SpaceID), const4amastage.ShowsCollection, show.ShowID)
}

// NewPurchaseKey identifies one settled purchase inside the original Space.
func NewPurchaseKey(spaceID coretypes.SpaceID, purchaseID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(spaceID), const4amastage.PurchasesCollection, purchaseID)
}

func NewPurchasesRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4amastage.PurchasesCollection, "", NewSpaceRecordKey(spaceID))
}

// NewFreeShowGrantKey is spaces/{space}/ext/amastage/freeShowGrants/{codeID},
// the free shows one code granted the Space (storage F2).
func NewFreeShowGrantKey(spaceID coretypes.SpaceID, codeID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(spaceID), const4amastage.FreeShowGrantsCollection, codeID)
}

// NewFreeShowGrantsRef is the collection of a Space's free-show grants.
func NewFreeShowGrantsRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4amastage.FreeShowGrantsCollection, "", NewSpaceRecordKey(spaceID))
}

// NewShowsRef is the collection spaces/{space}/ext/amastage/shows, for T0's
// count of shows not started and the list of plans (Sheet 1a, R2: the state
// index).
func NewShowsRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4amastage.ShowsCollection, "", NewSpaceRecordKey(spaceID))
}

// NewQuestionKey is …/shows/{showID}/questions/{questionID} (Sheet A).
func NewQuestionKey(show ShowRef, questionID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4amastage.QuestionsCollection, questionID)
}

// NewPersonKey is …/shows/{showID}/people/{userID} (Sheet A).
func NewPersonKey(show ShowRef, userID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4amastage.PeopleCollection, userID)
}

// NewVoteCountKey is …/shows/{showID}/voteCounts/{n} (Sheet A).
func NewVoteCountKey(show ShowRef, n int) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4amastage.VoteCountsCollection, strconv.Itoa(n))
}

// NewControlsKey is …/shows/{showID}/board/controls (Sheet A).
func NewControlsKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4amastage.BoardCollection, const4amastage.BoardControlsID)
}

// NewOpenKey is …/shows/{showID}/board/open (Sheet A).
func NewOpenKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4amastage.BoardCollection, const4amastage.BoardOpenID)
}

// NewPageKey is …/shows/{showID}/board/page-{k} (Sheet A).
func NewPageKey(show ShowRef, k int) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4amastage.BoardCollection, const4amastage.BoardPageIDPrefix+strconv.Itoa(k))
}

// NewStampKey is ext/amastage/showStamps/{stampID}, the public note
// (decisions 2a, 2b).
func NewStampKey(stampID string) *record.Key {
	root := record.NewKeyWithID(const4amastage.ExtCollection, const4amastage.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4amastage.ShowStampsCollection, stampID)
}

// DemoIDTime is the time part of a demo claim's ID: the go-live time in UTC.
const DemoIDTime = "20060102T150405Z"

// DemoID is a demo claim's ID: the go-live time, yyyyMMddTHHmmssZ, then
// "-{showID}", so two demos live in the same second do not collide and IDs
// sort by time (L36).
func DemoID(liveAt time.Time, showID string) string {
	return liveAt.UTC().Format(DemoIDTime) + "-" + showID
}

// NewDemoKey is ext/amastage/demos/{demoID}, one demo's claim (L36).
func NewDemoKey(demoID string) *record.Key {
	root := record.NewKeyWithID(const4amastage.ExtCollection, const4amastage.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4amastage.DemosCollection, demoID)
}

// NewDemosRef is the collection ext/amastage/demos, for the free-pool and
// per-account counts and the slot list.
func NewDemosRef() dal.CollectionRef {
	root := record.NewKeyWithID(const4amastage.ExtCollection, const4amastage.ExtensionIDString)
	return dal.NewCollectionRef(const4amastage.DemosCollection, "", root)
}

// NewQuestionsRef is the collection …/shows/{showID}/questions, for the count
// of question records (Appendix E).
func NewQuestionsRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4amastage.QuestionsCollection, "", NewShowKey(show))
}

// NewPeopleRef is the collection …/shows/{showID}/people, for the count of
// person records (Appendix E).
func NewPeopleRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4amastage.PeopleCollection, "", NewShowKey(show))
}

func NewFollowUpKey(show ShowRef, roomID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4amastage.FollowUpsCollection, roomID)
}
func NewFollowUpsRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4amastage.FollowUpsCollection, "", NewShowKey(show))
}
