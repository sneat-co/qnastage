package founding4qnastage

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/capabilities"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type fmFaultDB struct {
	dal.DB
	gets        int
	getErrAt    int
	getErr      error
	sets        int
	setErrAt    int
	setErr      error
	inserts     int
	insertErrAt int
	insertErr   error
	deletes       int
	deleteErrAt   int
	deleteErr     error
	getMultis     int
	getMultiErrAt int
	getMultiErr   error
	queryErr      error
}

func (d *fmFaultDB) resetErrs() {
	d.gets, d.getErrAt, d.getErr = 0, 0, nil
	d.sets, d.setErrAt, d.setErr = 0, 0, nil
	d.inserts, d.insertErrAt, d.insertErr = 0, 0, nil
	d.deletes, d.deleteErrAt, d.deleteErr = 0, 0, nil
	d.getMultis, d.getMultiErrAt, d.getMultiErr = 0, 0, nil
	d.queryErr = nil
}

func (d *fmFaultDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, opts ...dal.TransactionOption) error {
	d.gets, d.sets, d.inserts, d.deletes = 0, 0, 0, 0
	return d.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, &fmFaultTx{ReadTransaction: tx, parent: d})
	}, opts...)
}

func (d *fmFaultDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	d.gets, d.sets, d.inserts, d.deletes = 0, 0, 0, 0
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, &fmFaultRWTx{ReadwriteTransaction: tx, parent: d})
	}, opts...)
}

func (d *fmFaultDB) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	return d.DB.ExecuteQueryToRecordsReader(ctx, q)
}

type fmFaultTx struct {
	dal.ReadTransaction
	parent *fmFaultDB
}

func (t *fmFaultTx) Get(ctx context.Context, r record.Record) error {
	t.parent.gets++
	if t.parent.getErr != nil && (t.parent.getErrAt == 0 || t.parent.gets == t.parent.getErrAt) {
		return t.parent.getErr
	}
	return t.ReadTransaction.Get(ctx, r)
}

func (t *fmFaultTx) GetMulti(ctx context.Context, rs []record.Record) error {
	t.parent.getMultis++
	if t.parent.getMultiErr != nil && (t.parent.getMultiErrAt == 0 || t.parent.getMultis == t.parent.getMultiErrAt) {
		return t.parent.getMultiErr
	}
	return t.ReadTransaction.GetMulti(ctx, rs)
}

func (t *fmFaultTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if t.parent.queryErr != nil {
		return nil, t.parent.queryErr
	}
	return t.ReadTransaction.ExecuteQueryToRecordsReader(ctx, q)
}

type fmFaultRWTx struct {
	dal.ReadwriteTransaction
	parent *fmFaultDB
}

func (t *fmFaultRWTx) Get(ctx context.Context, r record.Record) error {
	t.parent.gets++
	if t.parent.getErr != nil && (t.parent.getErrAt == 0 || t.parent.gets == t.parent.getErrAt) {
		return t.parent.getErr
	}
	return t.ReadwriteTransaction.Get(ctx, r)
}

func (t *fmFaultRWTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if t.parent.queryErr != nil {
		return nil, t.parent.queryErr
	}
	return t.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, q)
}

func (t *fmFaultRWTx) Set(ctx context.Context, r record.Record) error {
	t.parent.sets++
	if t.parent.setErr != nil && (t.parent.setErrAt == 0 || t.parent.sets == t.parent.setErrAt) {
		return t.parent.setErr
	}
	return t.ReadwriteTransaction.Set(ctx, r)
}

func (t *fmFaultRWTx) Insert(ctx context.Context, r record.Record, opts ...dal.InsertOption) error {
	t.parent.inserts++
	if t.parent.insertErr != nil && (t.parent.insertErrAt == 0 || t.parent.inserts == t.parent.insertErrAt) {
		return t.parent.insertErr
	}
	return t.ReadwriteTransaction.Insert(ctx, r, opts...)
}

func (t *fmFaultRWTx) Delete(ctx context.Context, key *record.Key) error {
	t.parent.deletes++
	if t.parent.deleteErr != nil && (t.parent.deleteErrAt == 0 || t.parent.deletes == t.parent.deleteErrAt) {
		return t.parent.deleteErr
	}
	return t.ReadwriteTransaction.Delete(ctx, key)
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("rand fail") }

type errOwners struct {
	errOnSpace map[string]error
	owners     map[string]bool
}

