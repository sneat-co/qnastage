// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

const maxFollowUpEntries = 256

var followUpID = regexp.MustCompile("^[0-9a-f]{32}$")

type FollowUpTransfer struct {
	Code           string   `json:"code"`
	StageVersion   int      `json:"stageVersion"`
	ParticipantIDs []string `json:"participantIDs"`
	RoomID         string   `json:"roomID,omitempty"`
	NewRoomName    string   `json:"newRoomName,omitempty"`
	RequestID      string   `json:"requestID"`
}

type FollowUpDestination struct {
	RoomID string `json:"roomID"`
}

func followUpHandle(show dal4amastage.ShowRef, parts ...string) string {
	input := append([]string{"follow-up", string(show.SpaceID), show.ShowID}, parts...)
	b, _ := json.Marshal(input)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}

func (r FollowUpTransfer) valid() bool {
	if !validCode(r.Code) || r.StageVersion < 0 || !roomEnterRequestIDPattern.MatchString(r.RequestID) || len(r.ParticipantIDs) < 1 || len(r.ParticipantIDs) > 6 {
		return false
	}
	if (r.RoomID == "") == (r.NewRoomName == "") {
		return false
	}
	if r.RoomID != "" && !followUpID.MatchString(r.RoomID) {
		return false
	}
	if r.NewRoomName != "" && (strings.TrimSpace(r.NewRoomName) == "" || utf8.RuneCountInString(r.NewRoomName) > 60 || strings.IndexFunc(r.NewRoomName, unicode.IsControl) >= 0) {
		return false
	}
	for i, id := range r.ParticipantIDs {
		if !followUpID.MatchString(id) || slices.Contains(r.ParticipantIDs[:i], id) {
			return false
		}
	}
	return true
}

func followUpSelected(show dal4amastage.ShowRef, st CallInTurnStage, ids []string) ([]string, CallInTurnStage, error) {
	next := cloneCallInTurnStage(st)
	var selected []string
	if len(st.OnAir) > 6 {
		return nil, next, ErrInvalidState
	}
	next.OnAir = nil
	for i, uid := range st.OnAir {
		if !callInID.MatchString(uid) || slices.Contains(st.OnAir[:i], uid) {
			return nil, next, ErrInvalidState
		}
		if slices.Contains(ids, followUpHandle(show, "participant", uid)) {
			selected = append(selected, uid)
		} else {
			next.OnAir = append(next.OnAir, uid)
		}
	}
	if len(selected) != len(ids) {
		return nil, next, ErrStale
	}
	if next.Turn != nil && slices.Contains(selected, next.Turn.UserID) {
		next.Turn = nil
	}
	if next.Prompt != nil && slices.Contains(selected, next.Prompt.UserID) {
		next.Prompt = nil
	}
	return selected, next, nil
}

func readFollowUp(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, id string) (*dbo4amastage.FollowUpRoom, record.Record, bool, error) {
	room := new(dbo4amastage.FollowUpRoom)
	rec := record.NewRecordWithData(dal4amastage.NewFollowUpKey(show, id), room)
	exists, err := get(ctx, tx, rec)
	return room, rec, exists, err
}

func (f *Facade) allowsNewFollowUpPlacement(show dal4amastage.ShowRef) bool {
	return !f.limitFollowUpPlacements || slices.Contains(f.followUpRecoveryShows, show)
}

