// Copyright (c) 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"slices"
	"time"
)

// speakerRoomEntry is the dedicated non-member path. Every authority/contact,
// product and stage/consent read uses the room's supplied transaction. It does
// not create a contact, role, membership, room or credential.
func (f *Facade) speakerRoomEntry(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, uid string, s *dbo4qnastage.ShowDbo) (RoomEntryDecision, error) {
	deny := refuse(RoomRefusedNotFound)
	if f.turnsReady() != nil || f.callInReady() != nil {
		return deny, nil
	}
	a, err := f.callInEntitlements.Read(ctx, tx, show, uid)
	if noCallerRole(err) {
		return deny, nil // no role on the show: refused, not a failure
	}
	if err != nil {
		return RoomEntryDecision{}, err
	}
	if a.ContactID == "" || !slices.Contains(a.Roles, ParticipantRoleSpeaker) {
		return deny, nil
	}
	if s.State == dbo4qnastage.ShowStateCancelled {
		return refuse(RoomRefusedCancelled), nil
	}
	if s.State == dbo4qnastage.ShowStateEnded {
		return refuse(RoomRefusedEnded), nil
	}
	if s.State != dbo4qnastage.ShowStateLive {
		return deny, nil
	}
	controls, _, err := getControls(ctx, tx, show)
	if err != nil {
		return RoomEntryDecision{}, err
	}
	if controls.Ended() {
		return refuse(RoomRefusedEnded), nil
	}
	st, err := f.callInTurns.Read(ctx, tx, show)
	if err != nil {
		return RoomEntryDecision{}, err
	}
	now := f.clock()
	if st.Turn == nil || st.Turn.UserID != uid || !now.Before(st.Turn.EndsAt) || !slices.Contains(st.OnAir, uid) {
		return deny, nil
	}
	p, _, _, err := getPerson(ctx, tx, show, uid, time.Time{})
	if err != nil {
		return RoomEntryDecision{}, err
	}
	if p.CallIn == nil || !validQuestionID(p.CallIn.QuestionID) || !acceptedTurnMatches(p.CallIn, st.Turn, p.CallIn.QuestionID, uid) {
		return deny, nil
	}
	q := new(dbo4qnastage.QuestionDbo)
	exists, err := get(ctx, tx, record.NewRecordWithData(dal4qnastage.NewQuestionKey(show, p.CallIn.QuestionID), q))
	if err != nil {
		return RoomEntryDecision{}, err
	}
	if !exists || q.Author.UserID != uid || callInStatus(p.CallIn.QuestionID, q, p) == nil || q.CallIn.Outcome != nil {
		return deny, nil
	}
	active, err := callInQuestionActive(ctx, tx, show, q, p.CallIn.QuestionID)
	if err != nil {
		return RoomEntryDecision{}, err
	}
	if !active {
		return deny, nil
	}
	consent, err := f.callInConsents.Read(ctx, tx, show, uid)
	if err != nil {
		return RoomEntryDecision{}, err
	}
	if consent.Removed || consent.Revoked || !consent.Yes || consent.Wording != f.callInWording {
		return deny, nil
	}
	until := now.Add(RoomEntryTTL)
	if st.Turn.EndsAt.Before(until) {
		until = st.Turn.EndsAt
	}
	return RoomEntryDecision{Allowed: true, Kind: RoomKindSpeaker, ContactID: a.ContactID, ValidUntil: until, MaxDevices: RoomMaxDevices}, nil
}
