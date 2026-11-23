// Copyright (c) 2026 Sneat.co
package facade4amastage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"testing"
)

type staffReadFunc func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error)

func (fn staffReadFunc) ReadRoomStaffAccess(c context.Context, tx dal.ReadSession, s dal4amastage.ShowRef, u string) (RoomStaffAccess, error) {
	return fn(c, tx, s, u)
}

func TestOutsiderStaffDecisions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		outsider bool
		contact  string
		roles    []string
		kind     string
	}{
		{"host", true, "outside", []string{"host"}, "host"},
		{"moderator", true, "outside", []string{"moderator"}, "moderator"},
		{"host priority", true, "outside", []string{"moderator", "host", "speaker", "caller"}, "host"},
		{"moderator caller", true, "outside", []string{"moderator", "speaker", "caller"}, "moderator"},
		{"guest", true, "outside", []string{"guest"}, "guest"},
		{"host over guest", true, "outside", []string{"guest", "host"}, "host"},
		{"guest no contact", true, "", []string{"guest"}, ""},
		{"member never exception", false, "outside", []string{"host"}, ""},
		{"missing contact", true, "", []string{"host"}, ""},
		{"caller no staff", true, "outside", []string{"caller", "speaker"}, ""},
		{"unknown role", true, "outside", []string{"organizer", "admin"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
			f.spaceRoles = nil
			f.roles = nil
			f.contacts = nil
			calls := 0
			f.roomStaffAccess = staffReadFunc(func(_ context.Context, tx dal.ReadSession, s dal4amastage.ShowRef, u string) (RoomStaffAccess, error) {
				calls++
				if tx == nil || s != videoShow || u != "outside" {
					t.Fatal("wrong authority input")
				}
				return RoomStaffAccess{Outsider: tc.outsider, ContactID: tc.contact, Roles: tc.roles}, nil
			})
			d, err := decide(t, e, f, "outside")
			if err != nil || d.Kind != tc.kind || d.Allowed != (tc.kind != "") || calls != 1 {
				t.Fatal(d, err, calls)
			}
			if err = d.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestOutsiderStaffLifecycleAndFailure(t *testing.T) {
	for _, state := range []string{dbo4amastage.ShowStateScheduled, dbo4amastage.ShowStateCancelled, dbo4amastage.ShowStateEnded} {
		t.Run(state, func(t *testing.T) {
			e, f := roomEnv(t, dbo4amastage.LevelVideo, state)
			f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
				return RoomStaffAccess{Outsider: true, ContactID: "outside", Roles: []string{"host"}}, nil
			})
			d, err := decide(t, e, f, "outside")
			if err != nil || d.Allowed != (state == dbo4amastage.ShowStateScheduled) {
				t.Fatal(d, err)
			}
			if !d.Allowed && d.Reason != state {
				t.Fatal(d)
			}
		})
	}
	e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "outside", Roles: []string{"host"}}, errFault
	})
	d, err := decide(t, e, f, "outside")
	if !errors.Is(err, errFault) || d != (RoomEntryDecision{}) {
		t.Fatal(d, err)
	}
}
func TestOutsiderReaderCannotOverrideLegacy(t *testing.T) {
	for _, mode := range []string{"host", "organizer", "moderator", "space error", "role error", "missing contact", "contact error", "member without contributor"} {
		t.Run(mode, func(t *testing.T) {
			e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
			uid := hostUser.UserID
			calls := 0
			f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
				calls++
				return RoomStaffAccess{}, nil
			})
			switch mode {
			case "organizer":
				uid = organiser.UserID
			case "moderator":
				uid = modUser.UserID
			case "space error":
				f.spaceRoles = &fakeSpaceRoles{err: errFault}
			case "role error":
				f.roles = &fakeRoles{err: errFault}
			case "missing contact":
				f.contacts = fakeContacts{}
			case "contact error":
				f.contacts = fakeContacts{err: errFault}
			case "member without contributor":
				uid = "u_modnc"
			}
			d, err := decide(t, e, f, uid)
			if mode == "member without contributor" {
				if calls != 1 || d.Allowed || err != nil {
					t.Fatal(d, err, calls)
				}
				return
			}
			if calls != 0 {
				t.Fatal("legacy authority bypassed")
			}
			switch mode {
			case "space error", "role error", "contact error":
				if !errors.Is(err, errFault) || d != (RoomEntryDecision{}) {
					t.Fatal(d, err)
				}
			case "missing contact":
				if err != nil || d.Allowed {
					t.Fatal(d, err)
				}
			default:
				if err != nil || !d.Allowed {
					t.Fatal(d, err)
				}
			}
		})
	}
}
func TestOutsiderStaffCallerPriority(t *testing.T) {
	for _, mode := range []string{"dedicated speaker", "caller error outsider", "caller error legacy", "mixed moderator", "mixed guest"} {
		t.Run(mode, func(t *testing.T) {
			e, _, roles, _ := acceptedEnv(t)
			roles.skipHostLookup = true
			calls := 0
			staffRoles := []string{"moderator", "speaker"}
			e.f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
				calls++
				return RoomStaffAccess{Outsider: true, ContactID: "outside", Roles: staffRoles}, nil
			})
			uid := viewer1.UserID
			want := RoomKindModerator
			switch mode {
			case "dedicated speaker":
				want = RoomKindSpeaker
			case "caller error outsider":
				roles.readErr = errFault
				e.f.spaceRoles = nil
				e.f.contacts = nil
			case "caller error legacy":
				roles.readErr = errFault
				e.f.contacts = allContacts()
				sr := defaultSpaceRoles()
				sr.roles[hostUser.UserID] = []string{"member"}
				e.f.spaceRoles = sr
				e.f.roles = defaultRoles()
				uid = hostUser.UserID
				want = RoomKindHost
			case "mixed moderator":
				roles.roles[uid] = []string{"speaker", "moderator"}
				e.f.spaceRoles = nil
				e.f.contacts = nil
			case "mixed guest": // an invited guest who also holds speaker enters as guest
				roles.roles[uid] = []string{"speaker", "guest"}
				staffRoles = []string{"guest", "speaker"}
				e.f.spaceRoles = nil
				e.f.contacts = nil
				want = RoomKindGuest
			}
			var d RoomEntryDecision
			err := e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
				var err error
				d, err = e.f.RoomEntry(ctx, tx, testShow, uid)
				return err
			})
			if err != nil || !d.Allowed || d.Kind != want {
				t.Fatal(d, err)
			}
			if (mode == "dedicated speaker" || mode == "caller error legacy") && calls != 0 {
				t.Fatal("wrong priority", calls)
			}
		})
	}
}
