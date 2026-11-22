// Package dal4askmic builds the keys of AskMic's records, exactly at the
// paths of STORAGE_SHEETS.md "Where everything hangs" (backstage
// docs/askmic, revision 13 at a45ce170) and SHOW_RECORD_SHEET.md (Sheet 1a,
// R1 and R2, approved 2026-11-15): the show is its own record under the
// AskMic space record, and everything under a show moved beneath it
// unchanged.
package dal4askmic

import (
	"strconv"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askmic/backend/const4askmic"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ShowRef names one show: its Space and its ID. Once a show is dated, its
// calendar entry spaces/{space}/ext/calendarius/happenings/{showID} has the
// same ID (Sheet 1a, F11), so nothing links them.
type ShowRef struct {
	SpaceID coretypes.SpaceID
	ShowID  string
}

// NewSpaceRecordKey is spaces/{space}/ext/askmic, the AskMic space record
// (revision 14, Appendix B; Sheet 1a, R3).
// spaceID must have passed coretypes.ValidateSpaceID: NewSpaceKey panics.
func NewSpaceRecordKey(spaceID coretypes.SpaceID) *record.Key {
	return record.NewKeyWithParentAndID(coretypes.NewSpaceKey(spaceID), const4askmic.ExtCollection, const4askmic.ExtensionIDString)
}

// NewShowKey is spaces/{space}/ext/askmic/shows/{showID}, the show record
// (Sheet 1a, R1).
func NewShowKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(show.SpaceID), const4askmic.ShowsCollection, show.ShowID)
}

// NewPurchaseKey identifies one settled purchase inside the original Space.
func NewPurchaseKey(spaceID coretypes.SpaceID, purchaseID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(spaceID), const4askmic.PurchasesCollection, purchaseID)
}

func NewPurchasesRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4askmic.PurchasesCollection, "", NewSpaceRecordKey(spaceID))
}

// NewFreeShowGrantKey is spaces/{space}/ext/askmic/freeShowGrants/{codeID},
// the free shows one code granted the Space (storage F2).
func NewFreeShowGrantKey(spaceID coretypes.SpaceID, codeID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceRecordKey(spaceID), const4askmic.FreeShowGrantsCollection, codeID)
}

// NewFreeShowGrantsRef is the collection of a Space's free-show grants.
func NewFreeShowGrantsRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4askmic.FreeShowGrantsCollection, "", NewSpaceRecordKey(spaceID))
}

// NewShowsRef is the collection spaces/{space}/ext/askmic/shows, for T0's
// count of shows not started and the list of plans (Sheet 1a, R2: the state
// index).
func NewShowsRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	return dal.NewCollectionRef(const4askmic.ShowsCollection, "", NewSpaceRecordKey(spaceID))
}

// NewQuestionKey is …/shows/{showID}/questions/{questionID} (Sheet A).
func NewQuestionKey(show ShowRef, questionID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askmic.QuestionsCollection, questionID)
}

// NewPersonKey is …/shows/{showID}/people/{userID} (Sheet A).
func NewPersonKey(show ShowRef, userID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askmic.PeopleCollection, userID)
}

// NewVoteCountKey is …/shows/{showID}/voteCounts/{n} (Sheet A).
func NewVoteCountKey(show ShowRef, n int) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askmic.VoteCountsCollection, strconv.Itoa(n))
}

// NewControlsKey is …/shows/{showID}/board/controls (Sheet A).
func NewControlsKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askmic.BoardCollection, const4askmic.BoardControlsID)
}

// NewOpenKey is …/shows/{showID}/board/open (Sheet A).
func NewOpenKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askmic.BoardCollection, const4askmic.BoardOpenID)
}

// NewPageKey is …/shows/{showID}/board/page-{k} (Sheet A).
func NewPageKey(show ShowRef, k int) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askmic.BoardCollection, const4askmic.BoardPageIDPrefix+strconv.Itoa(k))
}

// NewStampKey is ext/askmic/showStamps/{stampID}, the public note
// (decisions 2a, 2b).
func NewStampKey(stampID string) *record.Key {
	root := record.NewKeyWithID(const4askmic.ExtCollection, const4askmic.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4askmic.ShowStampsCollection, stampID)
}

// DemoIDTime is the time part of a demo claim's ID: the go-live time in UTC.
const DemoIDTime = "20060102T150405Z"

// DemoID is a demo claim's ID: the go-live time, yyyyMMddTHHmmssZ, then
// "-{showID}", so two demos live in the same second do not collide and IDs
// sort by time (L36).
func DemoID(liveAt time.Time, showID string) string {
	return liveAt.UTC().Format(DemoIDTime) + "-" + showID
}

// NewDemoKey is ext/askmic/demos/{demoID}, one demo's claim (L36).
func NewDemoKey(demoID string) *record.Key {
	root := record.NewKeyWithID(const4askmic.ExtCollection, const4askmic.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4askmic.DemosCollection, demoID)
}

// NewDemosRef is the collection ext/askmic/demos, for the free-pool and
// per-account counts and the slot list.
func NewDemosRef() dal.CollectionRef {
	root := record.NewKeyWithID(const4askmic.ExtCollection, const4askmic.ExtensionIDString)
	return dal.NewCollectionRef(const4askmic.DemosCollection, "", root)
}

// NewQuestionsRef is the collection …/shows/{showID}/questions, for the count
// of question records (Appendix E).
func NewQuestionsRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4askmic.QuestionsCollection, "", NewShowKey(show))
}

// NewPeopleRef is the collection …/shows/{showID}/people, for the count of
// person records (Appendix E).
func NewPeopleRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4askmic.PeopleCollection, "", NewShowKey(show))
}

func NewFollowUpKey(show ShowRef, roomID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askmic.FollowUpsCollection, roomID)
}
func NewFollowUpsRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4askmic.FollowUpsCollection, "", NewShowKey(show))
}
