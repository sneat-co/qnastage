// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Synthetic consent port. Composition tests in the host use the real Meetingus
// transaction writer; these tests isolate the product's validation and retries.
type callInConsentFake struct {
	state                         CallInConsentState
	readErr, prepareErr, applyErr error
	prepares, applies             int
	nilApply                      bool
}

func (c *callInConsentFake) Read(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (CallInConsentState, error) {
	return c.state, c.readErr
}
func (c *callInConsentFake) PrepareYes(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string, string) (CallInConsentState, func(context.Context, dal.ReadwriteTransaction) error, error) {
	c.prepares++
	if c.nilApply {
		return c.state, nil, c.prepareErr
	}
	return c.state, func(context.Context, dal.ReadwriteTransaction) error { c.applies++; return c.applyErr }, c.prepareErr
}
func callInEnv(t *testing.T) (*env, *callInConsentFake, OfferCallInRequest) {
	t.Helper()
	e := newEnv(t)
	s := e.createShow()
	q := e.submitAs(viewer1, "offer-question", "A private offer?")
	e.approve(q)
	s.Level = &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}
	s.State = dbo4askstage.ShowStateLive
	e.setRecord(dal4askstage.NewShowKey(testShow), s)
	c := &callInConsentFake{state: CallInConsentState{Yes: true, Wording: CallerBroadcastNoticeID}}
	e.f.callInWording = CallerBroadcastNoticeID
	e.f.callInConsents = c
	e.clock.tick()
	return e, c, OfferCallInRequest{Code: s.Code, QuestionID: q, RequestID: "offer-one", Wording: CallerBroadcastNoticeID}
}
func TestCallInOfferAtomicRetryAndPrivateReads(t *testing.T) {
	e, c, req := callInEnv(t)
	ctx := t.Context()
	before := e.snapshot()
	got, err := e.f.OfferCallInByCode(ctx, viewer1, req)
	if err != nil || got == nil || !got.Eligible || got.RequestID != req.RequestID {
		t.Fatal(got, err)
	}
	if c.prepares != 1 || c.applies != 1 {
		t.Fatal(c)
	}
	after := e.snapshot()
	for k, v := range before {
		if k != questionKey(req.QuestionID).String() && k != dal4askstage.NewPersonKey(testShow, viewer1.UserID).String() && after[k] != v {
			t.Fatalf("unrelated record changed: %s", k)
		}
	}
	own, err := e.f.MyCallInByCode(ctx, viewer1, req.Code)
	if err != nil || !reflect.DeepEqual(own.CallIn, got) {
		t.Fatal(own, err)
	}
	offers, err := e.f.CallInOffersByCode(ctx, hostUser, req.Code, "")
	if err != nil || len(offers.Offers) != 1 || offers.Offers[0].QuestionID != req.QuestionID {
		t.Fatal(offers, err)
	}
	c.state.Yes = false
	req.RequestID = "new-retry-id"
	retry, err := e.f.OfferCallInByCode(ctx, viewer1, req)
	if err != nil || retry.Eligible || retry.RequestID != "offer-one" || c.prepares != 1 || c.applies != 1 {
		t.Fatal(retry, err, c)
	}
	if !reflect.DeepEqual(after, e.snapshot()) {
		t.Fatal("retry restored consent or changed storage")
	}
	for _, change := range []func(){func() { c.state.Yes = true; c.state.Removed = true }, func() { c.state.Removed = false; c.state.Revoked = true }, func() { c.state.Revoked = false; c.state.Wording = "old" }} {
		change()
		offers, err = e.f.CallInOffersByCode(ctx, hostUser, req.Code, "")
		if err != nil || len(offers.Offers) != 0 {
			t.Fatal(offers, err)
		}
	}
}
func TestCallInOfferValidation(t *testing.T) {
	cases := []struct {
		name   string
		modify func(*env, *callInConsentFake, *OfferCallInRequest, *Caller)
		want   error
	}{
		{"signed-out", func(_ *env, _ *callInConsentFake, _ *OfferCallInRequest, c *Caller) { *c = Caller{} }, ErrUnauthenticated},
		{"bad-user", func(_ *env, _ *callInConsentFake, _ *OfferCallInRequest, c *Caller) { c.UserID = "bad/user" }, ErrBadRequest},
		{"bad-question", func(_ *env, _ *callInConsentFake, r *OfferCallInRequest, _ *Caller) { r.QuestionID = "bad" }, ErrBadRequest},
		{"empty-request", func(_ *env, _ *callInConsentFake, r *OfferCallInRequest, _ *Caller) { r.RequestID = "" }, ErrBadRequest},
		{"invalid-wording", func(_ *env, _ *callInConsentFake, r *OfferCallInRequest, _ *Caller) { r.Wording = "bad/version" }, ErrBadRequest},
		{"old-wording", func(_ *env, _ *callInConsentFake, r *OfferCallInRequest, _ *Caller) { r.Wording = "old" }, ErrBadRequest},
		{"old-config-with-agreeing-stale-tab", func(e *env, _ *callInConsentFake, r *OfferCallInRequest, _ *Caller) {
			e.f.callInWording = "synthetic-v1"
			r.Wording = "synthetic-v1"
		}, ErrCallInUnavailable},
		{"unconfigured", func(e *env, _ *callInConsentFake, _ *OfferCallInRequest, _ *Caller) { e.f.callInWording = "" }, ErrCallInUnavailable},
		{"missing-port", func(e *env, _ *callInConsentFake, _ *OfferCallInRequest, _ *Caller) { e.f.callInConsents = nil }, ErrCallInUnavailable},
		{"other-author", func(_ *env, _ *callInConsentFake, _ *OfferCallInRequest, c *Caller) { *c = viewer2 }, ErrQuestionNotFound},
		{"removed", func(_ *env, c *callInConsentFake, _ *OfferCallInRequest, _ *Caller) { c.state.Removed = true }, ErrForbidden},
		{"revoked", func(_ *env, c *callInConsentFake, _ *OfferCallInRequest, _ *Caller) { c.state.Revoked = true }, ErrForbidden},
		{"read-prepare-error", func(_ *env, c *callInConsentFake, _ *OfferCallInRequest, _ *Caller) { c.prepareErr = errFault }, errFault},
		{"apply-error", func(_ *env, c *callInConsentFake, _ *OfferCallInRequest, _ *Caller) { c.applyErr = errFault }, errFault},
		{"no-apply", func(_ *env, c *callInConsentFake, _ *OfferCallInRequest, _ *Caller) { c.nilApply = true }, ErrCallInUnavailable},
		{"pending", func(e *env, _ *callInConsentFake, r *OfferCallInRequest, _ *Caller) {
			q := e.question(r.QuestionID)
			q.Status = dbo4askstage.QuestionPending
			e.setRecord(questionKey(r.QuestionID), q)
		}, ErrInvalidState},
		{"scheduled", func(e *env, _ *callInConsentFake, _ *OfferCallInRequest, _ *Caller) {
			s := readRecord[dbo4askstage.ShowDbo](e.t, e.db, dal4askstage.NewShowKey(testShow))
			s.State = dbo4askstage.ShowStateScheduled
			e.setRecord(dal4askstage.NewShowKey(testShow), s)
		}, ErrInvalidState},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, c, r := callInEnv(t)
			caller := viewer1
			tc.modify(e, c, &r, &caller)
			before := e.snapshot()
			got, err := e.f.OfferCallInByCode(t.Context(), caller, r)
			if !errors.Is(err, tc.want) || got != nil {
				t.Fatal(got, err, tc.want)
			}
			if !reflect.DeepEqual(before, e.snapshot()) {
				t.Fatal("rejected offer wrote")
			}
		})
	}
}
func TestCallInStatusRejectsMalformedPromptFacts(t *testing.T) {
	q := &dbo4askstage.QuestionDbo{CallIn: &dbo4askstage.QuestionCallIn{State: "requested", RequestID: "r"}}
	valid := dbo4askstage.PersonCallIn{QuestionID: "q", State: "requested"}
	cases := []struct {
		name  string
		c     dbo4askstage.PersonCallIn
		valid bool
	}{
		{"new", valid, true},
		{"negative", dbo4askstage.PersonCallIn{QuestionID: "q", State: "requested", Prompts: -1}, false},
		{"too-many", dbo4askstage.PersonCallIn{QuestionID: "q", State: "requested", Prompts: 3}, false},
		{"unknown", dbo4askstage.PersonCallIn{QuestionID: "q", State: "mystery"}, false},
		{"unprompted-accepted", dbo4askstage.PersonCallIn{QuestionID: "q", State: "accepted"}, false},
		{"unexpected-id", dbo4askstage.PersonCallIn{QuestionID: "q", State: "requested", PromptID: "p"}, false},
		{"missing-expiry", dbo4askstage.PersonCallIn{QuestionID: "q", State: "prompted", Prompts: 1, PromptID: "p"}, false},
		{"bad-id", dbo4askstage.PersonCallIn{QuestionID: "q", State: "prompted", Prompts: 1, PromptID: "/", ExpiresAt: time.Now()}, false},
		{"prompted", dbo4askstage.PersonCallIn{QuestionID: "q", State: "prompted", Prompts: 1, PromptID: "p", ExpiresAt: time.Now()}, true},
		{"accepted", dbo4askstage.PersonCallIn{QuestionID: "q", State: "accepted", Prompts: 2, PromptID: "p", ExpiresAt: time.Now()}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := callInStatus("q", q, &dbo4askstage.PersonDbo{CallIn: &tc.c}); (got != nil) != tc.valid {
				t.Fatal(got)
			}
		})
	}
	for _, outcome := range []string{"aired", "airedAfterEnd", "declinedConsent", "expired", "removed", "failed", "unknown"} {
		q.CallIn.Outcome = &outcome
		if got := callInStatus("q", q, &dbo4askstage.PersonDbo{CallIn: &valid}); (got != nil) != (outcome != "unknown") {
			t.Fatal(outcome, got)
		}
	}
}

