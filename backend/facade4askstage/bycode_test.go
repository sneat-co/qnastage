package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// fakeSpaceRoles answers Space roles from a map of user to roles in testShow's
// Space; another Space answers none.
type fakeSpaceRoles struct {
	roles map[string][]string
	err   error
	calls int
}

func (r *fakeSpaceRoles) SpaceRoles(_ context.Context, userID string, spaceID coretypes.SpaceID) ([]string, error) {
	r.calls++
	if spaceID != testShow.SpaceID {
		return nil, r.err
	}
	return r.roles[userID], r.err
}

// byCode is the env's facade with a Space roles port, as the HTTP layer uses it:
// callers carry only their user ID.
func (e *env) byCode(spaceRoles SpaceRoles) *Facade {
	return newFacade(e.db, Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: existingHappening(), SpaceRoles: spaceRoles})
}

func defaultSpaceRoles() *fakeSpaceRoles {
	return &fakeSpaceRoles{roles: map[string][]string{
		organiser.UserID: {SpaceRoleOwner},
		modUser.UserID:   {SpaceRoleContributor},
	}}
}

// Callers as HTTP gives them: a user ID only.
func uidOnly(c Caller) Caller { return Caller{UserID: c.UserID} }

func TestByCode_TheStaffStepsByTheShowCode(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	f := e.byCode(defaultSpaceRoles())
	submit := func(c Caller, rid, text string) string {
		t.Helper()
		e.clock.tick()
		r, err := f.SubmitQuestionByCode(ctx, c, SubmitByCodeRequest{Code: show.Code, RequestID: rid, Text: text, DisplayName: "Viewer"})
		if err != nil {
			t.Fatalf("submit %s: %v", rid, err)
		}
		e.qids = append(e.qids, r.ID)
		return r.ID
	}
	q1 := submit(viewer1, "r1", "First?")
	q2 := submit(viewer2, "r2", "Second?")
	q3 := submit(viewer1, "r3", "Third?")

	e.clock.tick()
	board, err := f.HostBoardByCode(ctx, uidOnly(modUser), show.Code)
	if err != nil {
		t.Fatal(err)
	}
	if board.Role != StaffRoleModerator || len(board.Queue) != 3 || board.Queue[0].ID != q1 || board.Queue[1].ID != q2 || board.Queue[2].ID != q3 ||
		board.Queue[0].Text != "First?" || board.Queue[0].Name != "Viewer" || board.QueueMore || board.Header.Code != show.Code ||
		board.Header.Title != "Studio Q&A" || board.State != dbo4askstage.StampScheduled || board.Submissions != dbo4askstage.SubmissionsOpen ||
		board.Mode != dbo4askstage.ModeListen || board.StampID != show.StampID || board.AsOf != e.clock.t {
		t.Fatalf("board = %+v", board)
	}

	step := func(name string, run func(Caller, QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error), c Caller, q, want string) {
		t.Helper()
		e.clock.tick()
		got, err := run(uidOnly(c), QuestionByCodeRequest{Code: show.Code, QuestionID: q})
		if err != nil || got.Status != want {
			t.Fatalf("%s = %+v, %v; want %s", name, got, err, want)
		}
	}
	bind := func(fn func(context.Context, Caller, QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error)) func(Caller, QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error) {
		return func(c Caller, r QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error) { return fn(ctx, c, r) }
	}
	step("approve", bind(f.ApproveQuestionByCode), modUser, q1, dbo4askstage.QuestionApproved)
	step("reject", bind(f.RejectQuestionByCode), modUser, q2, dbo4askstage.QuestionRejected)
	step("present", bind(f.PresentQuestionByCode), hostUser, q1, dbo4askstage.QuestionPresenting)
	step("finish", bind(f.FinishQuestionByCode), organiser, q1, dbo4askstage.QuestionFinished)
	step("hide", bind(f.HideQuestionByCode), modUser, q1, dbo4askstage.QuestionHidden)
	step("withdraw", bind(f.RemoveOwnQuestionByCode), viewer1, q3, dbo4askstage.QuestionWithdrawn)
	if q := e.question(q3); q.Text != dbo4askstage.RemovedText {
		t.Fatalf("withdrawn question %+v", q)
	}

	e.clock.tick()
	c, err := f.SetSubmissionsByCode(ctx, uidOnly(hostUser), SetSubmissionsByCodeRequest{Code: show.Code, Rev: e.rev(), Submissions: dbo4askstage.SubmissionsPaused})
	if err != nil || c.Submissions != dbo4askstage.SubmissionsPaused {
		t.Fatalf("pause = %+v, %v", c, err)
	}

	e.goLive()
	e.clock.tick()
	state, err := f.EndShowByCode(ctx, uidOnly(organiser), show.Code)
	if err != nil || state != dbo4askstage.StampEnding {
		t.Fatalf("end = %q, %v", state, err)
	}
	e.clock.tick()
	board, err = f.HostBoardByCode(ctx, uidOnly(hostUser), show.Code)
	if err != nil || board.Role != StaffRoleHost || board.State != dbo4askstage.StampEnding || len(board.Queue) != 0 {
		t.Fatalf("board after End = %+v, %v", board, err)
	}
	e.clock.t = e.clock.t.Add(countWait)
	if _, err := f.CountUsage(ctx, testShow); err != nil {
		t.Fatal(err)
	}
	if state, err := f.EndShowByCode(ctx, uidOnly(hostUser), show.Code); err != nil || state != dbo4askstage.StampEnded {
		t.Fatalf("end after the count = %q, %v", state, err)
	}
}

