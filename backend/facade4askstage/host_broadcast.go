// Copyright (c) 2026 Sneat.co.
package facade4askstage

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

var ErrHostBroadcastNotReady = errors.New("host broadcast is not ready")
var ErrHostBroadcastStale = errors.New("host broadcast precondition changed")

type HostBroadcastGate struct {
	Epoch     int
	ContactID string
}

// HostBroadcastRoom reads owning native gate proof and prepares ONE combined
// consent/stage write. Neither method may write before the returned Apply.
// Gate maps native denial to ErrForbidden, closed/missing to
// ErrHostBroadcastNotReady, and preserves other errors as unavailable.
type HostBroadcastRoom interface {
	Gate(context.Context, dal.ReadTransaction, dal4askstage.ShowRef, string) (HostBroadcastGate, error)
	Prepare(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string, string, int, CallInTurnStage) (CallInStageWrite, error)
}

type HostBroadcastStatus struct {
	Consent  string `json:"consent"`
	Selected bool   `json:"selected"`
	Wording  string `json:"wording"`
	Token    string `json:"token"`
}
type HostBroadcastEnterRequest struct {
	Code        string `json:"code"`
	Wording     string `json:"wording"`
	Token       string `json:"token"`
	Affirmative bool   `json:"affirmative"`
}

func (r HostBroadcastEnterRequest) Validate() error {
	if !validCode(r.Code) || !callInID.MatchString(r.Wording) || !r.Affirmative || len(r.Token) != 68 || !strings.HasPrefix(r.Token, "hb1-") {
		return ErrBadRequest
	}
	if _, err := hex.DecodeString(r.Token[4:]); err != nil {
		return ErrBadRequest
	}
	return nil
}

type HostBroadcastEnterAnswer struct {
	Consent  string `json:"consent"`
	Selected bool   `json:"selected"`
}
type hostBroadcastSnapshot struct {
	show    dal4askstage.ShowRef
	gate    HostBroadcastGate
	stage   CallInTurnStage
	consent BroadcastConsentSnapshot
}

func (f *Facade) hostBroadcastReady(c Caller, code string) error {
	if err := callInCaller(c); err != nil {
		return err
	}
	if !validCode(code) {
		return ErrBadRequest
	}
	// Refuse legacy RoomEntry fallbacks that read authority outside this tx.
	if f.hostBroadcastRoom == nil || f.roomMemberAccess == nil || f.roomStaffAccess == nil || f.callInTurns == nil || f.broadcastWithdrawal == nil {
		return ErrRoomUnavailable
	}
	// A host decision may never be issued under the caller-only notice.
	if f.callInConsents == nil || !callInID.MatchString(f.hostBroadcastWording) || f.hostBroadcastWording == CallerBroadcastNoticeID {
		return ErrCallInUnavailable
	}
	return nil
}
func (f *Facade) readHostBroadcast(ctx context.Context, tx dal.ReadTransaction, c Caller, code string) (hostBroadcastSnapshot, error) {
	var v hostBroadcastSnapshot
	var err error
	s := new(dbo4askstage.ShowDbo)
	v.show, err = resolveBroadcastShow(ctx, tx, code, s)
	if err != nil {
		var refusal staffGrantRefusal
		if errors.As(err, &refusal) {
			return v, refusal.cause
		}
		return v, err
	}
	if s.State == dbo4askstage.ShowStatePlanning {
		return v, ErrShowNotFound
	}
	if s.LevelKind() != dbo4askstage.LevelVideo || (s.State != dbo4askstage.ShowStateScheduled && s.State != dbo4askstage.ShowStateLive) {
		return v, ErrInvalidState
	}
	authority, err := f.RoomEntry(ctx, tx, v.show, c.UserID)
	if err != nil {
		return v, err
	}
	if !authority.Allowed || authority.Kind != RoomKindHost || authority.ContactID == "" {
		return v, ErrForbidden
	}
	v.gate, err = f.hostBroadcastRoom.Gate(ctx, tx, v.show, c.UserID)
	if err != nil {
		return v, err
	}
	if v.gate.Epoch < 1 || v.gate.ContactID == "" {
		return v, ErrRoomUnavailable
	}
	if v.gate.ContactID != authority.ContactID {
		return v, ErrForbidden
	}
	safety, err := f.callInConsents.Read(ctx, tx, v.show, c.UserID)
	if err != nil {
		return v, err
	}
	if safety.Removed || safety.Revoked {
		return v, ErrForbidden
	}
	v.consent, err = f.broadcastWithdrawal.ReadOwnConsent(ctx, tx, v.show, c.UserID)
	if err != nil {
		return v, err
	}
	if !v.consent.valid() {
		return v, ErrRoomUnavailable
	}
	v.stage, err = f.callInTurns.Read(ctx, tx, v.show)
	if err != nil {
		return v, err
	}
	if v.stage.Rev < 0 || len(v.stage.OnAir) > 6 {
		return v, ErrRoomUnavailable
	}
	for i, uid := range v.stage.OnAir {
		if !callInID.MatchString(uid) || slices.Contains(v.stage.OnAir[:i], uid) {
			return v, ErrRoomUnavailable
		}
	}
	if v.stage.Turn != nil && v.stage.Turn.UserID == c.UserID || v.stage.Prompt != nil && v.stage.Prompt.UserID == c.UserID {
		return v, ErrInvalidState
	}
	if len(v.stage.OnAir) == 6 && !slices.Contains(v.stage.OnAir, c.UserID) {
		return v, ErrHostBroadcastNotReady
	}
	return v, nil
}

