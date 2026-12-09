package founding4qnastage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

func init() {
	if err := wallets.RegisterWalletProducts(wallets.ProductSpec{
		Product:      ProductID,
		Currencies:   []string{"EUR", "USD"},
		TopUpAllowed: true,
	}); err != nil {
		panic(err)
	}
}

var (
	t0        = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	testIDKey = bytes.Repeat([]byte{9}, referral4invitus.MinIDKeyLength)
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type fakeOwners struct {
	owners map[string]bool // key: uid + "/" + spaceID
}

func (o *fakeOwners) grant(uid, spaceID string) {
	if o.owners == nil {
		o.owners = map[string]bool{}
	}
	o.owners[uid+"/"+spaceID] = true
}

func (o *fakeOwners) IsOwner(_ context.Context, uid string, spaceID coretypes.SpaceID) (bool, error) {
	return o.owners[uid+"/"+string(spaceID)], nil
}

type fakeCheckoutClient struct {
	mu       sync.Mutex
	seq      int
	failNext error
	sessions []stripeplumbing.CheckoutSessionRequest
}

func (c *fakeCheckoutClient) EnsureProductPayerCustomer(_ context.Context, scope, product, space string) (string, error) {
	return fmt.Sprintf("cus_%s_%s_%s", scope, product, space), nil
}

func (c *fakeCheckoutClient) CreateCheckoutSession(_ context.Context, req stripeplumbing.CheckoutSessionRequest) (stripeplumbing.CheckoutSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failNext != nil {
		err := c.failNext
		c.failNext = nil
		return stripeplumbing.CheckoutSession{}, err
	}
	c.seq++
	c.sessions = append(c.sessions, req)
	id := fmt.Sprintf("cs_test_%d", c.seq)
	return stripeplumbing.CheckoutSession{ID: id, URL: "https://checkout.stripe.com/pay/" + id}, nil
}

type scheduledExpiry struct {
	spaceID string
	orderID string
	at      time.Time
}

type fakeScheduler struct {
	expiries []scheduledExpiry
}

func (s *fakeScheduler) ScheduleOrderExpiry(_ context.Context, spaceID, orderID string, at time.Time) error {
	s.expiries = append(s.expiries, scheduledExpiry{spaceID: spaceID, orderID: orderID, at: at})
	return nil
}

type fakeActiveShows struct {
	pending map[string]bool
}

func (s *fakeActiveShows) HasPendingShows(_ context.Context, _ dal.ReadTransaction, spaceID string) (bool, error) {
	return s.pending[spaceID], nil
}

type fakeSubWithdrawer struct {
	mu        sync.Mutex
	withdrawn []string
}

func (w *fakeSubWithdrawer) LoadDiscountedApprovalsTx(_ context.Context, _ dal.ReadTransaction, spaceID string) (any, error) {
	return spaceID, nil
}

func (w *fakeSubWithdrawer) ApplyDiscountedApprovalsTx(_ context.Context, _ dal.ReadwriteTransaction, state any) error {
	spaceID, _ := state.(string)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.withdrawn = append(w.withdrawn, spaceID)
	return nil
}

type fakeReferralsStore struct {
	rec referral4invitus.Record
}

func (f fakeReferralsStore) ReadTx(context.Context, dal.ReadSession, string, string) (referral4invitus.Record, error) {
	return f.rec, nil
}
func (fakeReferralsStore) WriteTx(context.Context, dal.ReadwriteTransaction, string, string, referral4invitus.Record) error {
	return nil
}

type fakeSpacesResolver map[string]string

func (m fakeSpacesResolver) Resolve(_ context.Context, uid string) (string, error) {
	return m[uid], nil
}

func makeReferrerRecord(referrerUID string, at time.Time) referral4invitus.Record {
	code := referral4invitus.InviteID(testIDKey, ProductID, referrerUID)
	cand := referral4invitus.Candidate{Kind: referral4invitus.CandidateReferral, Code: code, ReferrerID: referrerUID, At: at, RecordedAt: &at}
	return referral4invitus.Record{FixedAt: at.Add(time.Minute), Fixed: &cand, Candidates: []referral4invitus.Candidate{cand}}
}

type fakeMoneyStripe struct {
	mu       sync.Mutex
	payments map[string]moneymodule.Payment
	refunds  map[string][]moneymodule.Refund
	disputes map[string]moneymodule.DisputeFacts
	seq      int
}

func newFakeMoneyStripe() *fakeMoneyStripe {
	return &fakeMoneyStripe{
		payments: map[string]moneymodule.Payment{},
		refunds:  map[string][]moneymodule.Refund{},
		disputes: map[string]moneymodule.DisputeFacts{},
	}
}

func (s *fakeMoneyStripe) ReadPayment(_ context.Context, _, pi string, _ bool) (moneymodule.Payment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.payments[pi]
	if !ok {
		return moneymodule.Payment{}, fmt.Errorf("payment %s not found", pi)
	}
	return p, nil
}

func (s *fakeMoneyStripe) ListRefunds(_ context.Context, _, pi string, _ bool) ([]moneymodule.Refund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.refunds[pi]), nil
}

