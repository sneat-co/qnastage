package dbo4askstage

// ShowVisibilityPublic is the host's opt-in visibility (AP-6d, founder-approved
// 2026-11-19): a public show may be indexed by search engines, found through
// its channel link (/youtube/@handle) and has public question pages (AP-7).
// Unlisted, the default, stays noindex and is never listed.
const ShowVisibilityPublic = "public"

// ValidVisibility reports a stored visibility value: unlisted or public.
func ValidVisibility(v string) bool {
	return v == ShowVisibilityUnlisted || v == ShowVisibilityPublic
}

// IsPublic reports a show whose host opted in to public visibility.
func (s *ShowDbo) IsPublic() bool {
	return s.Settings.Visibility == ShowVisibilityPublic
}
