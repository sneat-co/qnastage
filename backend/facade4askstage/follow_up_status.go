package facade4askstage

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

type FollowUpParticipant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type FollowUpRoomSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	InvitedCount int    `json:"invitedCount"`
}
type FollowUpInvitation struct {
	EntryRequestID string `json:"entryRequestID,omitempty"`
	RoomID         string `json:"roomID"`
	Name           string `json:"name"`
}
type FollowUpStatus struct {
	PlacementVersion int                   `json:"placementVersion"`
	LeavingRoomID    string                `json:"leavingRoomID,omitempty"`
	CanTransfer      bool                  `json:"canTransfer"`
	CanEditThanks    bool                  `json:"canEditThanks"`
	CanFollowUp      bool                  `json:"canFollowUp"`
	StageVersion     int                   `json:"stageVersion"`
	OnAir            []FollowUpParticipant `json:"onAir"`
	OwnOnAir         *bool                 `json:"ownOnAir,omitempty"`
	Rooms            []FollowUpRoomSummary `json:"rooms"`
	Invitation       *FollowUpInvitation   `json:"invitation,omitempty"`
	ThankYouMessage  string                `json:"thankYouMessage"`
}

func (f *Facade) FollowUpStatusByCode(ctx context.Context, c Caller, code string) (*FollowUpStatus, error) {
	if err := callInCaller(c); err != nil {
		return nil, err
	}
	if !validCode(code) {
		return nil, ErrBadRequest
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	var status FollowUpStatus
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		s, err := followUpShow(ctx, tx, show, code)
		if err != nil {
			return err
		}
		a, err := f.followUpRoles(ctx, tx, show, c.UserID)
		if err != nil {
			return err
		}
		status = FollowUpStatus{OnAir: []FollowUpParticipant{}, Rooms: []FollowUpRoomSummary{}, ThankYouMessage: thankYouMessage(s.Settings)}
		status.CanEditThanks = a.host && (s.State == dbo4askstage.ShowStateLive || s.State == dbo4askstage.ShowStateScheduled || s.State == dbo4askstage.ShowStatePlanning)
		status.CanTransfer = (a.host || a.moderator) && s.State == dbo4askstage.ShowStateLive && f.followUpMedia != nil && f.callInTurns != nil
		status.CanFollowUp = a.followUpper && f.followUpMedia != nil
		p, _, _, err := getPerson(ctx, tx, show, c.UserID, time.Time{})
		if err != nil {
			return err
		}
		status.PlacementVersion = p.FollowUpRevision
		if p.FollowUpRoomID != "" {
			if !followUpID.MatchString(p.FollowUpRoomID) {
				return ErrInvalidState
			}
			room, _, ok, err := readFollowUp(ctx, tx, show, p.FollowUpRoomID)
			if err != nil {
				return err
			}
			member, invited := room.Members[c.UserID]
			if !ok || !invited {
				return ErrInvalidState
			}
			if !member.PrivateBlockedSince.IsZero() || !room.Open || !f.clock().Before(followUpDeadline(room)) || member.Staff && !a.followUpper {
				status.LeavingRoomID = p.FollowUpRoomID
			} else {
				status.Invitation = &FollowUpInvitation{RoomID: p.FollowUpRoomID, Name: room.Name}
				if member.Staff {
					status.Invitation.EntryRequestID = member.EntryRequest
				}
			}
		}
		if s.State == dbo4askstage.ShowStateEnded || s.State == dbo4askstage.ShowStateCancelled {
			off := false
			status.OwnOnAir = &off
		}
		if f.callInTurns != nil && s.State == dbo4askstage.ShowStateLive {
			st, err := f.callInTurns.Read(ctx, tx, show)
			if err != nil {
				return err
			}
			on := slices.Contains(st.OnAir, c.UserID)
			status.OwnOnAir = &on
			if status.CanTransfer {
				status.StageVersion = st.Rev
				for i, uid := range st.OnAir {
					if len(st.OnAir) > 6 || !callInID.MatchString(uid) || slices.Contains(st.OnAir[:i], uid) {
						return ErrInvalidState
					}
					person, _, _, err := getPerson(ctx, tx, show, uid, time.Time{})
					if err != nil {
						return err
					}
					name := person.DisplayName
					if name == "" {
						name = fmt.Sprintf("On-air participant %d", i+1)
					}
					status.OnAir = append(status.OnAir, FollowUpParticipant{followUpHandle(show, "participant", uid), name})
				}
			}
		}
		if status.CanTransfer || status.CanFollowUp {
			q := dal.NewQueryBuilder(dal.From(dal4askstage.NewFollowUpsRef(show))).WhereField("open", dal.Equal, true).SelectIntoRecord(func() record.Record {
				return record.NewRecordWithIncompleteKey(const4askstage.FollowUpsCollection, reflect.String, new(dbo4askstage.FollowUpRoom))
			})
			rooms, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
			if err != nil {
				return err
			}
			for _, rec := range rooms {
				r := rec.Data().(*dbo4askstage.FollowUpRoom)
				if !f.clock().Before(followUpDeadline(r)) {
					continue
				}
				count := 0
				for _, m := range r.Members {
					if !m.Staff && m.PrivateBlockedSince.IsZero() {
						count++
					}
				}
				status.Rooms = append(status.Rooms, FollowUpRoomSummary{fmt.Sprint(rec.Key().ID), r.Name, count})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &status, nil
}
