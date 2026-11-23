package facade4amastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// fakeContacts answers a user's active member contact in the Space.
type fakeContacts struct {
	ids map[string]string
	err error
}

func (c fakeContacts) MemberContactID(_ context.Context, spaceID coretypes.SpaceID, userID string) (string, error) {
	if spaceID != videoShow.SpaceID {
		return "", c.err
	}
	return c.ids[userID], c.err
}

func allContacts() fakeContacts {
	return fakeContacts{ids: map[string]string{organiser.UserID: "c-org", hostUser.UserID: "c-host", modUser.UserID: "c-mod",
		"u_admin": "c-admin", "u_plain": "c-plain", "u_modnc": "c-modnc", "u_spk": "c-spk", "u_contributor": "c-contributor"}}
}

var videoShow = dal4amastage.ShowRef{SpaceID: "space1", ShowID: "show_video_1"}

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
	sr.roles["u_spk"] = []string{"member"}
	sr.roles["u_admin"] = []string{SpaceRoleAdmin}
	sr.roles["u_contributor"] = []string{SpaceRoleContributor}
	f := newFacade(e.db, Options{Now: e.clock.now, Roles: roles, SpaceRoles: sr, Contacts: allContacts()})
	putShow(t, e.db, videoShow, &dbo4amastage.ShowDbo{Kind: dbo4amastage.ShowKind, Level: &dbo4amastage.ShowLevel{Kind: level}, State: state})
	return e, f
}