func (s *fakeMoneyStripe) ReadRefund(_ context.Context, _, id string, _ bool) (moneymodule.Refund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, list := range s.refunds {
		for _, r := range list {
			if r.ID == id {
				return r, nil
			}
		}
	}
	return moneymodule.Refund{}, fmt.Errorf("refund %s not found", id)
}

func (s *fakeMoneyStripe) CreateRefund(_ context.Context, _ string, _ bool, r moneymodule.NewRefund, _ string) (moneymodule.Refund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	ref := moneymodule.Refund{
		ID:      fmt.Sprintf("re_%d", s.seq),
		Amount:  r.Amount,
		Status:  moneymodule.RefundPending,
		Request: r.Request,
		Reason:  r.Reason,
	}
	s.refunds[r.PaymentIntent] = append(s.refunds[r.PaymentIntent], ref)
	return ref, nil
}

func (s *fakeMoneyStripe) ReadDisputes(_ context.Context, _ string, p moneymodule.Payment) (moneymodule.DisputeFacts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if df, ok := s.disputes[p.ID]; ok {
		return df, nil
	}
	return moneymodule.DisputeFacts{}, nil
}

type memTaskQueue struct {
	mu    sync.Mutex
	seen  map[string]bool
	tasks []exactlyonce.Task
}

func (q *memTaskQueue) Create(_ context.Context, t exactlyonce.Task) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.seen == nil {
		q.seen = map[string]bool{}
	}
	if q.seen[t.Name] {
		return exactlyonce.ErrTaskExists
	}
	q.seen[t.Name] = true
	q.tasks = append(q.tasks, t)
	return nil
}

func (q *memTaskQueue) Exists(_ context.Context, name string) (bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.seen[name], nil
}

type fakeEntitleLegSource struct {
	svc    *Service
	byPI   map[string]string // pi -> entitleSpace
	topUps map[string]moneymodule.Origin
}

func (l *fakeEntitleLegSource) Origin(ctx context.Context, tx dal.ReadTransaction, p moneymodule.Payment) (moneymodule.Origin, error) {
	if o, ok := l.topUps[p.ID]; ok {
		return o, nil
	}
	entitleSpace := EntitlementSpaceFromMetadata(p.Metadata, l.byPI[p.ID])
	o, found, err := OriginLegs(ctx, tx, entitleSpace, p)
	if err != nil {
		return moneymodule.Origin{}, err
	}
	if !found {
		return moneymodule.Origin{}, moneymodule.ErrFundingNotBooked
	}
	return o, nil
}

func newTestDB() dal.DB {
	return sneatcoretesting.NewInMemoryTestDB()
}

func testRegistry(t *testing.T, _ func() time.Time) (*stripeevents.Registry, map[string]bool) {
	t.Helper()
	events := map[string]bool{}
	for _, et := range moneymodule.EventTypes() {
		events[et] = true
	}
	return stripeevents.NewRegistry(), events
}

func drainTasks(t *testing.T, ctx context.Context, runner *exactlyonce.Runner, q *memTaskQueue, limit int) {
	t.Helper()
	for step := 0; step < limit; step++ {
		q.mu.Lock()
		if len(q.tasks) == 0 {
			q.mu.Unlock()
			return
		}
		task := q.tasks[0]
		q.tasks = q.tasks[1:]
		q.mu.Unlock()
		_, err := runner.Run(ctx, task.Ref)
		require.NoError(t, err, "drain task %s", task.Ref.ID())
	}
}

func emitMoneyEvent(t *testing.T, ctx context.Context, disp *stripeevents.Dispatcher, runner *exactlyonce.Runner, q *memTaskQueue, clk *fakeClock, evID, evType, objID, pi, space string) {
	t.Helper()
	clk.Advance(time.Second)
	objKind := "refund"
	status := "succeeded"
	if strings.HasPrefix(evType, "charge.dispute.") {
		objKind = "dispute"
		status = "needs_response"
	} else if evType == "refund.failed" {
		status = moneymodule.RefundFailed
	}
	raw, err := json.Marshal(map[string]any{
		"id":             objID,
		"object":         objKind,
		"payment_intent": pi,
		"status":         status,
		"metadata": map[string]string{
			"product": ProductID,
			"scope":   "test",
			"space":   space,
			"ref":     objID,
		},
	})
	require.NoError(t, err)
	_, err = disp.Dispatch(ctx, stripeevents.Event{
		ID:     HashActionID("evt", evID),
		Type:   evType,
		Object: raw,
	})
	require.NoError(t, err)
	drainTasks(t, ctx, runner, q, 20)
}

var _ moneymodule.Stripe = (*fakeMoneyStripe)(nil)
var _ moneymodule.Disputes = (*fakeMoneyStripe)(nil)
var _ = paymentreversal.ValidPaymentID