func (o *errOwners) IsOwner(_ context.Context, uid string, spaceID coretypes.SpaceID) (bool, error) {
	if err, ok := o.errOnSpace[string(spaceID)]; ok {
		return false, err
	}
	return o.owners[uid+"/"+string(spaceID)], nil
}

type errPersonalSpaces struct {
	err   error
	space string
}

func (p errPersonalSpaces) Resolve(context.Context, string) (string, error) {
	if p.err != nil {
		return "", p.err
	}
	return p.space, nil
}

type errActiveShows struct {
	err     error
	pending bool
}

func (a errActiveShows) HasPendingShows(context.Context, dal.ReadTransaction, string) (bool, error) {
	return a.pending, a.err
}

type errScheduler struct {
	err error
}

func (s errScheduler) ScheduleOrderExpiry(context.Context, string, string, time.Time) error {
	return s.err
}

type errCheckoutClient struct {
	ensureErr error
	createErr error
	onCreate  func()
}

func (c errCheckoutClient) EnsureProductPayerCustomer(context.Context, string, string, string) (string, error) {
	if c.ensureErr != nil {
		return "", c.ensureErr
	}
	return "cus_err_test", nil
}

func (c errCheckoutClient) CreateCheckoutSession(context.Context, stripeplumbing.CheckoutSessionRequest) (stripeplumbing.CheckoutSession, error) {
	if c.createErr != nil {
		return stripeplumbing.CheckoutSession{}, c.createErr
	}
	if c.onCreate != nil {
		c.onCreate()
	}
	return stripeplumbing.CheckoutSession{ID: "cs_ok", URL: "https://askstage.tv/ok"}, nil
}