// Sign-in is checked first, then the request's form, then the code, then the
// Space roles: nothing is read for a request that is refused earlier.
func TestByCode_RefusalOrder(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	valid := "q_" + strings.Repeat("A", 18)
	ports := defaultSpaceRoles()
	noRead := &faultyDB{inner: e.db, failAt: 1}
	f := newFacade(noRead, Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: existingHappening(), SpaceRoles: ports})
	steps := map[string]func(Caller, QuestionByCodeRequest) error{
		"approve": func(c Caller, r QuestionByCodeRequest) error {
			_, err := f.ApproveQuestionByCode(ctx, c, r)
			return err
		},
		"reject": func(c Caller, r QuestionByCodeRequest) error { _, err := f.RejectQuestionByCode(ctx, c, r); return err },
		"hide":   func(c Caller, r QuestionByCodeRequest) error { _, err := f.HideQuestionByCode(ctx, c, r); return err },
		"present": func(c Caller, r QuestionByCodeRequest) error {
			_, err := f.PresentQuestionByCode(ctx, c, r)
			return err
		},
		"finish": func(c Caller, r QuestionByCodeRequest) error { _, err := f.FinishQuestionByCode(ctx, c, r); return err },
		"withdraw": func(c Caller, r QuestionByCodeRequest) error {
			_, err := f.RemoveOwnQuestionByCode(ctx, c, r)
			return err
		},
		"vote": func(c Caller, r QuestionByCodeRequest) error {
			_, err := f.VoteByCode(ctx, c, VoteByCodeRequest(r))
			return err
		},
	}
	for name, run := range steps {
		wantErr(t, run(Caller{}, QuestionByCodeRequest{Code: "bad", QuestionID: "bad"}), ErrUnauthenticated)
		for _, bad := range []string{"", "q_x", "x_" + strings.Repeat("A", 18), "q_" + strings.Repeat("A", 17) + "/", "q_" + strings.Repeat("A", 19)} {
			if err := run(viewer1, QuestionByCodeRequest{Code: "bad", QuestionID: bad}); !errors.Is(err, ErrBadRequest) {
				t.Fatalf("%s with question ID %q: %v", name, bad, err)
			}
		}
		wantErr(t, run(viewer1, QuestionByCodeRequest{Code: "bad", QuestionID: valid}), ErrShowNotFound) // no read: the form is wrong
	}
	_, err := f.SetSubmissionsByCode(ctx, Caller{}, SetSubmissionsByCodeRequest{Code: "bad", Rev: e.rev(), Submissions: "open"})
	wantErr(t, err, ErrUnauthenticated)
	_, err = f.SetSubmissionsByCode(ctx, viewer1, SetSubmissionsByCodeRequest{Code: "bad", Submissions: "later"})
	wantErr(t, err, ErrBadRequest)
	_, err = f.SetSubmissionsByCode(ctx, viewer1, SetSubmissionsByCodeRequest{Code: "bad", Rev: e.rev(), Submissions: "open"})
	wantErr(t, err, ErrShowNotFound)
	_, err = f.EndShowByCode(ctx, Caller{}, "bad")
	wantErr(t, err, ErrUnauthenticated)
	_, err = f.EndShowByCode(ctx, viewer1, "bad")
	wantErr(t, err, ErrShowNotFound)
	_, err = f.HostBoardByCode(ctx, Caller{}, "bad")
	wantErr(t, err, ErrUnauthenticated)
	_, err = f.HostBoardByCode(ctx, viewer1, "bad")
	wantErr(t, err, ErrShowNotFound)
	for _, req := range []SubmitByCodeRequest{
		{Code: "bad", Text: "T?", DisplayName: "V"},
		{Code: "bad", RequestID: strings.Repeat("r", MaxRequestIDBytes+1), Text: "T?", DisplayName: "V"},
		{Code: "bad", RequestID: "r", Text: strings.Repeat("x", 301), DisplayName: "V"},
		{Code: "bad", RequestID: "r", Text: "T?", DisplayName: " "},
	} {
		_, err = f.SubmitQuestionByCode(ctx, viewer1, req)
		wantErr(t, err, ErrBadRequest)
	}
	if noRead.ops != 0 || ports.calls != 0 {
		t.Fatalf("refused requests read %d records and %d Space roles", noRead.ops, ports.calls)
	}
	// The longest request ID is taken.
	f = e.byCode(ports)
	e.clock.tick()
	if _, err := f.SubmitQuestionByCode(ctx, viewer1, SubmitByCodeRequest{Code: show.Code, RequestID: strings.Repeat("r", MaxRequestIDBytes), Text: "T?", DisplayName: "V"}); err != nil {
		t.Fatal(err)
	}
	// The step's own refusal comes back: End before the show went live.
	e.clock.tick()
	_, err = f.EndShowByCode(ctx, uidOnly(organiser), show.Code)
	wantErr(t, err, ErrShowNotStarted)
	// A failing Space roles port fails the step, and a known code is looked up first.
	ports.err = errFault
	e.clock.tick()
	_, err = f.ApproveQuestionByCode(ctx, uidOnly(modUser), QuestionByCodeRequest{Code: show.Code, QuestionID: valid})
	wantErr(t, err, errFault)
	_, err = f.EndShowByCode(ctx, uidOnly(organiser), show.Code)
	wantErr(t, err, errFault)
	_, err = f.SetSubmissionsByCode(ctx, uidOnly(organiser), SetSubmissionsByCodeRequest{Code: show.Code, Rev: e.rev(), Submissions: "paused"})
	wantErr(t, err, errFault)
	_, err = f.HostBoardByCode(ctx, uidOnly(organiser), show.Code)
	wantErr(t, err, errFault)
	if ports.calls != 5 {
		t.Fatalf("Space roles asked %d times", ports.calls)
	}
}

