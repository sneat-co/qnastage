package facade4askmic

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"

	"github.com/sneat-co/askmic/backend/dal4askmic"
	"github.com/sneat-co/askmic/backend/dbo4askmic"
)

// SetStreamWatchByCodeRequest sets the show's public watch links (stream.watch).
type SetStreamWatchByCodeRequest struct {
	Code      string
	RequestID string
	// Watch is the whole list; the server sets every entry's source.
	Watch []dbo4askmic.StreamWatch
}

// SetStreamWatchByCode replaces stream.watch of the show a code names (host
// or organiser only) and answers the stored list. An empty list clears it. A
// cancelled or non-video show refuses (ErrInvalidState); a bad list is ErrBadRequest.
func (f *Facade) SetStreamWatchByCode(ctx context.Context, caller Caller, req SetStreamWatchByCodeRequest) ([]dbo4askmic.StreamWatch, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	if req.RequestID == "" || len(req.RequestID) > MaxRequestIDBytes {
		return nil, fmt.Errorf("%w: requestID is 1 to %d bytes", ErrBadRequest, MaxRequestIDBytes)
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	call, err := f.newStaffCall(ctx, show, caller, levelHost)
	if err != nil {
		return nil, err
	}
	watch := make([]dbo4askmic.StreamWatch, len(req.Watch))
	for i, w := range req.Watch {
		w.Source = dbo4askmic.WatchSourceHost
		watch[i] = w
	}
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := call.recheck(); err != nil {
			return err
		}
		// One a second per person, as for the other host commands; the same
		// request again (a retry) is the same action.
		if err := call.admit(actionToken(show, "watch", req.RequestID)); err != nil {
			return err
		}
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		// Watch links are a video show's (Studio shows the form only there);
		// a cancelled show has nothing to watch.
		if s.State == dbo4askmic.ShowStateCancelled || s.LevelKind() != dbo4askmic.LevelVideo {
			return ErrInvalidState
		}
		var intervals []dbo4askmic.StreamInterval
		if s.Stream != nil {
			intervals = s.Stream.Intervals
		}
		if err := dbo4askmic.ValidateStreamWatch(watch, intervals); err != nil {
			return fmt.Errorf("%w: %w", ErrBadRequest, err)
		}
		var v any
		if len(watch) > 0 {
			v = watch
		}
		return write(ctx, tx, dal4askmic.NewShowKey(show), set(v, dbo4askmic.FieldStream, dbo4askmic.FieldWatch))
	})
	if err != nil {
		return nil, err
	}
	return watch, nil
}