func TestTypesAndPricingFullCoverage(t *testing.T) {
	ctx := t.Context()
	require.Equal(t, 0, TierRank("unknown"))
	ok, err := SpaceOwnerFunc(func(context.Context, string, coretypes.SpaceID) (bool, error) { return true, nil }).IsOwner(ctx, "u1", "sp1")
	require.NoError(t, err)
	require.True(t, ok)

	origReader := randReader
	randReader = failingReader{}
	_, err = GenerateID("fo")
	require.Error(t, err)
	randReader = origReader
	var _ io.Reader = rand.Reader

	db := newTestDB()
	fdb := &fmFaultDB{DB: db}

	// Nil tx and invalid showSpaceID.
	_, err = ResolveMemberPrice(ctx, nil, nil, MemberPriceRequest{ShowSpaceID: "sp1"})
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorIs(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := ResolveMemberPrice(ctx, tx, nil, MemberPriceRequest{ShowSpaceID: "bad/id"})
		return err
	}), ErrInvalid)

	solo, err := s.VersionedOffer(s.OfferSoloV1, "monthly")
	require.NoError(t, err)
	owners := &errOwners{owners: map[string]bool{"u1/sp_show": true, "u2/sp_show": true}}

	// Direct space & user fallback error paths.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_own"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "m_own", Tier: "backer", DiscountBP: 2000, Status: StatusActive},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_fallback"), &dbo4qnastage.UserExtDbo{FoundingSpaceID: "sp_mem"}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_self"), &dbo4qnastage.UserExtDbo{FoundingSpaceID: "sp_show"}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_mem"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "m_mem", Tier: "champion", DiscountBP: 5000, Status: StatusTerminatedVoluntaryRefund},
		}))
		return nil
	}))

	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// showSpace get error
		fdb.getErr = errors.New("sp get")
		_, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{ShowSpaceID: "sp_own", PayerUID: "u1", Offer: solo})
		require.Error(t, err)
		fdb.resetErrs()

		// owners error & non-owner on direct space
		owners.errOnSpace = map[string]error{"sp_own": errors.New("own err")}
		_, err = ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{ShowSpaceID: "sp_own", PayerUID: "u1", Offer: solo})
		require.Error(t, err)
		owners.errOnSpace = nil
		qNon, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{ShowSpaceID: "sp_own", PayerUID: "not_owner", Offer: solo})
		require.NoError(t, err)
		require.Empty(t, qNon.MembershipID)

		// userExt get error
		fdb.resetErrs()
		fdb.getErr = errors.New("u get")
		fdb.getErrAt = 2
		_, err = ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{ShowSpaceID: "sp_show", PayerUID: "u_fallback", Offer: solo})
		require.Error(t, err)
		fdb.resetErrs()

		// userExt points to same space -> nil
		qSelf, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{ShowSpaceID: "sp_show", PayerUID: "u_self", Offer: solo})
		require.NoError(t, err)
		require.Empty(t, qSelf.MembershipID)

		// owners error on userExt fallback, non-owner on fallback
		owners.errOnSpace = map[string]error{"sp_show": errors.New("fb own err")}
		_, err = ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{ShowSpaceID: "sp_show", PayerUID: "u_fallback", Offer: solo})
		require.Error(t, err)
		owners.errOnSpace = nil
		qFBNon, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{ShowSpaceID: "sp_show", PayerUID: "u_fallback", Offer: solo})
		require.NoError(t, err)
		require.Empty(t, qFBNon.MembershipID)

		// memberSpace get err & non-active memberSpace
		owners.owners["u_fallback/sp_show"] = true
		fdb.resetErrs()
		fdb.getErr = errors.New("ms get err")
		fdb.getErrAt = 3
		_, err = ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{ShowSpaceID: "sp_show", PayerUID: "u_fallback", Offer: solo})
		require.Error(t, err)
		fdb.resetErrs()

		qInactive, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{ShowSpaceID: "sp_show", PayerUID: "u_fallback", Offer: solo})
		require.NoError(t, err)
		require.Empty(t, qInactive.MembershipID)

		// s.ResolvePrice error via invalid Offer
		_, err = ResolveMemberPrice(ctx, tx, nil, MemberPriceRequest{ShowSpaceID: "sp_own", Offer: s.Offer{}})
		require.Error(t, err)

		// Promo higher than Founding discount -> promo wins cleanly
		qPromo, err := ResolveMemberPrice(ctx, tx, nil, MemberPriceRequest{ShowSpaceID: "sp_own", Offer: solo, PromoDiscountBP: 6000})
		require.NoError(t, err)
		require.Equal(t, s.DiscountSourcePromo, qPromo.AppliedDiscountSource)
		return nil
	}))

	// QuoteFoundingPackDiscount branches
	var nilSvc *Service
	d, err := nilSvc.QuoteFoundingPackDiscount(ctx, s.Scope{SpaceID: "sp_own"}, solo)
	require.NoError(t, err)
	require.Equal(t, 0, d.DiscountCents)

	svc, err := NewService(ServiceConfig{DB: fdb})
	require.NoError(t, err)
	fdb.getErr = errors.New("pack quote err")
	// Use a pack-eligible non-recurring offer (Pack5 v0 is non-recurring, check SelectOffer).
	packOffer, err := s.SelectOffer("pack5", "0")
	require.NoError(t, err)
	if packOffer.DiscountEligible() && !packOffer.Recurring() {
		_, err = svc.QuoteFoundingPackDiscount(ctx, s.Scope{SpaceID: "sp_own"}, packOffer)
		require.Error(t, err)
		fdb.resetErrs()
		// Zero discount when no active membership -> returns zero FirstDiscount.
		d0, err := svc.QuoteFoundingPackDiscount(ctx, s.Scope{SpaceID: "sp_empty"}, packOffer)
		require.NoError(t, err)
		require.Equal(t, 0, d0.DiscountCents)
	} else {
		// Ensure DB-error path is exercised via ResolveMemberPrice already and verify non-eligible solo returns 0.
		fdb.resetErrs()
		dSolo, err := svc.QuoteFoundingPackDiscount(ctx, s.Scope{SpaceID: "sp_own"}, solo)
		require.NoError(t, err)
		require.Equal(t, 0, dSolo.DiscountCents)
	}
}

