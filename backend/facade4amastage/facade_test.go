package facade4amastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

func TestNewFacade_Defaults(t *testing.T) {
	f := NewFacade(sneatcoretesting.NewMemoryDB(), Options{})
	if f.now == nil || f.random == nil || f.limiter == nil {
		t.Fatal("defaults not set")
	}
	if _, err := f.randomString(base62, 4); err != nil {
		t.Fatal(err)
	}
}

func TestAuthorize(t *testing.T) {
	ctx := context.Background()
	f := newFacade(sneatcoretesting.NewMemoryDB(), Options{Roles: defaultRoles()})
	noPort := newFacade(sneatcoretesting.NewMemoryDB(), Options{})
	failing := newFacade(sneatcoretesting.NewMemoryDB(), Options{Roles: fakeRoles{err: errFault}})
	modNotContributor := Caller{UserID: modUser.UserID}
	for _, tc := range []struct {
		name   string
		f      *Facade
		caller Caller
		need   staffLevel
		want   error
	}{
		{"signed out", f, Caller{}, levelModerator, ErrUnauthenticated},
		{"owner organises", f, organiser, levelOrganiser, nil},
		{"admin organises", f, Caller{UserID: "u_a", SpaceID: "space1", SpaceRoles: []string{SpaceRoleAdmin}}, levelOrganiser, nil},
		{"owner of another Space", f, Caller{UserID: "u_o", SpaceID: "space2", SpaceRoles: []string{SpaceRoleOwner}}, levelModerator, ErrForbidden},
		{"roles without a Space", f, Caller{UserID: "u_o", SpaceRoles: []string{SpaceRoleOwner}}, levelModerator, ErrForbidden},
		{"moderator contributing to another Space", f, Caller{UserID: modUser.UserID, SpaceID: "space2", SpaceRoles: []string{SpaceRoleContributor}}, levelModerator, ErrForbidden},
		{"host cannot organise", f, hostUser, levelOrganiser, ErrForbidden},
		{"host hosts", f, hostUser, levelHost, nil},
		{"host moderates", f, hostUser, levelModerator, nil},
		{"moderator moderates", f, modUser, levelModerator, nil},
		{"moderator must be a contributor", f, modNotContributor, levelModerator, ErrForbidden},
		{"moderator cannot host", f, modUser, levelHost, ErrForbidden},
		{"viewer", f, viewer1, levelModerator, ErrForbidden},
		{"no roles port", noPort, hostUser, levelHost, ErrForbidden},
		{"roles port fails", failing, hostUser, levelHost, errFault},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.f.authorize(ctx, testShow, tc.caller, tc.need)
			if tc.want == nil {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			wantErr(t, err, tc.want)
		})
	}
}

func TestActionLimiter(t *testing.T) {
	l := newActionLimiter()
	l.max = 2
	t0 := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	if err := l.allow("a", "x", t0); err != nil {
		t.Fatal(err)
	}
	// The same request again (a retry) passes; another one within the second does not.
	if err := l.allow("a", "x", t0.Add(500*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	wantErr(t, l.allow("a", "y", t0.Add(999*time.Millisecond)), ErrTooFast)
	if err := l.allow("b", "x", t0.Add(500*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	// Full: entries older than a second are dropped, newer kept.
	if err := l.allow("c", "x", t0.Add(1200*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, kept := l.last["a"]; kept {
		t.Fatal("an entry older than a second was not dropped")
	}
	if _, kept := l.last["b"]; !kept {
		t.Fatal("an entry newer than a second was dropped")
	}
	// Full of people acting this second: refused, memory stays bounded.
	wantErr(t, l.allow("d", "x", t0.Add(1300*time.Millisecond)), ErrTooFast)
	if len(l.last) != 2 {
		t.Fatalf("limiter holds %d entries, max 2", len(l.last))
	}
}

func TestCheckPaths(t *testing.T) {
	if err := checkPaths([]update.Update{set(1, "v"), set(1, "pending", "q_1"), set(1, "pending", "q_2")}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]update.Update{
		{set(1, "pending"), set(1, "pending", "q_1")},
		{set(1, "mine", "q_1"), set(1, "mine")},
		{set(1, "v"), set(2, "v")},
	} {
		wantErr(t, checkPaths(bad), errPrefixPaths)
	}
	wantErr(t, write(context.Background(), nil, nil, set(1, "a"), set(1, "a", "b")), errPrefixPaths)
}