// The roles come from the port for the resolved show's Space; whatever Space
// roles the caller carried are replaced. Without a port they are kept.
func TestByCode_SpaceRolesComeFromThePort(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	q := e.submitAs(viewer1, "r1", "Mine?")
	ports := defaultSpaceRoles()
	f := e.byCode(ports)
	e.clock.tick()
	// An owner of the show's Space by its own claim, not by the port: refused.
	_, err := f.ApproveQuestionByCode(ctx, Caller{UserID: "u_claims", SpaceID: testShow.SpaceID, SpaceRoles: []string{SpaceRoleOwner}}, QuestionByCodeRequest{Code: show.Code, QuestionID: q})
	wantErr(t, err, ErrForbidden)
	// A moderator without the contributor role (the port gives none): refused.
	delete(ports.roles, modUser.UserID)
	_, err = f.ApproveQuestionByCode(ctx, uidOnly(modUser), QuestionByCodeRequest{Code: show.Code, QuestionID: q})
	wantErr(t, err, ErrForbidden)
	// Without a port the caller's own roles stand (a host that fills them).
	f = newFacade(e.db, Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: existingHappening()})
	got, err := f.ApproveQuestionByCode(ctx, organiser, QuestionByCodeRequest{Code: show.Code, QuestionID: q})
	if err != nil || got.Status != dbo4askstage.QuestionApproved {
		t.Fatalf("approve = %+v, %v", got, err)
	}
	e.clock.tick()
	_, err = f.HostBoardByCode(ctx, uidOnly(organiser), show.Code)
	wantErr(t, err, ErrForbidden)
}

