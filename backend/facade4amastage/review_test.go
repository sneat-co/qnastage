package facade4amastage

import (
	"context"
	"fmt"
	"testing"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// Space roles are read from the port on every attempt, the retry's included:
// an owner demoted, or a moderator who stops being a contributor, between two
// attempts is refused on the retry, before it writes.
func TestSpaceRolesAreReadOnEveryAttempt(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		who  Caller
	}{{"the owner demoted", organiser}, {"the moderator no longer a contributor", modUser}} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.createShow()
			q := e.submitAs(viewer1, "r1", "Waiting?")
			ports := defaultSpaceRoles()
			db := &retryOnceDB{inner: e.db, armed: true}
			f := newFacade(db, Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: existingHappening(), SpaceRoles: ports})
			db.between = func() { ports.roles[c.who.UserID] = nil }
			e.clock.tick()
			before := e.snapshot()
			_, err := f.ApproveQuestion(ctx, uidOnly(c.who), qreq(q))
			wantErr(t, err, ErrForbidden)
			if ports.calls != 2 {
				t.Fatalf("the port answered %d times, want 2 (before the transaction and on its retry)", ports.calls)
			}
			if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
				t.Fatal("a refused retry wrote")
			}
		})
	}
	// With the port, a caller's own Space roles are not used.
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "r1", "Waiting?")
	f := e.byCode(&fakeSpaceRoles{})
	e.clock.tick()
	_, err := f.ApproveQuestion(ctx, organiser, qreq(q))
	wantErr(t, err, ErrForbidden)
	// A failing port fails the check.
	f = e.byCode(&fakeSpaceRoles{err: errFault})
	_, err = f.ApproveQuestion(ctx, uidOnly(organiser), qreq(q))
	wantErr(t, err, errFault)
}

// set_submissions applies only from the controls revision the asker saw. The
// review's case: A pauses and its answer is lost, B reopens, A's repeat is
// refused (the state alone is open again, so only the revision tells).
func TestSetSubmissions_FromTheRevisionSeen(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	seen := e.rev()
	set := func(c Caller, rev int, state string) error {
		t.Helper()
		e.clock.tick()
		_, err := e.f.SetSubmissions(ctx, c, SetSubmissionsRequest{Show: testShow, Rev: rev, Submissions: state})
		return err
	}
	if err := set(hostUser, seen, "paused"); err != nil { // A, answer lost
		t.Fatal(err)
	}
	if err := set(organiser, seen+1, "open"); err != nil { // B
		t.Fatal(err)
	}
	before := e.snapshot()
	wantErr(t, set(hostUser, seen, "paused"), ErrStale) // A's repeat
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) || e.controls().Submissions != "open" {
		t.Fatal("A's late repeat changed the show")
	}
	// An exact repeat (the stored state is the one asked) is a success that
	// writes nothing, whatever revision it carries.
	if err := set(organiser, seen+1, "open"); err != nil || fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
		t.Fatalf("an exact repeat: %v", err)
	}
	// Present, finish and a hide on air move the revision: a change from
	// before them is stale.
	ids := e.approvedQuestions(2)
	for _, step := range []struct {
		name string
		run  func() error
	}{
		{"present", func() error { return e.present(hostUser, ids[0]) }},
		{"finish", func() error { return e.finish(hostUser, ids[0]) }},
		{"hide on air", func() error {
			if err := e.present(hostUser, ids[1]); err != nil {
				return err
			}
			e.clock.tick()
			_, err := e.f.HideQuestion(ctx, modUser, qreq(ids[1]))
			return err
		}},
	} {
		rev := e.rev()
		if err := step.run(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if e.rev() == rev {
			t.Fatalf("%s did not move the revision", step.name)
		}
		wantErr(t, set(hostUser, rev, "paused"), ErrStale)
	}
	wantErr(t, set(hostUser, -1, "paused"), ErrBadRequest)
	// Closed is final, at any revision.
	if err := set(hostUser, e.rev(), "closed"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, set(hostUser, e.rev(), "open"), ErrInvalidState)
	if err := set(hostUser, 0, "closed"); err != nil {
		t.Fatalf("closing again: %v", err)
	}
}

// otherRequestID is the create request of otherShow, made by organiser.
const otherRequestID = "rq-other-show-0002"

var otherShow = dal4amastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: ShowIDFor(testShow.SpaceID, organiser.UserID, otherRequestID)}

// The one-a-second limit names the show and the operation: the same request
// ID in two shows, or two operations on one question, within a second, is a
// second action, refused.
func TestActionTokens_BoundToShowAndOperation(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	e.createShowWith(otherRequestID)
	e.clock.tick()
	submit := func(show dal4amastage.ShowRef) error {
		_, err := e.f.SubmitQuestion(ctx, viewer1, SubmitQuestionRequest{Show: show, RequestID: "same", Text: "Twice?", DisplayName: "V"})
		return err
	}
	if err := submit(testShow); err != nil {
		t.Fatal(err)
	}
	wantErr(t, submit(otherShow), ErrTooFast)
	// Tokens differ by show, operation and part.
	tokens := map[string]bool{}
	for _, tok := range []string{
		actionToken(testShow, "approve", "q1"), actionToken(otherShow, "approve", "q1"),
		actionToken(testShow, "reject", "q1"), actionToken(testShow, "approve", "q2"),
		actionToken(dal4amastage.ShowRef{SpaceID: "space1h", ShowID: "p8Fz"}, "approve", "q1"),
	} {
		if tokens[tok] {
			t.Fatalf("token %q is shared", tok)
		}
		tokens[tok] = true
	}
}

// An author's withdrawal reads no Space role: a failing roles port does not
// block it.
func TestWithdrawal_NeedsNoSpaceRoles(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	ports := &fakeSpaceRoles{err: errFault}
	f := e.byCode(ports)
	e.clock.tick()
	r, err := f.SubmitQuestionByCode(ctx, uidOnly(viewer1), SubmitByCodeRequest{Code: show.Code, RequestID: "w", Text: "Mine?", DisplayName: "V"})
	if err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	q, err := f.RemoveOwnQuestionByCode(ctx, uidOnly(viewer1), QuestionByCodeRequest{Code: show.Code, QuestionID: r.ID})
	if err != nil || q.Status != dbo4amastage.QuestionWithdrawn || ports.calls != 0 {
		t.Fatalf("withdraw: %+v %v, port called %d times", q, err, ports.calls)
	}
}

// Two members of staff alternating pause and open, each from the fresh
// revision, make a new change each time: the second within a second by the
// same person is refused (the token carries the revision, so it is not taken
// for the first call's retry).
func TestSetSubmissions_AlternatingStaffKeepOneASecond(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	e.clock.tick()
	r := e.rev()
	set := func(c Caller, rev int, state string) error {
		_, err := e.f.SetSubmissions(ctx, c, SetSubmissionsRequest{Show: testShow, Rev: rev, Submissions: state})
		return err
	}
	if err := set(hostUser, r, "paused"); err != nil {
		t.Fatal(err)
	}
	if err := set(organiser, r+1, "open"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, set(hostUser, r+2, "paused"), ErrTooFast)
	if c := e.controls(); c.Rev != r+2 || c.Submissions != "open" {
		t.Fatalf("controls %+v", c)
	}
}