func putShow(t *testing.T, db dal.DB, show dal4amastage.ShowRef, s *dbo4amastage.ShowDbo) {
	t.Helper()
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(show), s))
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
		{Allowed: true, Kind: RoomKindSpeaker, ContactID: "c1", ValidUntil: at, MaxDevices: 1},
		{Allowed: true, Kind: RoomKindHost, ContactID: "c1", ValidUntil: at, MaxDevices: 1},
		{Allowed: true, Kind: RoomKindModerator, ContactID: "c1", ValidUntil: at, MaxDevices: RoomMaxDevices},
		{Allowed: true, Kind: RoomKindOrganizer, ContactID: "c1", ValidUntil: at, MaxDevices: 1},
		{Allowed: true, Kind: RoomKindGuest, ContactID: "c1", ValidUntil: at, MaxDevices: 1},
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
// (the roles rule): host or a moderator who is a contributor (D10).
// an organiser with no show role enters as organizer (backstage, owner Q2).
func TestRoomEntryStaff(t *testing.T) {
	for _, state := range []string{dbo4amastage.ShowStateScheduled, dbo4amastage.ShowStateLive} {
		e, f := roomEnv(t, dbo4amastage.LevelVideo, state)
		for uid, want := range map[string]struct{ kind, contact string }{
			organiser.UserID: {RoomKindOrganizer, "c-org"},
			"u_admin":        {RoomKindOrganizer, "c-admin"},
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
	e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
	for _, uid := range []string{"", "u_plain", "u_modnc", "u_stranger", "u_spk", "u_contributor"} {
		d, err := decide(t, e, f, uid)
		if err != nil || d.Allowed || d.Reason != RoomRefusedNotFound || d.Validate() != nil {
			t.Fatalf("%q: %+v %v", uid, d, err)
		}
	}
}

func TestRoomEntryTerminalStateRequiresEligibility(t *testing.T) {
	for _, state := range []string{dbo4amastage.ShowStateCancelled, dbo4amastage.ShowStateEnded} {
		t.Run(state, func(t *testing.T) {
			e, f := roomEnv(t, dbo4amastage.LevelVideo, state)
			for _, userID := range []string{"u_stranger", "u_contributor"} {
				if d, err := decide(t, e, f, userID); err != nil || d != refuse(RoomRefusedNotFound) {
					t.Fatalf("unqualified user %s: %+v %v", userID, d, err)
				}
			}
			contacts := allContacts()
			delete(contacts.ids, hostUser.UserID)
			f.contacts = contacts
			if d, err := decide(t, e, f, hostUser.UserID); err != nil || d != refuse(RoomRefusedNotFound) {
				t.Fatalf("staff without an active member contact: %+v %v", d, err)
			}
			f.contacts = allContacts()
			otherShow := dal4amastage.ShowRef{SpaceID: "space2", ShowID: videoShow.ShowID}
			putShow(t, e.db, otherShow, &dbo4amastage.ShowDbo{
				Kind: dbo4amastage.ShowKind, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}, State: state,
			})
			if err := e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
				d, err := f.RoomEntry(ctx, tx, otherShow, hostUser.UserID)
				if err != nil || d != refuse(RoomRefusedNotFound) {
					t.Fatalf("staff in another Space: %+v %v", d, err)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRoomEntryValidatesShowBeforeReading(t *testing.T) {
	_, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
	for _, show := range []dal4amastage.ShowRef{
		{ShowID: videoShow.ShowID},
		{SpaceID: videoShow.SpaceID},
	} {
		d, err := f.RoomEntry(context.Background(), failingGet{}, show, hostUser.UserID)
		if !errors.Is(err, ErrBadRequest) || d != (RoomEntryDecision{}) {
			t.Fatalf("%+v: %+v %v", show, d, err)
		}
	}
}

func TestRoomEntryRefusesFormerHost(t *testing.T) {
	t.Run("stale Space roles", func(t *testing.T) {
		e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
		contacts := allContacts()
		delete(contacts.ids, hostUser.UserID)
		f.contacts = contacts
		if d, err := decide(t, e, f, hostUser.UserID); err != nil || d != refuse(RoomRefusedNotFound) {
			t.Fatal(d, err)
		}
	})
	t.Run("stale contact", func(t *testing.T) {
		e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
		delete(f.spaceRoles.(*fakeSpaceRoles).roles, hostUser.UserID)
		if d, err := decide(t, e, f, hostUser.UserID); err != nil || d != refuse(RoomRefusedNotFound) {
			t.Fatal(d, err)
		}
	})
}

func TestRoomEntryByShowState(t *testing.T) {
	for _, tc := range []struct{ level, state, want string }{
		{dbo4amastage.LevelVideo, dbo4amastage.ShowStatePlanning, RoomRefusedNotFound},
		{dbo4amastage.LevelVideo, dbo4amastage.ShowStateCancelled, RoomRefusedCancelled},
		{dbo4amastage.LevelVideo, dbo4amastage.ShowStateEnded, RoomRefusedEnded},
		{dbo4amastage.LevelText, dbo4amastage.ShowStateLive, RoomRefusedNotFound},
	} {
		e, f := roomEnv(t, tc.level, tc.state)
		d, err := decide(t, e, f, hostUser.UserID)
		if err != nil || d.Allowed || d.Reason != tc.want {
			t.Fatalf("%+v: %+v %v", tc, d, err)
		}
	}
	// no show at all
	e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
	var d RoomEntryDecision
	err := e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		d, err = f.RoomEntry(ctx, tx, dal4amastage.ShowRef{SpaceID: "space1", ShowID: "nope"}, hostUser.UserID)
		return err
	})
	if err != nil || d.Reason != RoomRefusedNotFound {
		t.Fatal(d, err)
	}
}

// A staff member without a member contact is refused; a port that fails is
// an error, never an admission; without the ports nobody enters.
func TestRoomEntryPortsFailClosed(t *testing.T) {
	e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
	f.contacts = fakeContacts{ids: map[string]string{}}
	if d, err := decide(t, e, f, hostUser.UserID); err != nil || d.Reason != RoomRefusedNotFound {
		t.Fatal(d, err)
	}
	contactErr := errors.New("contact lookup failed")
	f.contacts = fakeContacts{err: contactErr}
	if d, err := decide(t, e, f, hostUser.UserID); !errors.Is(err, contactErr) || d != (RoomEntryDecision{}) {
		t.Fatal(d, err)
	}
	f.contacts = allContacts()
	roleErr := errors.New("participant role lookup failed")
	f.roles = fakeRoles{err: roleErr}
	if d, err := decide(t, e, f, hostUser.UserID); !errors.Is(err, roleErr) || d != (RoomEntryDecision{}) {
		t.Fatal(d, err)
	}
	f.roles = defaultRoles()
	spaceErr := errors.New("Space role lookup failed")
	f.spaceRoles = &fakeSpaceRoles{err: spaceErr}
	if d, err := decide(t, e, f, hostUser.UserID); !errors.Is(err, spaceErr) || d != (RoomEntryDecision{}) {
		t.Fatal(d, err)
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
	e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
	err := e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		d, err := f.RoomEntry(ctx, failingGet{tx}, videoShow, hostUser.UserID)
		if d != (RoomEntryDecision{}) {
			t.Fatal(d)
		}
		return err
	})
	if err == nil {
		t.Fatal("no error")
	}
}

// Removing the role blocks re-entry: the next decision refuses.
func TestRoomEntryFollowsTheRole(t *testing.T) {
	e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
	if d, err := decide(t, e, f, modUser.UserID); err != nil || d.Kind != RoomKindModerator {
		t.Fatal(d, err)
	}
	roles := f.roles.(fakeRoles)
	delete(roles.roles, modUser.UserID)
	if d, err := decide(t, e, f, modUser.UserID); err != nil || d.Allowed || d.Reason != RoomRefusedNotFound {
		t.Fatal(d, err)
	}
	// an organiser who holds host enters as host, not organizer
	roles.roles[organiser.UserID] = []string{ParticipantRoleHost}
	if d, err := decide(t, e, f, organiser.UserID); err != nil || d.Kind != RoomKindHost {
		t.Fatal(d, err)
	}
}

// A Space member holding the show role "guest" enters as a guest (R7.1a):
// below host, moderator and organizer.
func TestRoomEntryLegacyGuest(t *testing.T) {
	e, f := roomEnv(t, dbo4amastage.LevelVideo, dbo4amastage.ShowStateLive)
	roles := f.roles.(fakeRoles)
	roles.roles["u_plain"] = []string{ParticipantRoleGuest}
	if d, err := decide(t, e, f, "u_plain"); err != nil || !d.Allowed || d.Kind != RoomKindGuest || d.ContactID != "c-plain" || d.Validate() != nil {
		t.Fatal(d, err)
	}
	roles.roles[organiser.UserID] = []string{ParticipantRoleGuest}
	if d, err := decide(t, e, f, organiser.UserID); err != nil || d.Kind != RoomKindOrganizer {
		t.Fatal(d, err)
	}
}
