// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"testing"
)

type memberReadFunc func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error)

func (fn memberReadFunc) ReadRoomMemberAccess(c context.Context, tx dal.ReadSession, s dal4askstage.ShowRef, u string) (RoomMemberAccess, error) {
	return fn(c, tx, s, u)
}

type forbiddenLegacyMember struct{}

func (forbiddenLegacyMember) SpaceRoles(context.Context, string, coretypes.SpaceID) ([]string, error) {
	panic("legacy roles called")
}
func (forbiddenLegacyMember) ParticipantRoles(context.Context, coretypes.SpaceID, string, string) ([]string, error) {
	panic("legacy event roles called")
}
func (forbiddenLegacyMember) MemberContactID(context.Context, coretypes.SpaceID, string) (string, error) {
	panic("legacy contact called")
}
func prohibitLegacyMember(f *Facade) {
	f.spaceRoles = forbiddenLegacyMember{}
	f.roles = forbiddenLegacyMember{}
	f.contacts = forbiddenLegacyMember{}
}
func TestMemberRoomAccessPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name string
		a    RoomMemberAccess
		kind string
	}{
		{"host over all", RoomMemberAccess{Member: true, ContactID: "current", Contributor: true, Owner: true, Admin: true, Roles: []string{"moderator", "speaker", "host"}}, "host"},
		{"moderator over organizer", RoomMemberAccess{Member: true, ContactID: "current", Contributor: true, Owner: true, Roles: []string{"moderator", "speaker"}}, "moderator"},
		{"moderator without contributor owner", RoomMemberAccess{Member: true, ContactID: "current", Owner: true, Roles: []string{"moderator"}}, "organizer"},
		{"moderator without contributor", RoomMemberAccess{Member: true, ContactID: "current", Roles: []string{"moderator"}}, ""},
		{"admin", RoomMemberAccess{Member: true, ContactID: "current", Admin: true}, "organizer"},
		{"member no staff", RoomMemberAccess{Member: true, ContactID: "current"}, ""},
		{"guest", RoomMemberAccess{Member: true, ContactID: "current", Roles: []string{"guest"}}, "guest"},
		{"organizer over guest", RoomMemberAccess{Member: true, ContactID: "current", Admin: true, Roles: []string{"guest"}}, "organizer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, f := roomEnv(t, dbo4askstage.LevelVideo, dbo4askstage.ShowStateLive)
			prohibitLegacyMember(f)
			f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomStaffAccess, error) {
				panic("member became outsider")
			})
			f.roomMemberAccess = memberReadFunc(func(_ context.Context, tx dal.ReadSession, s dal4askstage.ShowRef, u string) (RoomMemberAccess, error) {
				if tx == nil || s != videoShow || u != "user" {
					t.Fatal("wrong read context")
				}
				return tc.a, nil
			})
			d, err := decide(t, e, f, "user")
			if err != nil || d.Kind != tc.kind || d.Allowed != (tc.kind != "") {
				t.Fatal(d, err)
			}
			if err = d.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestMemberRoomAccessErrorsAndInvalidFacts(t *testing.T) {
	for _, tc := range []struct {
		name string
		a    RoomMemberAccess
		err  error
	}{
		{"storage", RoomMemberAccess{Member: true, ContactID: "current"}, errFault},
		{"missing contact", RoomMemberAccess{Member: true}, nil},
		{"nonmember owner", RoomMemberAccess{Owner: true}, nil},
		{"nonmember roles", RoomMemberAccess{Roles: []string{"host"}}, nil},
		{"nonmember contributor", RoomMemberAccess{Contributor: true}, nil},
		{"nonmember admin", RoomMemberAccess{Admin: true}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, _, _ := acceptedEnv(t)
			prohibitLegacyMember(e.f)
			e.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
				return tc.a, tc.err
			})
			e.f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomStaffAccess, error) {
				panic("error fallback")
			})
			var d RoomEntryDecision
			err := e.db.RunReadonlyTransaction(t.Context(), func(c context.Context, tx dal.ReadTransaction) (err error) {
				d, err = e.f.RoomEntry(c, tx, testShow, viewer1.UserID)
				return
			})
			if err == nil || d != (RoomEntryDecision{}) {
				t.Fatal(d, err)
			}
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatal(err)
			}
		})
	}
}
func TestMemberRoomAccessSpeakerAndOutsider(t *testing.T) {
	for _, member := range []bool{true, false} {
		for _, withdrawn := range []bool{false, true} {
			t.Run(fmt.Sprintf("speaker-member-%v-withdrawn-%v", member, withdrawn), func(t *testing.T) {
				e, _, roles, _ := acceptedEnv(t)
				roles.skipHostLookup = true
				prohibitLegacyMember(e.f)
				e.f.callInConsents.(*callInConsentFake).state.Yes = !withdrawn
				e.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
					return RoomMemberAccess{Member: member, ContactID: "contact"}, nil
				})
				var d RoomEntryDecision
				err := e.db.RunReadonlyTransaction(t.Context(), func(c context.Context, tx dal.ReadTransaction) (err error) {
					d, err = e.f.RoomEntry(c, tx, testShow, viewer1.UserID)
					return
				})
				if err != nil || d.Allowed == withdrawn || (!withdrawn && d.Kind != RoomKindSpeaker) {
					t.Fatal(d, err)
				}
			})
		}
	}
	e, f := roomEnv(t, dbo4askstage.LevelVideo, dbo4askstage.ShowStateLive)
	prohibitLegacyMember(f)
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{ContactID: "outside"}, nil
	})
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "outside", Roles: []string{"host"}}, nil
	})
	d, err := decide(t, e, f, "outside")
	if err != nil || d.Kind != RoomKindHost {
		t.Fatal(d, err)
	}
}
func TestMemberRoomAccessStateAndOptionalPorts(t *testing.T) {
	for _, state := range []string{dbo4askstage.ShowStateScheduled, dbo4askstage.ShowStateCancelled, dbo4askstage.ShowStateEnded} {
		t.Run(state, func(t *testing.T) {
			e, f := roomEnv(t, dbo4askstage.LevelVideo, state)
			f.spaceRoles = nil
			f.roles = nil
			f.contacts = nil
			f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
				return RoomMemberAccess{Member: true, ContactID: "current", Roles: []string{"host"}}, nil
			})
			d, err := decide(t, e, f, "user")
			if err != nil || d.Allowed != (state == dbo4askstage.ShowStateScheduled) {
				t.Fatal(d, err)
			}
			if err = d.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
