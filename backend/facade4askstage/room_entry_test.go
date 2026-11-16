package facade4askstage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// fakeContacts answers a user's active member contact in the Space.
type fakeContacts struct {
	ids map[string]string
	err error
}

func (c fakeContacts) ContactID(_ context.Context, _ coretypes.SpaceID, userID string) (string, error) {
	return c.ids[userID], c.err
}

func allContacts() fakeContacts {
	return fakeContacts{ids: map[string]string{organiser.UserID: "c-org", hostUser.UserID: "c-host", modUser.UserID: "c-mod",
		"u_plain": "c-plain", "u_modnc": "c-modnc", "u_spk": "c-spk"}}
}

var videoShow = dal4askstage.ShowRef{SpaceID: "space1", ShowID: "show_video_1"}

// roomEnv is a facade with the roles, Space roles and contacts ports, and a
// stored show of the given level and state.
func roomEnv(t *testing.T, level, state string) (*env, *Facade) {
	t.Helper()
	e := newEnv(t)
	roles := defaultRoles()
	roles.roles["u_modnc"] = []string{ParticipantRoleModerator} // a moderator who is not a contributor
	roles.roles["u_spk"] = []string{ParticipantRoleSpeaker}
	sr := defaultSpaceRoles()
	sr.roles[hostUser.UserID] = []string{"member"}
	sr.roles["u_plain"] = []string{"member"}
	sr.roles["u_modnc"] = []string{"member"}
	f := newFacade(e.db, Options{Now: e.clock.now, Roles: roles, SpaceRoles: sr, Contacts: allContacts()})
	putShow(t, e.db, videoShow, &dbo4askstage.ShowDbo{Kind: dbo4askstage.ShowKind, Level: &dbo4askstage.ShowLevel{Kind: level}, State: state})
	return e, f
}

func putShow(t *testing.T, db dal.DB, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) {
	t.Helper()
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s))
	}); err != nil {
		t.Fatal(err)
	}
}

func decide(t *testing.T, e *env, f *Facade, userID string) (RoomEntryDecision, error) {
	t.Helper()
	var d RoomEntryDecision
	err := e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		d, err = f.RoomEntry(ctx, tx, videoShow, userID)
		return err
	})
	return d, err
}

func TestRoomEntryDecisionValidate(t *testing.T) {
	at := time.Date(2026, 11, 20, 18, 5, 0, 0, time.UTC)
	good := []RoomEntryDecision{
		{Allowed: true, Kind: RoomKindHost, ContactID: "c1", ValidUntil: at, MaxDevices: 1},
		{Allowed: true, Kind: RoomKindModerator, ContactID: "c1", ValidUntil: at, MaxDevices: RoomMaxDevices},
		{Allowed: true, Kind: RoomKindSpeaker, ContactID: "c1", ValidUntil: at, MaxDevices: 1},
		{Allowed: true, Kind: RoomKindOrganizer, ContactID: "c1", ValidUntil: at, MaxDevices: 1},
		{Reason: RoomRefusedNotFound}, {Reason: RoomRefusedCancelled}, {Reason: RoomRefusedEnded},
	}
	for _, d := range good {
		if err := d.Validate(); err != nil {
			t.Errorf("%+v: %v", d, err)
		}
	}
	bad := []RoomEntryDecision{
		{Allowed: true, Kind: "caller", ContactID: "c1", ValidUntil: at, MaxDevices: 1},
		{Allowed: true, Kind: RoomKindHost, ValidUntil: at, MaxDevices: 1},
		{Allowed: true, Kind: RoomKindHost, ContactID: "c1", MaxDevices: 1},
		{Allowed: true, Kind: RoomKindHost, ContactID: "c1", ValidUntil: at},
		{Allowed: true, Kind: RoomKindHost, ContactID: "c1", ValidUntil: at, MaxDevices: RoomMaxDevices + 1},
		{Allowed: true, Kind: RoomKindHost, ContactID: "c1", ValidUntil: at, MaxDevices: 1, Reason: RoomRefusedNotFound},
		{Reason: "whatever"},
		{Reason: RoomRefusedNotFound, Kind: RoomKindHost},
		{},
	}
	for _, d := range bad {
		if err := d.Validate(); !errors.Is(err, ErrInvalidRoomDecision) {
			t.Errorf("%+v accepted: %v", d, err)
		}
	}
}

// Who enters a video show's room: the kind mirrors the contact's show role
// (the roles rule): host, a moderator who is a contributor (D10), a speaker;
// an organiser with no show role enters as organizer (backstage, owner Q2).
func TestRoomEntryStaff(t *testing.T) {
	for _, state := range []string{dbo4askstage.ShowStateScheduled, dbo4askstage.ShowStateLive} {
		e, f := roomEnv(t, dbo4askstage.LevelVideo, state)
		for uid, want := range map[string]struct{ kind, contact string }{
			organiser.UserID: {RoomKindOrganizer, "c-org"},
			"u_spk":          {RoomKindSpeaker, "c-spk"},
			hostUser.UserID:  {RoomKindHost, "c-host"},
			modUser.UserID:   {RoomKindModerator, "c-mod"},
		} {
			d, err := decide(t, e, f, uid)
			if err != nil || !d.Allowed || d.Kind != want.kind || d.ContactID != want.contact || d.MaxDevices != RoomMaxDevices ||
				!d.ValidUntil.Equal(e.clock.now().Add(RoomEntryTTL)) || d.Validate() != nil {
				t.Fatalf("%s %s: %+v %v", state, uid, d, err)
			}
		}
	}
}