// seedWaiting writes n waiting questions directly, the newest first, so the
// board's order cannot come from the order the records were written in.
func (e *env) seedWaiting(n int) []string {
	e.t.Helper()
	ids := make([]string, n)
	for i := range n {
		id := questionID("u_seed", fmt.Sprint(i))
		ids[i] = id
		at := e.clock.t.Add(time.Duration(i) * time.Second)
		e.setRecord(questionKey(id), &dbo4askstage.QuestionDbo{Text: fmt.Sprint("Q", i), Author: dbo4askstage.Author{UserID: "u_seed", DisplayName: "Seed"},
			Status: dbo4askstage.QuestionPending, SubmittedAt: at})
	}
	// Decided questions are not in the queue.
	e.setRecord(questionKey(questionID("u_seed", "decided")), &dbo4askstage.QuestionDbo{Text: "D", Status: dbo4askstage.QuestionRejected, SubmittedAt: e.clock.t.Add(-time.Hour)})
	e.setRecord(questionKey(questionID("u_seed", "withdrawn")), &dbo4askstage.QuestionDbo{Text: dbo4askstage.RemovedText, Status: dbo4askstage.QuestionWithdrawn, SubmittedAt: e.clock.t.Add(-time.Hour)})
	return ids
}

func TestHostBoard_TheQueue(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	f := e.byCode(defaultSpaceRoles())
	for _, n := range []int{0, HostBoardQueueMax, HostBoardQueueMax + 2} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			e := newEnv(t)
			show := e.createShow()
			ids := e.seedWaiting(n)
			board, err := e.byCode(defaultSpaceRoles()).HostBoardByCode(ctx, uidOnly(hostUser), show.Code)
			if err != nil {
				t.Fatal(err)
			}
			want := min(n, HostBoardQueueMax)
			if len(board.Queue) != want || board.QueueMore != (n > HostBoardQueueMax) || board.Queue == nil {
				t.Fatalf("queue of %d, more %t", len(board.Queue), board.QueueMore)
			}
			for i, w := range board.Queue {
				if w.ID != ids[i] || w.Text != fmt.Sprint("Q", i) || w.Name != "Seed" || !w.SubmittedAt.Equal(e.clock.t.Add(time.Duration(i)*time.Second)) {
					t.Fatalf("entry %d = %+v, want %s", i, w, ids[i])
				}
			}
		})
	}
	// The labels and the question on air come from open, in the same read.
	q := e.submitAs(viewer1, "on air", "On air?")
	e.approve(q)
	e.clock.tick()
	if _, err := f.PresentQuestionByCode(ctx, uidOnly(hostUser), QuestionByCodeRequest{Code: show.Code, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	board, err := f.HostBoardByCode(ctx, uidOnly(organiser), show.Code)
	o := e.open()
	if err != nil || board.Role != StaffRoleHost || board.Current != q || board.V != o.V || board.RemovedAt != o.RemovedAt || o.V != 2 {
		t.Fatalf("board = %+v, %v; open v %d", board, err, o.V)
	}
}

func TestHostBoard_RolesAndPorts(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	ports := defaultSpaceRoles()
	f := e.byCode(ports)
	for _, c := range []Caller{viewer1, {UserID: "u_member"}} {
		_, err := f.HostBoardByCode(ctx, uidOnly(c), show.Code)
		wantErr(t, err, ErrForbidden)
	}
	ports.roles["u_member"] = []string{SpaceRoleContributor} // a Space member with no show role
	_, err := f.HostBoardByCode(ctx, Caller{UserID: "u_member"}, show.Code)
	wantErr(t, err, ErrForbidden)
	// A failing participant roles port fails the read.
	f = newFacade(e.db, Options{Now: e.clock.now, Roles: fakeRoles{err: errFault}, Happenings: existingHappening(), SpaceRoles: ports})
	_, err = f.HostBoardByCode(ctx, uidOnly(modUser), show.Code)
	wantErr(t, err, errFault)
	// A fault in the host check is not taken for a refusal: no moderator
	// board when the same port would answer the moderator role next.
	f = newFacade(e.db, Options{Now: e.clock.now, Roles: &firstCallFails{}, Happenings: existingHappening(), SpaceRoles: ports})
	_, err = f.HostBoardByCode(ctx, uidOnly(modUser), show.Code)
	wantErr(t, err, errFault)
	// The moderator check fails after the host check is refused.
	f = newFacade(e.db, Options{Now: e.clock.now, Roles: &secondCallFails{}, Happenings: existingHappening(), SpaceRoles: ports})
	_, err = f.HostBoardByCode(ctx, uidOnly(modUser), show.Code)
	wantErr(t, err, errFault)
	// The header: the title is the show's (M-4); a failing happening port
	// fails the read; a missing happening leaves the start blank.
	f = newFacade(e.db, Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: fakeHappenings{err: errFault}, SpaceRoles: ports})
	_, err = f.HostBoardByCode(ctx, uidOnly(hostUser), show.Code)
	wantErr(t, err, errFault)
	start := time.Date(2026, 11, 20, 19, 0, 0, 0, time.UTC)
	for _, h := range []Happenings{fakeHappenings{}, nil, fakeHappenings{brief: &calendariusmodels.HappeningBrief{Title: "T", Start: start}}} {
		f = newFacade(e.db, Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: h, SpaceRoles: ports})
		board, err := f.HostBoardByCode(ctx, uidOnly(hostUser), show.Code)
		want := LiveHeader{Code: show.Code, Title: "Studio Q&A"}
		if b, ok := h.(fakeHappenings); ok && b.brief != nil {
			want.Start = start // the entry's title "T" is not the show's
		}
		if err != nil || !reflect.DeepEqual(board.Header, want) {
			t.Fatalf("header = %+v, %v; want %+v", board.Header, err, want)
		}
	}
}

