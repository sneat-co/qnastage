package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

// Entering a show's video room by its public code (backstage
// docs/qnastage/VIDEO_ROOM_BUILD_PLAN.md, slice 10). The browser sends the
// code only; the code is resolved here and the room is asked in process
// through the RoomGate port, which the host implements over Meetingus (its
// QnAStage binding is in-process only, so the generic room endpoints never
// serve it). No answer carries a Space or show ID (show-length C11).

// Room pass outcomes, as Meetingus names them.
const (
	RoomAdmitted = "admitted"
	RoomRefused  = "refused"
	RoomPending  = "pending"
)

const (
	// MaxRoomReasonBytes bounds a refusal reason from the room.
	MaxRoomReasonBytes = 64
	// MaxRoomRetryAfter bounds how long a pending pass asks the client to wait.
	MaxRoomRetryAfter = time.Minute
)

var (
	// ErrRoomUnavailable: no room is wired, or the room answered a pass that
	// is not valid (fail closed).
	ErrRoomUnavailable = errors.New("qnastage: the video room is not available")
	// ErrInvalidRoomPass: a RoomPass that is not one of the three shapes.
	ErrInvalidRoomPass = errors.New("qnastage: invalid room pass")
)

// RoomToken is the room entry token. It is revealed only into the HTTP
// answer; %v and logs see it redacted.
type RoomToken string

func (RoomToken) String() string   { return "[redacted room token]" }
func (RoomToken) GoString() string { return "[redacted room token]" }

// Reveal returns the token, for the HTTP answer only.
func (t RoomToken) Reveal() string { return string(t) }

// RoomPass is the room's answer to an entry: admitted (a token, the room URL
// and the token's expiry), refused (a reason) or pending (try again after
// RetryAfter).
type RoomPass struct {
	Outcome    string
	Reason     string
	Token      RoomToken
	RoomURL    string
	ExpiresAt  time.Time
	RetryAfter time.Duration
}

// Validate accepts exactly one of the three shapes.
func (p RoomPass) Validate() error {
	ok := false
	switch p.Outcome {
	case RoomAdmitted:
		ok = p.Token != "" && p.RoomURL != "" && !p.ExpiresAt.IsZero() && p.Reason == "" && p.RetryAfter == 0
	case RoomRefused:
		ok = p.Reason != "" && len(p.Reason) <= MaxRoomReasonBytes && p.Token == "" && p.RoomURL == "" &&
			p.ExpiresAt.IsZero() && p.RetryAfter == 0
	case RoomPending:
		ok = p.RetryAfter >= 0 && p.RetryAfter <= MaxRoomRetryAfter && p.Token == "" && p.RoomURL == "" &&
			p.Reason == "" && p.ExpiresAt.IsZero()
	}
	if !ok {
		return ErrInvalidRoomPass
	}
	return nil
}

// RoomGate enters userID into the show's room, in process, with the
// client's request ID (the room's idempotency key). The host implements it.
type RoomGate interface {
	EnterRoom(ctx context.Context, show dal4qnastage.ShowRef, userID, requestID string) (RoomPass, error)
}

// RoomEnterByCodeRequest is a room entry by the show's public code.
type RoomEnterByCodeRequest struct {
	Code string
	// RequestID uses Meetingus's 16–64 ASCII URL-safe characters.
	RequestID string
}

var roomEnterRequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// EnterRoomByCode checks sign-in and the request ID, resolves the code (a
// planning show is unknown) and asks the room. Who may enter is the room's
// question to RoomEntry (the roles rule), not this step's.
func (f *Facade) EnterRoomByCode(ctx context.Context, caller Caller, req RoomEnterByCodeRequest) (*RoomPass, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	if !roomEnterRequestIDPattern.MatchString(req.RequestID) {
		return nil, fmt.Errorf("%w: requestID must contain 16 to 64 ASCII letters, digits, underscores or hyphens", ErrBadRequest)
	}
	if f.room == nil {
		return nil, ErrRoomUnavailable
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	// A demo's first opening writes its claim, or refuses (L39).
	if err := f.openDemoRoom(ctx, caller, show); err != nil {
		return nil, err
	}
	if !f.videoSpace(show.SpaceID) {
		return nil, ErrVideoNotAvailable // kill switch: Meetingus is not asked
	}
	pass, err := f.room.EnterRoom(ctx, show, caller.UserID, req.RequestID)
	if err != nil {
		return nil, err
	}
	if pass.Validate() != nil {
		return nil, ErrRoomUnavailable
	}
	return &pass, nil
}