// Everyone else is refused not_found, the same answer as a missing show.
func TestRoomEntryRefusesEveryoneElse(t *testing.T) {
	e, f := roomEnv(t, dbo4askstage.LevelVideo, dbo4askstage.ShowStateLive)
	for _, uid := range []string{"", "u_plain", "u_modnc", "u_stranger"} {
		d, err := decide(t, e, f, uid)
		if err != nil || d.Allowed || d.Reason != RoomRefusedNotFound || d.Validate() != nil {
			t.Fatalf("%q: %+v %v", uid, d, err)
		}
	}
}

func TestRoomEntryByShowState(t *testing.T) {
	for _, tc := range []struct{ level, state, want string }{
		{dbo4askstage.LevelVideo, dbo4askstage.ShowStatePlanning, RoomRefusedNotFound},
		{dbo4askstage.LevelVideo, dbo4askstage.ShowStateCancelled, RoomRefusedCancelled},
		{dbo4askstage.LevelVideo, dbo4askstage.ShowStateEnded, RoomRefusedEnded},
		{dbo4askstage.LevelText, dbo4askstage.ShowStateLive, RoomRefusedNotFound},
	} {
		e, f := roomEnv(t, tc.level, tc.state)
		d, err := decide(t, e, f, hostUser.UserID)
		if err != nil || d.Allowed || d.Reason != tc.want {
			t.Fatalf("%+v: %+v %v", tc, d, err)
		}
	}
	// no show at all
	e, f := roomEnv(t, dbo4askstage.LevelVideo, dbo4askstage.ShowStateLive)
	var d RoomEntryDecision
	err := e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		d, err = f.RoomEntry(ctx, tx, dal4askstage.ShowRef{SpaceID: "space1", ShowID: "nope"}, hostUser.UserID)
		return err
	})
	if err != nil || d.Reason != RoomRefusedNotFound {
		t.Fatal(d, err)
	}
}

// A staff member without a member contact is refused; a port that fails is
// an error, never an admission; without the ports nobody enters.
func TestRoomEntryPortsFailClosed(t *testing.T) {
	e, f := roomEnv(t, dbo4askstage.LevelVideo, dbo4askstage.ShowStateLive)
	f.contacts = fakeContacts{ids: map[string]string{}}
	if d, err := decide(t, e, f, hostUser.UserID); err != nil || d.Reason != RoomRefusedNotFound {
		t.Fatal(d, err)
	}
	down := errors.New("down")
	f.contacts = fakeContacts{err: down}
	if _, err := decide(t, e, f, hostUser.UserID); !errors.Is(err, down) {
		t.Fatal(err)
	}
	f.contacts = allContacts()
	f.roles = fakeRoles{err: down}
	if _, err := decide(t, e, f, hostUser.UserID); !errors.Is(err, down) {
		t.Fatal(err)
	}
	f.spaceRoles = &fakeSpaceRoles{err: down}
	if _, err := decide(t, e, f, hostUser.UserID); !errors.Is(err, down) {
		t.Fatal(err)
	}
	for name, g := range map[string]*Facade{
		"no Space roles": newFacade(e.db, Options{Now: e.clock.now, Roles: defaultRoles(), Contacts: allContacts()}),
		"no roles":       newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(), Contacts: allContacts()}),
		"no contacts":    newFacade(e.db, Options{Now: e.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles()}),
	} {
		if d, err := decide(t, e, g, hostUser.UserID); err != nil || d.Allowed {
			t.Fatalf("%s: %+v %v", name, d, err)
		}
	}
}

type failingGet struct{ dal.ReadTransaction }

func (failingGet) Get(context.Context, record.Record) error { return errors.New("read failed") }

// A failed show read is an error, never an admission.
func TestRoomEntryShowReadFails(t *testing.T) {
	e, f := roomEnv(t, dbo4askstage.LevelVideo, dbo4askstage.ShowStateLive)
	err := e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		d, err := f.RoomEntry(ctx, failingGet{tx}, videoShow, hostUser.UserID)
		if d.Allowed {
			t.Fatal("admitted")
		}
		return err
	})
	if err == nil {
		t.Fatal("no error")
	}
}

// Removing the role blocks re-entry: the next decision refuses.
func TestRoomEntryFollowsTheRole(t *testing.T) {
	e, f := roomEnv(t, dbo4askstage.LevelVideo, dbo4askstage.ShowStateLive)
	if d, err := decide(t, e, f, "u_spk"); err != nil || d.Kind != RoomKindSpeaker {
		t.Fatal(d, err)
	}
	roles := f.roles.(fakeRoles)
	delete(roles.roles, "u_spk")
	if d, err := decide(t, e, f, "u_spk"); err != nil || d.Allowed || d.Reason != RoomRefusedNotFound {
		t.Fatal(d, err)
	}
	// an organiser who holds host enters as host, not organizer
	roles.roles[organiser.UserID] = []string{ParticipantRoleHost}
	if d, err := decide(t, e, f, organiser.UserID); err != nil || d.Kind != RoomKindHost {
		t.Fatal(d, err)
	}
}