func TestCallInOfferEveryStorageFaultRollsBack(t *testing.T) {
	for n := 1; n < 20; n++ {
		e, c, r := callInEnv(t)
		before := e.snapshot()
		db := &faultyDB{inner: e.db, failAt: n}
		f := e.facade(db)
		f.callInConsents = c
		f.callInWording = r.Wording
		got, err := f.OfferCallInByCode(t.Context(), viewer1, r)
		if err == nil {
			if got == nil || db.ops >= n {
				t.Fatal(got, db.ops, n)
			}
			return
		}
		if !errors.Is(err, errFault) || got != nil {
			t.Fatal(n, got, err)
		}
		if !reflect.DeepEqual(before, e.snapshot()) {
			t.Fatalf("fault %d left a partial offer", n)
		}
	}
	t.Fatal("fault walk never reached success")
}
func TestCallInQueuePagesPastFilteredRequests(t *testing.T) {
	e, _, req := callInEnv(t)
	// Fifty stale requests precede the genuine offer. Thousands of ordinary
	// questions are not scanned: the query selects requested call-ins only.
	var cursor string
	for i := 0; i < 50; i++ {
		id := fmt.Sprintf("q_%018d", i)
		q := e.question(req.QuestionID)
		q.CallIn = &dbo4askstage.QuestionCallIn{State: "requested", RequestID: "stale"}
		e.setRecord(questionKey(id), q)
		cursor = id
	}
	for i := 100; i < 200; i++ {
		id := fmt.Sprintf("q_%018d", i)
		q := e.question(req.QuestionID)
		e.setRecord(questionKey(id), q)
	}
	if _, err := e.f.OfferCallInByCode(t.Context(), viewer1, req); err != nil {
		t.Fatal(err)
	}
	first, err := e.f.CallInOffersByCode(t.Context(), hostUser, req.Code, "")
	if err != nil || len(first.Offers) != 0 || first.Next != cursor {
		t.Fatal(first, err, cursor)
	}
	next, err := e.f.CallInOffersByCode(t.Context(), hostUser, req.Code, first.Next)
	if err != nil || len(next.Offers) != 1 || next.Next != "" {
		t.Fatal(next, err)
	}
	for _, caller := range []Caller{viewer1, modUser} {
		if got, err := e.f.CallInOffersByCode(t.Context(), caller, req.Code, ""); !errors.Is(err, ErrForbidden) || got != nil {
			t.Fatal(got, err)
		}
	}
}
func TestCallInReplayKeepsPromptStateAndErrors(t *testing.T) {
	e, c, r := callInEnv(t)
	if _, err := e.f.OfferCallInByCode(t.Context(), viewer1, r); err != nil {
		t.Fatal(err)
	}
	p := e.person(viewer1.UserID)
	p.CallIn.State = "prompted"
	p.CallIn.Prompts = 1
	p.CallIn.PromptID = "p1"
	p.CallIn.ExpiresAt = e.clock.now().Add(30 * time.Second)
	e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
	before := e.snapshot()
	got, err := e.f.OfferCallInByCode(t.Context(), viewer1, r)
	if err != nil || got.State != "prompted" || got.Eligible {
		t.Fatal(got, err)
	}
	if !reflect.DeepEqual(before, e.snapshot()) || c.prepares != 1 {
		t.Fatal("replay reset prompts")
	}
	c.readErr = errFault
	if got, err = e.f.OfferCallInByCode(t.Context(), viewer1, r); !errors.Is(err, errFault) || got != nil {
		t.Fatal(got, err)
	}
	c.readErr = nil
	p.CallIn.Prompts = -1
	e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
	if got, err = e.f.OfferCallInByCode(t.Context(), viewer1, r); !errors.Is(err, ErrInvalidState) || got != nil {
		t.Fatal(got, err)
	}
}

