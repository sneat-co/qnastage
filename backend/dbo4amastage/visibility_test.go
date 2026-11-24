package dbo4amastage

import "testing"

func TestVisibility(t *testing.T) {
	if !ValidVisibility("unlisted") || !ValidVisibility("public") || ValidVisibility("") || ValidVisibility("private") || ValidVisibility("Public") {
		t.Fatal("ValidVisibility")
	}
	s := &ShowDbo{}
	if s.IsPublic() {
		t.Fatal("empty visibility is not public")
	}
	s.Settings.Visibility = ShowVisibilityPublic
	if !s.IsPublic() {
		t.Fatal("public")
	}
}
