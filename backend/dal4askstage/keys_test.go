package dal4askstage

import "testing"

func TestKeys(t *testing.T) {
	show := ShowRef{SpaceID: "space1", HappeningID: "hp8Fz"}
	const base = "spaces/space1/ext/calendarius/happenings/hp8Fz/ext/askstage"
	for _, tc := range []struct {
		name string
		got  string
		want string
	}{
		{"happening", NewHappeningKey(show.SpaceID, show.HappeningID).String(), "spaces/space1/ext/calendarius/happenings/hp8Fz"},
		{"show", NewShowKey(show).String(), base},
		{"question", NewQuestionKey(show, "q_1").String(), base + "/questions/q_1"},
		{"person", NewPersonKey(show, "u1").String(), base + "/people/u1"},
		{"tally", NewVoteCountKey(show, 7).String(), base + "/voteCounts/7"},
		{"controls", NewControlsKey(show).String(), base + "/board/controls"},
		{"open", NewOpenKey(show).String(), base + "/board/open"},
		{"page", NewPageKey(show, 3).String(), base + "/board/page-3"},
		{"stamp", NewStampKey("st_x").String(), "ext/askstage/showStamps/st_x"},
		{"questions", NewQuestionsRef(show).Parent().String() + "/" + NewQuestionsRef(show).Name(), base + "/questions"},
		{"people", NewPeopleRef(show).Parent().String() + "/" + NewPeopleRef(show).Name(), base + "/people"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s key = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}
