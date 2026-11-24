package api4qnastage

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/stretchr/testify/require"
)

// heldProbe answers ListCredits by the question asked, as Paymentus does.
type heldProbe struct {
	boardCreditProbe
	pages map[string][]p.AudienceCreditPage // by question; a page per call, in order
	calls map[string]int
	err   error
}

func (h *heldProbe) ListCredits(_ context.Context, _ p.CreditBuyer, t p.CreditTarget, _ string) (p.AudienceCreditPage, error) {
	if h.err != nil {
		return p.AudienceCreditPage{}, h.err
	}
	pages := h.pages[t.SubjectID]
	i := h.calls[t.SubjectID]
	h.calls[t.SubjectID]++
	if i >= len(pages) {
		return p.AudienceCreditPage{}, nil
	}
	return pages[i], nil
}

func reservedPage() p.AudienceCreditPage {
	return p.AudienceCreditPage{Lots: []p.AudienceCreditLot{{OrderID: "lot1", ReservationState: "reserved", RequestID: "r1", Units: 3}}}
}

// hiddenEnv: a show with two hidden questions and one shown, a signed-in outsider as buyer.
func hiddenEnv(t *testing.T, h *heldProbe) (*env, []string) {
	e := newEnv(t)
	o := options(e.clock, 2)
	o.TestAudienceCredits = h
	o.FullSignIn = func(tok *sneatauth.Token) bool { return tok.UID == uidOutsider }
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	ids := []string{e.approved("h-one"), e.approved("h-two"), e.approved("h-shown")}
	for _, id := range ids[:2] {
		require.Equal(t, dbo4qnastage.QuestionHidden, e.command(PathHideQuestion, uidModerator, id))
	}
	return e, ids
}

func TestBoostHiddenListsOnlyHeldQuestions(t *testing.T) {
	h := &heldProbe{calls: map[string]int{}}
	e, ids := hiddenEnv(t, h)
	body := func(who string) string {
		return `{"code":"` + e.code + `","expectedUserID":"` + who + `","input":{}}`
	}
	h.pages = map[string][]p.AudienceCreditPage{
		// The first hidden question: a reservation on the second page of lots.
		ids[0]: {{Lots: []p.AudienceCreditLot{{OrderID: "x"}}, Next: "c2"}, reservedPage()},
	}
	w := e.must(http.MethodPost, "question_boost_hidden", uidOutsider, body(uidOutsider))
	require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
	require.JSONEq(t, `{"questions":[{"id":"`+ids[0]+`","n":1}]}`, w.Body.String())
	require.Equal(t, 0, h.calls[ids[2]], "a shown question is never probed")
	// No reservation anywhere: an empty list, never null.
	h.pages, h.calls = nil, map[string]int{}
	require.JSONEq(t, `{"questions":[]}`, e.must(http.MethodPost, "question_boost_hidden", uidOutsider, body(uidOutsider)).Body.String())
	// Lot pages are bounded.
	endless := p.AudienceCreditPage{Next: "more"}
	h.pages = map[string][]p.AudienceCreditPage{ids[0]: {}}
	for range maxHeldCreditPages + 3 {
		h.pages[ids[0]] = append(h.pages[ids[0]], endless)
	}
	h.calls = map[string]int{}
	// ... and running out of them is a failure, never a silent "not held".
	require.GreaterOrEqual(t, e.do(http.MethodPost, "question_boost_hidden", uidOutsider, body(uidOutsider)).Code, 500)
	require.Equal(t, maxHeldCreditPages, h.calls[ids[0]])
	// Authentication and the original account are required.
	require.Equal(t, 401, e.do(http.MethodPost, "question_boost_hidden", "", body(uidOutsider)).Code)
	require.Equal(t, 403, e.do(http.MethodPost, "question_boost_hidden", uidOutsider, body(uidViewerA)).Code)
	require.Equal(t, 403, e.do(http.MethodPost, "question_boost_hidden", uidViewerA, body(uidViewerA)).Code)
	// A failed credit read fails the request.
	h.err = errors.New("credits down")
	require.GreaterOrEqual(t, e.do(http.MethodPost, "question_boost_hidden", uidOutsider, body(uidOutsider)).Code, 500)
}

// boostHiddenScenario records the answer for the contract golden.
func boostHiddenScenario(t *testing.T) []recorded {
	h := &heldProbe{calls: map[string]int{}}
	e, ids := hiddenEnv(t, h)
	h.pages = map[string][]p.AudienceCreditPage{ids[1]: {reservedPage()}}
	body := `{"code":"` + e.code + `","expectedUserID":"` + uidOutsider + `","input":{}}`
	return []recorded{{"question_boost_hidden", e.must(http.MethodPost, "question_boost_hidden", uidOutsider, body)}}
}