func (f *Facade) TransferFollowUp(ctx context.Context, c Caller, r FollowUpTransfer) (FollowUpDestination, error) {
	var answer FollowUpDestination
	if err := callInCaller(c); err != nil {
		return answer, err
	}
	if !r.valid() {
		return answer, ErrBadRequest
	}
	if f.callInTurns == nil || f.followUpMedia == nil {
		return answer, ErrRoomUnavailable
	}
	show, err := f.ResolveCode(ctx, r.Code)
	if err != nil {
		return answer, err
	}
	op := followUpHandle(show, "transfer", c.UserID, r.RequestID)
	dest := r.RoomID
	if dest == "" {
		dest = op
	}
	ids := slices.Clone(r.ParticipantIDs)
	slices.Sort(ids)
	fingerprint := followUpHandle(show, "payload", fmt.Sprint(r.StageVersion), strings.Join(ids, ","), r.RoomID, r.NewRoomName)
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s, err := followUpShow(ctx, tx, show, r.Code)
		if err != nil {
			return err
		}
		if s.IsDemo() {
			return ErrInvalidState // a demo has no private follow-up rooms
		}
		a, err := f.followUpRoles(ctx, tx, show, c.UserID)
		if err != nil {
			return err
		}
		if !a.host && !a.moderator {
			return ErrForbidden
		}
		room, rec, found, err := readFollowUp(ctx, tx, show, dest)
		if err != nil {
			return err
		}
		if old, ok := room.Transfers[op]; ok {
			if old == fingerprint {
				return nil
			}
			return ErrStale
		}
		if !f.allowsNewFollowUpPlacement(show) {
			return ErrRoomUnavailable
		}
		if s.State != dbo4amastage.ShowStateLive {
			return ErrInvalidState
		}
		if r.RoomID != "" && (!found || !room.Open || !f.clock().Before(followUpDeadline(room))) {
			return ErrInvalidState
		}
		if r.RoomID == "" {
			if found {
				return ErrStale
			}
			room.OpenedAt = f.clock().UTC()
			room.Name = strings.TrimSpace(r.NewRoomName)
			room.Open = true
			room.Members = map[string]dbo4amastage.FollowUpMember{}
			room.Transfers = map[string]string{}
		}
		if room.Members == nil || room.Transfers == nil {
			return ErrInvalidState
		}
		st, err := f.callInTurns.Read(ctx, tx, show)
		if err != nil {
			return err
		}
		if st.Rev != r.StageVersion {
			return ErrStale
		}
		selected, next, err := followUpSelected(show, st, ids)
		if err != nil {
			return err
		}
		now := f.clock().UTC()
		people := make([]record.Record, 0, len(selected))
		for _, uid := range selected {
			p, pr, _, err := getPerson(ctx, tx, show, uid, now)
			if err != nil {
				return err
			}
			if p.FollowUpRoomID != "" {
				return ErrStale
			}
			p.FollowUpRoomID = dest
			p.FollowUpRevision++
			people = append(people, pr)
			room.Members[uid] = dbo4amastage.FollowUpMember{SourceBlockedSince: now}
		}
		if len(room.Members)+len(room.Transfers)+1 > maxFollowUpEntries {
			return ErrInvalidState
		}
		var roles CallInRoleWrite
		if st.Turn != nil && next.Turn == nil {
			if f.callInEntitlements == nil {
				return ErrCallInUnavailable
			}
			uid := st.Turn.UserID
			check := func(ctx context.Context, t dal.ReadwriteTransaction, ref dal4amastage.ShowRef, user string) error {
				if t != tx || ref != show || user != uid {
					return ErrForbidden
				}
				current, err := f.callInTurns.Read(ctx, t, ref)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(current, st) {
					return ErrStale
				}
				return nil
			}
			rolePlan, err := f.callInEntitlements.PrepareEnd(ctx, tx, show, uid, check)
			if err != nil {
				return err
			}
			if rolePlan.Write == nil || rolePlan.IdentityUnavailable {
				return ErrCallInUnavailable
			}
			roles = rolePlan.Write
		}
		plan, err := f.callInTurns.Prepare(ctx, tx, show, st.Rev, c.UserID, next)
		if err != nil {
			return err
		}
		if plan.Apply == nil || plan.Stage.Rev != st.Rev+1 || !slices.Equal(plan.Stage.OnAir, next.OnAir) || !reflect.DeepEqual(plan.Stage.Turn, next.Turn) || !reflect.DeepEqual(plan.Stage.Prompt, next.Prompt) {
			return ErrInvalidState
		}
		if err = plan.Apply(ctx); err != nil {
			return err
		}
		if roles != nil {
			if err = roles.Apply(ctx); err != nil {
				return err
			}
		}
		for _, person := range people {
			if err = tx.Set(ctx, person); err != nil {
				return err
			}
		}
		room.Transfers[op] = fingerprint
		return tx.Set(ctx, rec)
	})
	if err != nil {
		return answer, err
	}
	f.notifyVideoInvalidated(ctx, show)
	return FollowUpDestination{dest}, nil
}