func TestDirectoryAndTransferFullCoverage(t *testing.T) {
	ctx := t.Context()
	db := newTestDB()
	fdb := &fmFaultDB{DB: db}
	owners := &errOwners{owners: map[string]bool{"u1/sp1": true, "u1/sp2": true, "u1/sp_inactive": true, "u1/sp_pend": true, "u1/sp_oob": true, "u1/sp_ord": true}}
	shows := &errActiveShows{}

	svc, err := NewService(ServiceConfig{DB: fdb, SpaceOwners: owners, ActiveShows: shows, Now: func() time.Time { return t0 }})
	require.NoError(t, err)

	// Directory validation & owner errors
	require.ErrorIs(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{}), ErrInvalid)
	require.ErrorIs(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "u1", SpaceID: "sp1", OptIn: true, DisplayName: "   "}), ErrInvalid)

	owners.errOnSpace = map[string]error{"sp1": errors.New("own err")}
	require.Error(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "u1", SpaceID: "sp1", OptIn: true, DisplayName: "A"}))
	owners.errOnSpace = nil
	require.ErrorIs(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "outsider", SpaceID: "sp1", OptIn: true, DisplayName: "A"}), ErrUnauthorized)

	// NotFound & DB get err
	require.ErrorIs(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "u1", SpaceID: "sp1", OptIn: true, DisplayName: "A"}), ErrNotFound)
	fdb.getErr = errors.New("dir get err")
	require.Error(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "u1", SpaceID: "sp1", OptIn: true, DisplayName: "A"}))
	fdb.resetErrs()

	// Empty space.Founding & non-active OptIn & tx Set/Delete errors
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp2"), &dbo4qnastage.SpaceDbo{}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_inactive"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "m_in", Tier: "backer", PayerUID: "u1", Status: StatusTerminatedVoluntaryRefund},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp1"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "m1", CampaignID: "c1", Tier: "backer", PayerUID: "u1", Status: StatusActive, ActivatedAt: t0},
		}))
		return nil
	}))
	require.ErrorIs(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "u1", SpaceID: "sp2", OptIn: true, DisplayName: "A"}), ErrNotFound)
	require.ErrorIs(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "u1", SpaceID: "sp_inactive", OptIn: true, DisplayName: "A"}), ErrConflict)

	fdb.setErr = errors.New("set dir err")
	require.Error(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "u1", SpaceID: "sp1", OptIn: true, DisplayName: "A"}))
	fdb.resetErrs()
	require.NoError(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "u1", SpaceID: "sp1", OptIn: true, DisplayName: "A"}))

	fdb.deleteErr = errors.New("del dir err")
	require.Error(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{ActorUID: "u1", SpaceID: "sp1", OptIn: false}))
	fdb.resetErrs()

	// ListDirectory errors, sorting tiebreakers, and limit truncation
	_, err = ListDirectory(ctx, nil, 0)
	require.ErrorIs(t, err, ErrInvalid)
	fdb.queryErr = errors.New("dir q err")
	_, err = ListDirectory(ctx, fdb, 0)
	require.Error(t, err)
	fdb.resetErrs()

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		entries := []dbo4qnastage.FoundingDirectoryDbo{
			{MembershipID: "m_z", Tier: "backer", ActivatedAt: t0},
			{MembershipID: "m_a", Tier: "backer", ActivatedAt: t0},
			{MembershipID: "m_early", Tier: "backer", ActivatedAt: t0.Add(-time.Hour)},
			{MembershipID: "m_late", Tier: "backer", ActivatedAt: t0.Add(time.Hour)},
			{MembershipID: "m_champ", Tier: "champion", ActivatedAt: t0.Add(2 * time.Hour)},
		}
		for _, e := range entries {
			_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingDirectoryKey(e.MembershipID), &e))
		}
		return nil
	}))
	rows, err := ListDirectory(ctx, db, 3)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.Equal(t, "m_champ", rows[0].MembershipID)

	// TransferToBusinessSpace error paths
	require.ErrorIs(t, svc.TransferToBusinessSpace(ctx, TransferRequest{}), ErrInvalid)
	owners.errOnSpace = map[string]error{"sp1": errors.New("from own")}
	require.Error(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp2"}))
	owners.errOnSpace = map[string]error{"sp2": errors.New("to own")}
	require.Error(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp2"}))
	owners.errOnSpace = nil
	require.ErrorIs(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "outsider", FromSpaceID: "sp1", ToSpaceID: "sp2"}), ErrUnauthorized)

	require.ErrorIs(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp_missing", ToSpaceID: "sp2"}), ErrUnauthorized)
	owners.owners["u1/sp_missing"] = true
	require.ErrorIs(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp_missing", ToSpaceID: "sp2"}), ErrTransferBlocked)

	fdb.getErr = errors.New("from get err")
	require.Error(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp2"}))
	fdb.gets = 0
	fdb.getErrAt = 2
	require.Error(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp2"}))
	fdb.resetErrs()

	require.ErrorIs(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp_inactive", ToSpaceID: "sp2"}), ErrTransferBlocked)

	shows.err = errors.New("shows err")
	require.Error(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp2"}))
	shows.err = nil
	shows.pending = true
	require.ErrorIs(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp2"}), ErrPendingShowBlocksRefund)
	shows.pending = false

	// OOB proposed, destination occupied, order query err, open order blocking, Set errors
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_oob"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_oob", Tier: "backer", PayerUID: "u1", Status: StatusActive,
				OOBProposals: map[string]dbo4qnastage.FoundingOOBProposalDbo{"p1": {ProposalID: "p1", Status: OOBStatusProposed}},
			},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_dest_full"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "m_dest"},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_ord"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "m_ord", Tier: "backer", PayerUID: "u1", Status: StatusActive},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_ord", "fo_open"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_open", Status: OrderReserved, ExpiresAt: t0.Add(time.Minute),
		}))
		return nil
	}))
	owners.owners["u1/sp_dest_full"] = true
	require.ErrorIs(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp_oob", ToSpaceID: "sp2"}), ErrTransferBlocked)
	require.ErrorIs(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp_dest_full"}), ErrTransferBlocked)
	require.ErrorIs(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp_ord", ToSpaceID: "sp2"}), ErrTransferBlocked)

	fdb.queryErr = errors.New("ord query err")
	require.Error(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp2"}))
	fdb.resetErrs()

	fdb.getErr = errors.New("u get err")
	fdb.getErrAt = 3
	require.Error(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp2"}))
	fdb.resetErrs()

	for _, at := range []int{1, 2} {
		fdb.setErr = errors.New("xfer set err")
		fdb.setErrAt = at
		require.Error(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "sp1", ToSpaceID: "sp2"}))
		fdb.resetErrs()
	}
}

func TestCampaignAndCheckoutFullCoverage(t *testing.T) {
	ctx := t.Context()
	db := newTestDB()
	fdb := &fmFaultDB{DB: db}
	offer := s.DefaultFoundingOffer()

	// InitCampaign validation & DB errors
	require.ErrorIs(t, InitCampaign(ctx, nil, offer, CampaignActive, t0), ErrInvalid)
	badTierOffer := offer
	badTierOffer.Tiers = []s.FoundingTierSpec{{ID: "unknown", ContributionCents: 100, InitialAllocation: 1, DiscountBP: 1000}}
	require.ErrorIs(t, InitCampaign(ctx, db, badTierOffer, CampaignActive, t0), ErrInvalid)

	for _, at := range []int{1, 2} {
		fdb.getErr = errors.New("init get")
		fdb.getErrAt = at
		require.Error(t, InitCampaign(ctx, fdb, offer, CampaignActive, t0))
		fdb.resetErrs()
	}
	for _, at := range []int{1, 2} {
		fdb.insertErr = errors.New("init ins")
		fdb.insertErrAt = at
		require.Error(t, InitCampaign(ctx, fdb, offer, CampaignActive, t0))
		fdb.resetErrs()
	}

	// GetPublicSummary validation & DB errors
	_, err := GetPublicSummary(ctx, nil, "c1")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = GetPublicSummary(ctx, db, offer.CampaignID)
	require.ErrorIs(t, err, ErrNotFound)
	fdb.getErr = errors.New("pub get")
	_, err = GetPublicSummary(ctx, fdb, offer.CampaignID)
	require.Error(t, err)
	fdb.resetErrs()

	require.NoError(t, InitCampaign(ctx, db, offer, CampaignActive, t0))
	fdb.getErr = errors.New("tier get")
	fdb.getErrAt = 2
	_, err = GetPublicSummary(ctx, fdb, offer.CampaignID)
	require.Error(t, err)
	fdb.resetErrs()

	// ReleaseAllocation & SetCampaignStatus & RecomputeProgress errors + RefreshProgressTask
	_, err = ReleaseAllocation(ctx, nil, offer.CampaignID, "backer", 1, "adm", t0)
	require.ErrorIs(t, err, ErrInvalid)
	_, err = ReleaseAllocation(ctx, db, "missing", "backer", 1, "adm", t0)
	require.ErrorIs(t, err, ErrNotFound)
	fdb.getErr = errors.New("rel get")
	_, err = ReleaseAllocation(ctx, fdb, offer.CampaignID, "backer", 1, "adm", t0)
	require.Error(t, err)
	fdb.resetErrs()

	require.ErrorIs(t, SetCampaignStatus(ctx, nil, offer.CampaignID, CampaignPaused, "adm", t0), ErrInvalid)
	require.ErrorIs(t, SetCampaignStatus(ctx, db, "missing", CampaignPaused, "adm", t0), ErrNotFound)
	fdb.getErr = errors.New("stat get")
	require.Error(t, SetCampaignStatus(ctx, fdb, offer.CampaignID, CampaignPaused, "adm", t0))
	fdb.resetErrs()

	_, err = RecomputeProgress(ctx, nil, offer.CampaignID, nil, t0)
	require.ErrorIs(t, err, ErrInvalid)
	_, err = RecomputeProgress(ctx, db, "missing", nil, t0)
	require.ErrorIs(t, err, ErrNotFound)
	fdb.getErr = errors.New("prog get")
	_, err = RecomputeProgress(ctx, fdb, offer.CampaignID, nil, t0)
	require.Error(t, err)
	fdb.getErrAt = 2
	_, err = RecomputeProgress(ctx, fdb, offer.CampaignID, nil, t0)
	require.Error(t, err)
	fdb.resetErrs()

	// Sold fallback + negative clamp + RefreshProgressTask nil nowFn & empty campaign ref
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey(offer.CampaignID, "backer"), &dbo4qnastage.FoundingTierDbo{
			CampaignID: offer.CampaignID, Tier: "backer", Allocated: 200, Sold: 2,
		}))
	}))
	cfgFallback, err := RecomputeProgress(ctx, db, offer.CampaignID, nil, t0)
	require.NoError(t, err)
	require.Equal(t, int64(50000), cfgFallback.NetProgressEurCents)
	cfgNeg, err := RecomputeProgress(ctx, db, offer.CampaignID, map[string]int64{"backer": -100}, t0)
	require.NoError(t, err)
	require.Equal(t, int64(0), cfgNeg.NetProgressEurCents)

	task := RefreshProgressTask(nil)
	q := &memTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: q, Now: func() time.Time { return t0 }})
	require.NoError(t, err)
	reg := stripeevents.NewRegistry()
	enqEmpty := capabilities.OnAction("test_enq_empty_prog", nil, capabilities.HookFuncs(
		func(_ context.Context, _ dal.ReadTransaction, msg capabilities.Message[capabilities.Action, struct{}]) (capabilities.Action, error) {
			return msg.Msg, nil
		},
		func(ctx context.Context, _ dal.ReadwriteTransaction, _ capabilities.Action, d *capabilities.Draft, fx capabilities.Effects) error {
			d.Outcome = "enqueued"
			return fx.Enqueue(ctx, EffectRefreshProgress, 0, map[string]string{})
		},
	))
	prodProg, err := capabilities.NewProduct(capabilities.Spec{
		ID:      ProductID,
		Actions: []capabilities.ActionRoute{enqEmpty},
		Tasks:   []capabilities.Task{task},
	})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prodProg))
	_, err = runner.RunAction(ctx, exactlyonce.Action{ID: HashActionID("act", "empty_prog_1"), Product: ProductID, Type: "test_enq_empty_prog"})
	require.NoError(t, err)
	q.mu.Lock()
	emptyRef := q.tasks[0].Ref
	q.tasks = q.tasks[1:]
	q.mu.Unlock()
	_, err = runner.Run(ctx, emptyRef)
	require.ErrorIs(t, err, ErrInvalid)

	// NewService & StartCheckout validation and fault branches.
	_, err = NewService(ServiceConfig{})
	require.ErrorIs(t, err, ErrInvalid)

	ps := errPersonalSpaces{}
	owners := &errOwners{owners: map[string]bool{"u1/sp1": true, "u1/sp_pers": true, "u1/sp_mem": true, "u_other/sp1": true}}
	sched := errScheduler{}
	cc := errCheckoutClient{}
	svc, err := NewService(ServiceConfig{
		DB: fdb, SpaceOwners: owners, PersonalSpaces: &ps, Checkout: &cc, Scheduler: &sched,
		StripeProducts: StripeProductCatalog{EURProductID: "prod_eur"}, FingerprintSecret: []byte("secret"), Live: false,
	})
	require.NoError(t, err)

	// validateReturnURL branches including invalid URL, userinfo, non-allowed host, http when live=true, http://localhost when live=false
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "://bad", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://user:pass@askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://evil.com/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "http://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "bad/id", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "http://localhost:4200/ok", CancelURL: "http://127.0.0.1:4200/c",
	})
	require.ErrorIs(t, err, ErrInvalid)

	// PersonalSpaces error & mismatch & PayingSpaceID invalid
	ps.err = errors.New("ps err")
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrUnauthorized)
	ps.err = nil
	ps.space = "sp_pers"
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "sp_other", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrUnauthorized)
	ps.space = "bad/pers"
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrInvalid)
	ps.space = "sp_pers"

	// Currency mismatch, live USD disabled, USD missing product ID, bad combined plan
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer", BillingCountry: "IE", Currency: "USD",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrCurrencyMismatch)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer", BillingCountry: "US",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrLiveUSDDisabled)
	svc.cfg.Live = true
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer", BillingCountry: "US",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrLiveUSDDisabled)
	svc.cfg.Live = false
	svc.cfg.StripeProducts.USDProductID = "prod_usd"

	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		CombinedPlan: &FoundingCombinedPlan{OfferVersion: "bad", Plan: "bad"},
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrInvalid)

	// SpaceOwners error & false on entitle + paying space
	owners.errOnSpace = map[string]error{"sp1": errors.New("own err")}
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.Error(t, err)
	owners.errOnSpace = nil
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "nope", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrUnauthorized)
	owners.errOnSpace = map[string]error{"sp_pers": errors.New("pers own err")}
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.Error(t, err)
	owners.errOnSpace = nil
	delete(owners.owners, "u1/sp_pers")
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrUnauthorized)
	owners.owners["u1/sp_pers"] = true

	// GenerateID error during StartCheckout
	origReader := randReader
	randReader = failingReader{}
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.Error(t, err)
	randReader = origReader

	// DB get errors & banned fingerprint & missing tier spec & zero USD spec & upgrade math invalid
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: "missing_camp", Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrNotFound)

	for _, at := range []int{1, 2, 3, 4} {
		fdb.getErr = errors.New("start get err")
		fdb.getErrAt = at
		_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
			PayerUID: "u1", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
			SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
		})
		require.Error(t, err)
		fdb.resetErrs()
	}

	// Banned FP on campaign config & missing tier in cfg & zero contribution
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey("camp_edge"), &dbo4qnastage.FoundingConfigDbo{
			CampaignID: "camp_edge", OfferVersion: offer.OfferVersion, Status: CampaignActive,
			BannedFingerprints: map[string]bool{HashPaymentFingerprint([]byte("secret"), "fp_bad"): true},
			Tiers: []dbo4qnastage.FoundingConfigTier{
				{ID: "backer", Name: "", ContributionEUR: 0, ContributionUSD: 0},
			},
		}))
	}))
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: "camp_edge", Tier: "backer", CardFingerprint: "fp_bad",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrRejoinBlocked)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: "camp_edge", Tier: "champion",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: "camp_edge", Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrInvalid)

	// Rejoin blocked by userExt fingerprint match + stale RecentOrderTimes trim + velocity limit + Upgrade invalid amountMinor<=0
	fpTerm := HashPaymentFingerprint([]byte("secret"), "fp_term")
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_term_fp"), &dbo4qnastage.UserExtDbo{
			FoundingTerminated: map[string]dbo4qnastage.FoundingTerminatedRef{"m_term": {HashedPaymentFingerprints: []string{fpTerm}}},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_badupg"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_bu", CampaignID: offer.CampaignID, OfferVersion: offer.OfferVersion,
				Tier: "backer", Currency: "EUR", Status: StatusActive, QualifyingContributionMinor: 50000, EurEquivalentCents: 50000,
			},
		}))
		return nil
	}))
	owners.owners["u_term_fp/sp1"] = true
	owners.owners["u_term_fp/sp_pers"] = true
	owners.owners["u_seterr/sp1"] = true
	owners.owners["u_seterr/sp_pers"] = true
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u_term_fp", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer", CardFingerprint: "fp_term",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrRejoinBlocked)
	owners.owners["u1/sp_badupg"] = true
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp_badupg", CampaignID: offer.CampaignID, Tier: "believer", Upgrade: true,
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrUpgradeInvalid)

	// tierDoc NotFound, tx.Set error on tier/uKey, Ensure/Create CheckoutSession error + cancelReservation errors
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey("camp_notier"), &dbo4qnastage.FoundingConfigDbo{
			CampaignID: "camp_notier", OfferVersion: offer.OfferVersion, Status: CampaignActive,
			Tiers: []dbo4qnastage.FoundingConfigTier{{ID: "backer", ContributionEUR: 25000, ContributionUSD: 25000}},
		}))
	}))
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: "camp_notier", Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrNotFound)

	for _, at := range []int{1, 2} {
		fdb.setErr = errors.New("start set err")
		fdb.setErrAt = at
		_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
			PayerUID: "u_seterr", SpaceID: "sp1", PayingSpaceID: "sp_pers", CampaignID: offer.CampaignID, Tier: "backer",
			SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
		})
		require.Error(t, err)
		fdb.resetErrs()
	}
	owners.owners["u_cserr/sp1"] = true
	owners.owners["u_cserr/sp_pers"] = true
	cc.ensureErr = errors.New("ensure err")
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u_cserr", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.Error(t, err)
	cc.ensureErr = nil
	cc.createErr = errors.New("create cs err")
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u_cserr", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.Error(t, err)
	cc.createErr = nil

	// attachCheckoutSession & Scheduler errors + CombinedPlan + USD + empty tier Name fallback
	owners.owners["u_ok/sp1"] = true
	owners.owners["u_ok/sp_pers"] = true
	cc.onCreate = func() { fdb.getErr = errors.New("attach get err") }
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u_ok", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer", BillingCountry: "US",
		CombinedPlan: &FoundingCombinedPlan{OfferVersion: s.OfferSoloV1, Plan: "monthly"},
		SuccessURL:   "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	cc.onCreate = nil
	require.Error(t, err)
	fdb.resetErrs()

	sched.err = errors.New("sched err")
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u_ok", SpaceID: "sp1", CampaignID: offer.CampaignID, Tier: "backer", BillingCountry: "US",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.Error(t, err)
	sched.err = nil

	// cancelReservation direct edge cases: missing, DB err, non-reserved, tier err, Set err
	require.NoError(t, svc.cancelReservation(ctx, "sp1", offer.CampaignID, "backer", "missing_ord"))
	fdb.getErr = errors.New("can get err")
	require.Error(t, svc.cancelReservation(ctx, "sp1", offer.CampaignID, "backer", "o1"))
	fdb.resetErrs()
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp1", "fo_settled"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_settled", CampaignID: offer.CampaignID, Tier: "backer", Status: OrderSettled,
		}))
	}))
	require.NoError(t, svc.cancelReservation(ctx, "sp1", offer.CampaignID, "backer", "fo_settled"))

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp1", "fo_res"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_res", CampaignID: offer.CampaignID, Tier: "backer", Status: OrderReserved, ExpiresAt: t0.Add(-time.Minute),
		}))
	}))
	fdb.getErr = errors.New("can tier get")
	fdb.getErrAt = 2
	require.Error(t, svc.cancelReservation(ctx, "sp1", offer.CampaignID, "backer", "fo_res"))
	fdb.resetErrs()
	for _, at := range []int{1, 2} {
		fdb.setErr = errors.New("can set err")
		fdb.setErrAt = at
		require.Error(t, svc.cancelReservation(ctx, "sp1", offer.CampaignID, "backer", "fo_res"))
		fdb.resetErrs()
	}

	// PrepareExpireOrderTx, ApplyExpireOrderTx, ExpireOrder, ScheduleExpiryRoute, ExpireOrderTask
	_, err = svc.ExpireOrder(ctx, "bad/sp", "fo_res")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = svc.ExpireOrder(ctx, "sp1", "missing_exp")
	require.ErrorIs(t, err, ErrNotFound)
	fdb.getErr = errors.New("exp get err")
	_, err = svc.ExpireOrder(ctx, "sp1", "fo_res")
	require.Error(t, err)
	fdb.getErrAt = 2
	_, err = svc.ExpireOrder(ctx, "sp1", "fo_res")
	require.Error(t, err)
	fdb.resetErrs()
	for _, at := range []int{1, 2} {
		fdb.setErr = errors.New("exp set err")
		fdb.setErrAt = at
		_, err = svc.ExpireOrder(ctx, "sp1", "fo_res")
		require.Error(t, err)
		fdb.resetErrs()
	}
	expired, err := svc.ExpireOrder(ctx, "sp1", "fo_res")
	require.NoError(t, err)
	require.True(t, expired)

	// Action/Task registration & execution for ScheduleExpiryRoute & ExpireOrderTask
	regExp := stripeevents.NewRegistry()
	runnerExp, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: q, Now: func() time.Time { return t0 }})
	require.NoError(t, err)
	prodExp, err := capabilities.NewProduct(capabilities.Spec{
		ID:      ProductID,
		Actions: []capabilities.ActionRoute{svc.ScheduleExpiryRoute()},
		Tasks:   []capabilities.Task{svc.ExpireOrderTask()},
	})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: regExp, Runner: runnerExp}, prodExp))
	_, err = runnerExp.RunAction(ctx, ScheduleExpiryAction("bad-space", "ord1", t0))
	require.ErrorIs(t, err, ErrInvalid)
	_, err = runnerExp.RunAction(ctx, ScheduleExpiryAction("sp1", "missing_exp2", t0.Add(-time.Minute)))
	require.NoError(t, err)
	drainTasks(t, ctx, runnerExp, q, 10)
}