// This is an evidence precondition, NOT an authorization credential or a
// monotonic consent generation. Absent withdrawal stores nothing; bounded logs
// and timestamps cannot detect every historical ABA. Never auto-retry an HTTP
// affirmative action after an unknown commit: GET and ask for a fresh action.
func hostBroadcastToken(uid, code, wording string, v hostBroadcastSnapshot) string {
	var b strings.Builder
	add := func(s string) { b.WriteString(strconv.Itoa(len(s))); b.WriteByte(':'); b.WriteString(s) }
	add("askstage/host-broadcast/v1")
	add(uid)
	add(string(v.show.SpaceID))
	add(v.show.ShowID)
	add(code)
	add(wording)
	add(strconv.Itoa(v.gate.Epoch))
	add(v.gate.ContactID)
	add(strconv.Itoa(v.stage.Rev))
	add(strconv.FormatBool(v.consent.Present))
	add(v.consent.Answer)
	add(v.consent.At.Round(0).UTC().Format(time.RFC3339Nano))
	add(v.consent.Wording)
	add(strconv.Itoa(len(v.consent.Log)))
	for _, e := range v.consent.Log {
		add(e.Purpose)
		add(e.Answer)
		add(e.At.Round(0).UTC().Format(time.RFC3339Nano))
		add(e.Wording)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return "hb1-" + hex.EncodeToString(sum[:])
}
func (f *Facade) HostBroadcastStatusByCode(ctx context.Context, c Caller, code string) (*HostBroadcastStatus, error) {
	if err := f.hostBroadcastReady(c, code); err != nil {
		return nil, err
	}
	var out *HostBroadcastStatus
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		out = nil
		v, err := f.readHostBroadcast(ctx, tx, c, code)
		if err != nil {
			return err
		}
		consent := "absent"
		if v.consent.Present {
			consent = v.consent.Answer
		}
		out = &HostBroadcastStatus{Consent: consent, Selected: slices.Contains(v.stage.OnAir, c.UserID), Wording: f.hostBroadcastWording, Token: hostBroadcastToken(c.UserID, code, f.hostBroadcastWording, v)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
func (f *Facade) HostBroadcastEnterByCode(ctx context.Context, c Caller, r HostBroadcastEnterRequest) (*HostBroadcastEnterAnswer, error) {
	if err := f.hostBroadcastReady(c, r.Code); err != nil {
		return nil, err
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if r.Wording != f.hostBroadcastWording {
		return nil, ErrBadRequest
	}
	var show dal4askstage.ShowRef
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		show = dal4askstage.ShowRef{}
		v, err := f.readHostBroadcast(ctx, tx, c, r.Code)
		if err != nil {
			return err
		}
		expected := hostBroadcastToken(c.UserID, r.Code, f.hostBroadcastWording, v)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(r.Token)) != 1 {
			return ErrHostBroadcastStale
		}
		next := cloneCallInTurnStage(v.stage)
		if !slices.Contains(next.OnAir, c.UserID) {
			next.OnAir = append(next.OnAir, c.UserID)
		}
		plan, err := f.hostBroadcastRoom.Prepare(ctx, tx, v.show, c.UserID, r.Wording, v.stage.Rev, next)
		if err != nil {
			return err
		}
		if plan.Apply == nil {
			return ErrRoomUnavailable
		}
		if err = plan.Apply(ctx); err != nil {
			return err
		}
		show = v.show
		return nil
	})
	if err != nil {
		return nil, err
	}
	f.notifyVideoInvalidated(ctx, show)
	return &HostBroadcastEnterAnswer{Consent: "yes", Selected: true}, nil
}