func TestCallInReadValidationAndPartialRecords(t *testing.T) {
	for _, op := range []string{"own", "queue"} {
		for _, mode := range []string{"signed-out", "unconfigured", "unknown-code", "bad-cursor", "ended", "empty", "invalid-question", "missing-question", "wrong-author", "consent-error"} {
			t.Run(op+"/"+mode, func(t *testing.T) {
				e, c, r := callInEnv(t)
				caller := viewer1
				after := ""
				if op == "queue" {
					caller = hostUser
				}
				if mode != "empty" {
					if _, err := e.f.OfferCallInByCode(t.Context(), viewer1, r); err != nil {
						t.Fatal(err)
					}
				}
				switch mode {
				case "signed-out":
					caller = Caller{}
				case "unconfigured":
					e.f.callInConsents = nil
				case "unknown-code":
					r.Code = "zzzzzz"
				case "bad-cursor":
					after = "bad"
				case "ended":
					v := e.controls()
					now := e.clock.now()
					v.EndedAt = &now
					e.setRecord(dal4askstage.NewControlsKey(testShow), v)
				case "invalid-question":
					p := e.person(viewer1.UserID)
					p.CallIn.QuestionID = "bad"
					e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
				case "missing-question":
					p := e.person(viewer1.UserID)
					p.CallIn.QuestionID = "q_999999999999999999"
					e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
				case "wrong-author":
					q := e.question(r.QuestionID)
					q.Author.UserID = viewer2.UserID
					e.setRecord(questionKey(r.QuestionID), q)
				case "consent-error":
					c.readErr = errFault
				}
				before := e.snapshot()
				var err error
				if op == "own" {
					_, err = e.f.MyCallInByCode(t.Context(), caller, r.Code)
				} else {
					_, err = e.f.CallInOffersByCode(t.Context(), caller, r.Code, after)
				}
				allow := mode == "empty" || (mode == "bad-cursor" && op == "own") || (op == "queue" && (mode == "invalid-question" || mode == "missing-question" || mode == "wrong-author"))
				if (err == nil) != allow {
					t.Fatalf("unexpected error=%v", err)
				}
				if !reflect.DeepEqual(before, e.snapshot()) {
					t.Fatal("read changed records")
				}
			})
		}
	}
}