// firstCallFails fails on its first call and then answers the moderator role.
type firstCallFails struct{ calls int }

func (r *firstCallFails) ParticipantRoles(context.Context, coretypes.SpaceID, string, string) ([]string, error) {
	r.calls++
	if r.calls == 1 {
		return nil, errFault
	}
	return []string{ParticipantRoleModerator}, nil
}

// secondCallFails answers host roles for nobody, and fails on its second call.
type secondCallFails struct{ calls int }

func (r *secondCallFails) ParticipantRoles(context.Context, coretypes.SpaceID, string, string) ([]string, error) {
	r.calls++
	if r.calls == 2 {
		return nil, errFault
	}
	return nil, nil
}

// A fault at every storage operation of the board read comes back.
func TestHostBoard_EveryStorageFault(t *testing.T) {
	ctx := context.Background()
	for n := 1; ; n++ {
		e := newEnv(t)
		show := e.createShow()
		e.seedWaiting(2)
		db := &faultyDB{inner: e.db, failAt: n}
		f := newFacade(db, Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: existingHappening(), SpaceRoles: defaultSpaceRoles()})
		_, err := f.HostBoardByCode(ctx, uidOnly(hostUser), show.Code)
		if db.ops < n {
			if err != nil {
				t.Fatalf("without a fault: %v", err)
			}
			if n < 5 {
				t.Fatalf("the board made only %d storage operations", db.ops)
			}
			return
		}
		if !errors.Is(err, errFault) {
			t.Fatalf("fault at operation %d: %v", n, err)
		}
	}
}

// A show record missing under a claimed code answers not found.
func TestHostBoard_ShowRecordMissing(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	e.claim("cccccc", "space1/hpGone")
	_, err := newFacade(e.db, Options{Now: e.clock.now, Roles: fakeRoles{roles: map[string][]string{hostUser.UserID: {ParticipantRoleHost}}}}).
		HostBoardByCode(context.Background(), hostUser, "cccccc")
	wantErr(t, err, ErrShowNotFound)
}

func TestValidQuestionID(t *testing.T) {
	if id := questionID("u", "r"); !validQuestionID(id) {
		t.Fatalf("a drawn ID %q is not valid", id)
	}
	for _, id := range []string{"", "q_", "q_" + strings.Repeat("A", 17), "Q_" + strings.Repeat("A", 18), "q_" + strings.Repeat("A", 17) + "-", "q_" + strings.Repeat("é", 9)} {
		if validQuestionID(id) {
			t.Fatalf("%q is valid", id)
		}
	}
}

// The counted usage reaches the host and the organiser, never a moderator,
// and only once it exists.
func TestHostBoard_Usage(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	f := e.byCode(defaultSpaceRoles())
	for _, c := range []Caller{hostUser, organiser, modUser} {
		board, err := f.HostBoardByCode(ctx, uidOnly(c), show.Code)
		if err != nil || board.Usage != nil {
			t.Fatalf("%s before the count: usage %+v, %v", c.UserID, board.Usage, err)
		}
	}
	want := dbo4askstage.ShowUsage{Questions: 5, Approved: 3, Votes: 1023, CallIns: 2, Participants: 7}
	e.update(dal4askstage.NewShowKey(testShow), update.ByFieldName(dbo4askstage.FieldUsage, &want))
	for _, c := range []Caller{hostUser, organiser} {
		board, err := f.HostBoardByCode(ctx, uidOnly(c), show.Code)
		if err != nil || board.Usage == nil || *board.Usage != want {
			t.Fatalf("%s after the count: usage %+v, %v", c.UserID, board.Usage, err)
		}
	}
	board, err := f.HostBoardByCode(ctx, uidOnly(modUser), show.Code)
	if err != nil || board.Usage != nil {
		t.Fatalf("a moderator sees usage %+v, %v", board.Usage, err)
	}
}
