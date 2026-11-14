package facade4askstage

import (
	"context"
	"testing"
	"time"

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
		{"admin organises", f, Caller{UserID: "u_a", SpaceRoles: []string{SpaceRoleAdmin}}, levelOrganiser, nil},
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
	l.pruneAt = 2
	t0 := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	if err := l.allow("a", t0); err != nil {
		t.Fatal(err)
	}
	wantErr(t, l.allow("a", t0.Add(999*time.Millisecond)), ErrTooFast)
	if err := l.allow("b", t0.Add(500*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	// The map is full: entries older than a second are pruned, newer kept.
	if err := l.allow("c", t0.Add(1200*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, kept := l.last["a"]; kept {
		t.Fatal("an entry older than a second was not pruned")
	}
	if _, kept := l.last["b"]; !kept {
		t.Fatal("an entry newer than a second was pruned")
	}
}