type callInROFault struct{ *faultyDB }

func (d callInROFault) RunReadonlyTransaction(ctx context.Context, fn dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return d.inner.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return fn(ctx, callInROTx{faultyROTx: faultyROTx{ReadTransaction: tx, d: d.faultyDB}})
	}, opts...)
}

type callInROTx struct{ faultyROTx }

func (tx callInROTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if err := tx.d.hit(); err != nil {
		return nil, err
	}
	return tx.ReadTransaction.ExecuteQueryToRecordsReader(ctx, q)
}
func TestCallInReadsPropagateEveryStorageFault(t *testing.T) {
	for _, op := range []string{"own", "queue"} {
		t.Run(op, func(t *testing.T) {
			for n := 1; n < 20; n++ {
				e, c, r := callInEnv(t)
				if _, err := e.f.OfferCallInByCode(t.Context(), viewer1, r); err != nil {
					t.Fatal(err)
				}
				db := callInROFault{&faultyDB{inner: e.db, failAt: n}}
				f := e.facade(db)
				f.callInConsents = c
				f.callInWording = r.Wording
				var err error
				if op == "own" {
					_, err = f.MyCallInByCode(t.Context(), viewer1, r.Code)
				} else {
					_, err = f.CallInOffersByCode(t.Context(), hostUser, r.Code, "")
				}
				if err == nil {
					return
				}
				if !errors.Is(err, errFault) {
					t.Fatal(n, err)
				}
			}
			t.Fatal("never reached success")
		})
	}
}
func TestCallInMissingPersonAndRateLimit(t *testing.T) {
	e, _, r := callInEnv(t)
	if err := e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, dal4askstage.NewPersonKey(testShow, viewer1.UserID))
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.f.OfferCallInByCode(t.Context(), viewer1, r); !errors.Is(err, ErrInvalidState) {
		t.Fatal(err)
	}
	e, _, r = callInEnv(t)
	var adm admission
	if err := e.f.admit(&adm, viewer1.UserID, "different-action"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.f.OfferCallInByCode(t.Context(), viewer1, r); err == nil {
		t.Fatal("unlimited new offer")
	}
}

func TestCallInQueueOmitsUnusableCanonicalQuestion(t *testing.T) {
	for _, mode := range []string{"hidden", "invalid-author"} {
		t.Run(mode, func(t *testing.T) {
			e, _, r := callInEnv(t)
			if _, err := e.f.OfferCallInByCode(t.Context(), viewer1, r); err != nil {
				t.Fatal(err)
			}
			q := e.question(r.QuestionID)
			if mode == "hidden" {
				q.Status = dbo4askstage.QuestionHidden
			} else {
				q.Author.UserID = "bad/user"
			}
			e.setRecord(questionKey(r.QuestionID), q)
			answer, err := e.f.CallInOffersByCode(t.Context(), hostUser, r.Code, "")
			if err != nil || len(answer.Offers) != 0 {
				t.Fatal(answer, err)
			}
		})
	}
}
