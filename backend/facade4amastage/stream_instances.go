// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"regexp"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// The Studio destination status line (studio-show-design A15, AP-3) is drawn
// by the host's own call client from the provider's live-streaming events
// (started, updated connected/interrupted, warning, stopped), each naming its
// stream instance. AMAStage tells the client which instance is the
// landscape stream and which the vertical one; nothing is stored, and no
// webhook is involved.

// StreamInstanceIDs names a show's stream instances (the provider's IDs).
type StreamInstanceIDs struct {
	Landscape string `json:"landscape"`
	Portrait  string `json:"portrait,omitempty"`
}

// StreamInstances answers a show's stream instance IDs (the host: Meetingus,
// whose IDs are deterministic per room and orientation).
type StreamInstances interface {
	StreamInstanceIDs(ctx context.Context, show dal4amastage.ShowRef) (StreamInstanceIDs, error)
}

var streamInstanceID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// streamInstanceIDs reads the port for a live streaming show, best effort:
// a failed read or an ID that is not a UUID leaves the line out; the
// portrait ID only while the show asked for vertical.
func (f *Facade) streamInstanceIDs(ctx context.Context, show dal4amastage.ShowRef, s *dbo4amastage.ShowDbo) *StreamInstanceIDs {
	if f.streamInstances == nil {
		return nil
	}
	ids, err := f.streamInstances.StreamInstanceIDs(ctx, show)
	if err != nil || !streamInstanceID.MatchString(ids.Landscape) {
		return nil
	}
	if s.Stream == nil || !s.Stream.Vertical || !streamInstanceID.MatchString(ids.Portrait) {
		ids.Portrait = ""
	}
	return &ids
}
