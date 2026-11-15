// Package dal4askstage builds the keys of AskStage's records, exactly at the
// paths of STORAGE_SHEETS.md "Where everything hangs" (backstage
// docs/askstage, revision 13 at a45ce170).
package dal4askstage

import (
	"strconv"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ShowRef names one show: the Calendarius happening it belongs to.
type ShowRef struct {
	SpaceID     coretypes.SpaceID
	HappeningID string
}

// NewHappeningKey is spaces/{space}/ext/calendarius/happenings/{happening},
// the Calendarius happening a show hangs under. AskStage never writes it.
// spaceID must have passed coretypes.ValidateSpaceID: NewSpaceKey panics.
func NewHappeningKey(spaceID coretypes.SpaceID, happeningID string) *record.Key {
	calendarius := record.NewKeyWithParentAndID(coretypes.NewSpaceKey(spaceID), const4askstage.ExtCollection, const4askstage.CalendariusExtensionID)
	return record.NewKeyWithParentAndID(calendarius, calendariusmodels.CalendariusHappeningsCollection, happeningID)
}

// NewShowKey is …/happenings/{show}/ext/askstage, the show record (Sheet B).
func NewShowKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewHappeningKey(show.SpaceID, show.HappeningID), const4askstage.ExtCollection, const4askstage.ExtensionIDString)
}

// NewQuestionKey is …/ext/askstage/questions/{questionID} (Sheet A).
func NewQuestionKey(show ShowRef, questionID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askstage.QuestionsCollection, questionID)
}

// NewPersonKey is …/ext/askstage/people/{userID} (Sheet A).
func NewPersonKey(show ShowRef, userID string) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askstage.PeopleCollection, userID)
}

// NewVoteCountKey is …/ext/askstage/voteCounts/{n} (Sheet A).
func NewVoteCountKey(show ShowRef, n int) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askstage.VoteCountsCollection, strconv.Itoa(n))
}

// NewControlsKey is …/ext/askstage/board/controls (Sheet A).
func NewControlsKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askstage.BoardCollection, const4askstage.BoardControlsID)
}

// NewOpenKey is …/ext/askstage/board/open (Sheet A).
func NewOpenKey(show ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askstage.BoardCollection, const4askstage.BoardOpenID)
}

// NewPageKey is …/ext/askstage/board/page-{k} (Sheet A).
func NewPageKey(show ShowRef, k int) *record.Key {
	return record.NewKeyWithParentAndID(NewShowKey(show), const4askstage.BoardCollection, const4askstage.BoardPageIDPrefix+strconv.Itoa(k))
}

// NewStampKey is ext/askstage/showStamps/{stampID}, the public note
// (decisions 2a, 2b).
func NewStampKey(stampID string) *record.Key {
	root := record.NewKeyWithID(const4askstage.ExtCollection, const4askstage.ExtensionIDString)
	return record.NewKeyWithParentAndID(root, const4askstage.ShowStampsCollection, stampID)
}

// NewQuestionsRef is the collection …/ext/askstage/questions, for the count
// of question records (Appendix E).
func NewQuestionsRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4askstage.QuestionsCollection, "", NewShowKey(show))
}

// NewPeopleRef is the collection …/ext/askstage/people, for the count of
// person records (Appendix E).
func NewPeopleRef(show ShowRef) dal.CollectionRef {
	return dal.NewCollectionRef(const4askstage.PeopleCollection, "", NewShowKey(show))
}
