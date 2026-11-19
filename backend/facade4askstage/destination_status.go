// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"regexp"
	"slices"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
)

// The Studio destination status line (studio-show-design A15, AP-3): per
// stream destination (landscape, vertical), started, warning or error, from
// the provider's live-streaming events. Meetingus keeps the events; the host
// binds DestinationStatuses to them and AskStage relays the answer on the
// host board. AskStage stores nothing.

// Destination states.
const (
	DestinationStarted = "started"
	DestinationWarning = "warning"
	DestinationError   = "error"
)

// DestinationStatus is one destination's latest state. Code is a short fixed
// code (never provider text: it may echo a stream key).
type DestinationStatus struct {
	Orientation string `json:"orientation"`
	// Index tells two landscape destinations (simulcast) apart: 0, 1.
	Index int       `json:"index,omitempty"`
	State string    `json:"state"`
	Code  string    `json:"code,omitempty"`
	At    time.Time `json:"at,omitzero"`
}

// DestinationStatuses answers a live show's destination states (the host:
// Meetingus's live-streaming events of the show's room).
type DestinationStatuses interface {
	DestinationStatuses(ctx context.Context, show dal4askstage.ShowRef) ([]DestinationStatus, error)
}

var destinationCode = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// destinationStatuses reads the port, best effort: a failed read leaves the
// line out rather than failing the board; an entry that is not one of the
// known shapes is dropped, and an unknown code is cleared.
func (f *Facade) destinationStatuses(ctx context.Context, show dal4askstage.ShowRef) []DestinationStatus {
	if f.destinations == nil {
		return nil
	}
	list, err := f.destinations.DestinationStatuses(ctx, show)
	if err != nil {
		return nil
	}
	var out []DestinationStatus
	for _, d := range list {
		if !slices.Contains([]string{OrientationLandscape, OrientationPortrait}, d.Orientation) ||
			!slices.Contains([]string{DestinationStarted, DestinationWarning, DestinationError}, d.State) || d.Index < 0 || d.Index > 1 {
			continue
		}
		if !destinationCode.MatchString(d.Code) {
			d.Code = ""
		}
		out = append(out, d)
	}
	return out
}
