package dal4qnastage

import "testing"

func TestKeys(t *testing.T) {
	show := ShowRef{SpaceID: "space1", ShowID: "sh_k3v9"}
	const base = "spaces/space1/ext/qnastage/shows/sh_k3v9"
	const roomID = "aabbccddeeff00112233445566778899"
	followUps := NewFollowUpsRef(show)
	askQuestions := NewAskQuestionsRef(show.SpaceID)
	for _, tc := range []struct {
		name string
		got  string
		want string
	}{
		{"space record", NewSpaceRecordKey(show.SpaceID).String(), "spaces/space1/ext/qnastage"},
		{"show", NewShowKey(show).String(), base},
		{"purchase document", NewPurchaseKey(show.SpaceID, "in_123").String(), "spaces/space1/ext/qnastage/purchases/in_123"},
		{"purchase collection", NewPurchasesRef(show.SpaceID).Parent().String() + "/" + NewPurchasesRef(show.SpaceID).Name(), "spaces/space1/ext/qnastage/purchases"},
		{"free-show grant", NewFreeShowGrantKey(show.SpaceID, "FREECODE22").String(), "spaces/space1/ext/qnastage/freeShowGrants/FREECODE22"},
		{"free-show grants", NewFreeShowGrantsRef(show.SpaceID).Parent().String() + "/" + NewFreeShowGrantsRef(show.SpaceID).Name(), "spaces/space1/ext/qnastage/freeShowGrants"},
		{"shows", NewShowsRef(show.SpaceID).Parent().String() + "/" + NewShowsRef(show.SpaceID).Name(), "spaces/space1/ext/qnastage/shows"},
		{"follow-up room", NewFollowUpKey(show, roomID).String(), base + "/followUps/" + roomID},
		{"follow-up collection", followUps.Parent().String() + "/" + followUps.Name(), base + "/followUps"},
		{"question", NewQuestionKey(show, "q_1").String(), base + "/questions/q_1"},
		{"Ask question", NewAskQuestionKey(show.SpaceID, "q_1").String(), "spaces/space1/ext/qnastage/askQuestions/q_1"},
		{"Ask questions", askQuestions.Parent().String() + "/" + askQuestions.Name(), "spaces/space1/ext/qnastage/askQuestions"},
		{"person", NewPersonKey(show, "u1").String(), base + "/people/u1"},
		{"tally", NewVoteCountKey(show, 7).String(), base + "/voteCounts/7"},
		{"controls", NewControlsKey(show).String(), base + "/board/controls"},
		{"open", NewOpenKey(show).String(), base + "/board/open"},
		{"page", NewPageKey(show, 3).String(), base + "/board/page-3"},
		{"stamp", NewStampKey("st_x").String(), "ext/qnastage/showStamps/st_x"},
		{"questions", NewQuestionsRef(show).Parent().String() + "/" + NewQuestionsRef(show).Name(), base + "/questions"},
		{"people", NewPeopleRef(show).Parent().String() + "/" + NewPeopleRef(show).Name(), base + "/people"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s key = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestPrivatePackOfferKey(t *testing.T) {
	if got := NewPrivatePackOfferKey("buyer", "offer").String(); got != "users/buyer/ext/qnastage/privatePackOffers/offer" {
		t.Fatalf("offer key = %q", got)
	}
}

func TestFoundingKeysAndRefs(t *testing.T) {
	dirRef := NewFoundingDirectoryRef()
	ordersRef := NewFoundingOrdersRef("sp1")
	for _, tc := range []struct {
		name string
		got  string
		want string
	}{
		{"userExt", NewUserExtKey("u1").String(), "users/u1/ext/qnastage"},
		{"foundingConfig", NewFoundingConfigKey("founding-v1").String(), "ext/qnastage/foundingConfig/founding-v1"},
		{"foundingTierID", FoundingTierKeyID("founding-v1", "champion"), "founding-v1_champion"},
		{"foundingTier", NewFoundingTierKey("founding-v1", "champion").String(), "ext/qnastage/foundingTiers/founding-v1_champion"},
		{"foundingDirectory", NewFoundingDirectoryKey("fm_123").String(), "ext/qnastage/foundingDirectory/fm_123"},
		{"foundingDirectoryRef", dirRef.Parent().String() + "/" + dirRef.Name(), "ext/qnastage/foundingDirectory"},
		{"foundingOrder", NewFoundingOrderKey("sp1", "fo_1").String(), "spaces/sp1/ext/qnastage/foundingOrders/fo_1"},
		{"foundingOrdersRef", ordersRef.Parent().String() + "/" + ordersRef.Name(), "spaces/sp1/ext/qnastage/foundingOrders"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}
