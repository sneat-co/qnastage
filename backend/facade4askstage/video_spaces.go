package facade4askstage

import (
	"slices"

	"github.com/sneat-co/sneat-go-core/coretypes"
)

// VideoSpacePolicy is the live-video kill switch (founder, 2026-11-20:
// "Everyone now"): which Spaces may run live video at all. It only ever
// refuses; it never opens a path the other rules keep closed (paid video
// still needs its funding, a free demo its pool and account caps).
//
//   - Options.VideoSpaces nil: no kill switch, every Space as before.
//   - All: video in every Space.
//   - IDs: video only in these Spaces.
//   - neither All nor IDs (an empty list): video in no Space (fail closed).
//
// The host maps its setting "*" to All, a list to IDs, and an empty or
// unset setting to not mounting live video at all.
type VideoSpacePolicy struct {
	All bool
	IDs []coretypes.SpaceID
}

// clone copies the policy so a caller's later change to IDs does not leak in.
func (p *VideoSpacePolicy) clone() *VideoSpacePolicy {
	if p == nil {
		return nil
	}
	return &VideoSpacePolicy{All: p.All, IDs: slices.Clone(p.IDs)}
}

// videoSpace reports whether the kill switch lets space run live video.
// Every video-level step asks it: publish, the purchase gate (go-live,
// stream dispatch and sync), the demo room's opening, room entry and the
// follow-up room's entry.
func (f *Facade) videoSpace(space coretypes.SpaceID) bool {
	p := f.videoSpaces
	return p == nil || p.All || slices.Contains(p.IDs, space)
}
