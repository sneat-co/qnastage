package api4qnastage

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// Founding Membership route paths under RoutePrefix (/v0/qnastage/).
const (
	PathFoundingStatus         = "founding/status"
	PathFoundingDirectory      = "founding/directory"
	PathFoundingMe             = "founding/me"
	PathFoundingCheckout       = "founding/checkout"
	PathFoundingTransfer       = "founding/transfer"
	PathFoundingDirectoryOptIn = "founding/directory_opt_in"
	PathFoundingRefund         = "founding/refund"
	PathFoundingExpireOrder    = "founding/expire_order"

	PathAdminFounding           = "admin/founding"
	PathAdminFoundingRelease    = "admin/founding/release_allocation"
	PathAdminFoundingSetStatus  = "admin/founding/set_status"
	PathAdminFoundingOOBPropose = "admin/founding/oob_propose"
	PathAdminFoundingOOBApprove = "admin/founding/oob_approve"
)

// Edge cache policy for high-traffic public campaign status & directory views:
// browsers cache max-age=15s with stale-while-revalidate=30s; Cloudflare caches 15s.
var foundingPublicCache = cachePolicy{
	browser:    "public, max-age=15, stale-while-revalidate=30",
	cdnSeconds: 15,
}

type foundingStatusAnswer struct {
	founding4qnastage.PublicCampaignSummary
	RaisedEurCents   int64          `json:"raisedEurCents"`
	SubscribedPlaces int            `json:"subscribedPlaces"`
	TotalCapacity    int            `json:"totalCapacity"`
	TierSubscribed   map[string]int `json:"tierSubscribed"`
}

type foundingDirectoryEntry struct {
	MembershipID  string `json:"membershipId"`
	CampaignID    string `json:"campaignId"`
	Tier          string `json:"tier"`
	DisplayName   string `json:"displayName"`
	ChannelHandle string `json:"handle,omitempty"`
	ActivatedAt   string `json:"activatedAt"`
}

type foundingDirectoryAnswer struct {
	Members []foundingDirectoryEntry `json:"members"`
}

// foundingMembershipView is the caller-scoped DTO returned by GET founding/me,
// stripping referral attribution, other users' Personal Space IDs, and internal OOB records (FM-G3-NEW-09).
type foundingMembershipView struct {
	MembershipID                string     `json:"membershipId"`
	CampaignID                  string     `json:"campaignId"`
	OfferVersion                string     `json:"offerVersion"`
	Tier                        string     `json:"tier"`
	DiscountBP                  int        `json:"discountBp"`
	Status                      string     `json:"status"`
	Currency                    string     `json:"currency"`
	PayingSpaceID               string     `json:"payingSpaceId,omitempty"`
	QualifyingContributionMinor int64      `json:"qualifyingContributionMinor"`
	InitialPaymentIntentID      string     `json:"initialPaymentIntentId,omitempty"`
	UpgradePaymentIntentIDs     []string   `json:"upgradePaymentIntentIds,omitempty"`
	EurEquivalentCents          int64      `json:"eurEquivalentCents"`
	ActiveDiscountedPeriodKeys  []string   `json:"activeDiscountedPeriodKeys,omitempty"`
	DirectoryOptIn              bool       `json:"directoryOptIn,omitempty"`
	DisplayName                 string     `json:"displayName,omitempty"`
	ChannelHandle               string     `json:"channelHandle,omitempty"`
	ActivatedAt                 time.Time  `json:"activatedAt"`
	TerminatedAt                *time.Time `json:"terminatedAt,omitempty"`
	TerminatedReason            string     `json:"terminatedReason,omitempty"`
	RefundedEurCentsReported    int64      `json:"refundedEurCentsReported,omitempty"`
}

func sanitizeMembershipForCaller(m *dbo4qnastage.FoundingMembershipDbo, callerUID string) *foundingMembershipView {
	if m == nil {
		return nil
	}
	v := &foundingMembershipView{
		MembershipID:                m.MembershipID,
		CampaignID:                  m.CampaignID,
		OfferVersion:                m.OfferVersion,
		Tier:                        m.Tier,
		DiscountBP:                  m.DiscountBP,
		Status:                      m.Status,
		Currency:                    m.Currency,
		QualifyingContributionMinor: m.QualifyingContributionMinor,
		EurEquivalentCents:          m.EurEquivalentCents,
		ActiveDiscountedPeriodKeys:  m.ActiveDiscountedPeriodKeys,
		DirectoryOptIn:              m.DirectoryOptIn,
		DisplayName:                 m.DisplayName,
		ChannelHandle:               m.ChannelHandle,
		ActivatedAt:                 m.ActivatedAt,
		TerminatedAt:                m.TerminatedAt,
		TerminatedReason:            m.TerminatedReason,
		RefundedEurCentsReported:    m.RefundedEurCentsReported,
	}
	if callerUID != "" && callerUID == m.PayerUID {
		v.PayingSpaceID = m.PayingSpaceID
		v.InitialPaymentIntentID = m.InitialPaymentIntentID
		v.UpgradePaymentIntentIDs = m.UpgradePaymentIntentIDs
	}
	return v
}

type foundingMeAnswer struct {
	FoundingSpaceID string                                     `json:"foundingSpaceId,omitempty"`
	Membership      *foundingMembershipView                    `json:"membership,omitempty"`
	BalanceMinor    int64                                      `json:"balanceMinor"`
	Currency        string                                     `json:"currency,omitempty"`
	Terminated      map[string]dbo4qnastage.FoundingTerminatedRef `json:"terminated,omitempty"`
}

type foundingCheckoutBody struct {
	SpaceID        string                                  `json:"spaceId"`
	PayingSpaceID  string                                  `json:"payingSpaceId"`
	CampaignID     string                                  `json:"campaignId"`
	Tier           string                                  `json:"tier"`
	BillingCountry string                                  `json:"billingCountry"`
	Currency       string                                  `json:"currency"`
	Upgrade        bool                                    `json:"upgrade"`
	SuccessURL     string                                  `json:"successUrl"`
	CancelURL      string                                  `json:"cancelUrl"`
	CombinedPlan   *founding4qnastage.FoundingCombinedPlan `json:"combinedPlan"`
}

type foundingCheckoutAnswer struct {
	Order             founding4qnastage.FoundingOrderView `json:"order"`
	CheckoutSessionID string                              `json:"checkoutSessionId,omitempty"`
	CheckoutURL       string                              `json:"checkoutUrl,omitempty"`
}

type foundingTransferBody struct {
	FromSpaceID string `json:"fromSpaceId"`
	ToSpaceID   string `json:"toSpaceId"`
}

type foundingTransferAnswer struct {
	Transferred bool `json:"transferred"`
}

type foundingDirectoryOptInBody struct {
	SpaceID       string `json:"spaceId"`
	OptIn         bool   `json:"optIn"`
	DisplayName   string `json:"displayName"`
	ChannelHandle string `json:"channelHandle"`
}

type foundingDirectoryOptInAnswer struct {
	OptIn bool `json:"optIn"`
}

type foundingRefundBody struct {
	PayingSpaceID   string `json:"payingSpaceId"`
	EntitleSpaceID  string `json:"entitleSpaceId"`
	Currency        string `json:"currency"`
	AmountMinor     int64  `json:"amountMinor"`
	FoundingConsent bool   `json:"foundingConsent"`
	FoundingReason  string `json:"foundingReason"`
	RequestID       string `json:"requestId"`
}

type foundingRefundAnswer struct {
	ActionID string `json:"actionId"`
	Outcome  string `json:"outcome"`
}

type foundingExpireOrderBody struct {
	SpaceID string `json:"spaceId"`
	OrderID string `json:"orderId"`
}

type foundingExpireOrderAnswer struct {
	Expired bool `json:"expired"`
}

type adminReleaseBody struct {
	CampaignID       string `json:"campaignId"`
	Tier             string `json:"tier"`
	AdditionalPlaces int    `json:"additionalPlaces"`
}

type adminSetStatusBody struct {
	CampaignID string `json:"campaignId"`
	Status     string `json:"status"`
}

type adminSetStatusAnswer struct {
	CampaignID string `json:"campaignId"`
	Status     string `json:"status"`
}

type adminOOBProposeBody struct {
	EntitleSpaceID   string `json:"entitleSpaceId"`
	ProposalID       string `json:"proposalId"`
	PaymentIntentID  string `json:"paymentIntentId"`
	AmountMinor      int64  `json:"amountMinor"`
	Currency         string `json:"currency"`
	Reason           string `json:"reason"`
	Reference        string `json:"reference"`
	RefusedRequestID string `json:"refusedRequestId"`
}

type adminOOBApproveBody struct {
	EntitleSpaceID  string `json:"entitleSpaceId"`
	PaymentIntentID string `json:"paymentIntentId"`
	ProposalID      string `json:"proposalId"`
	RequestID       string `json:"requestId"`
}

type adminOOBApproveAnswer struct {
	ActionID string `json:"actionId"`
	Outcome  string `json:"outcome"`
}

func (a *API) foundingRoutes(
	mux *http.ServeMux,
	public func(string, func(http.ResponseWriter, *http.Request, *f.Facade)),
	get func(string, func(http.ResponseWriter, *http.Request, *f.Facade)),
	post func(string, func(http.ResponseWriter, *http.Request, *f.Facade)),
) {
	if a.options.Founding == nil {
		return
	}
	public(PathFoundingStatus, a.foundingStatus)
	public(PathFoundingDirectory, a.foundingDirectory)
	get(PathFoundingMe, a.foundingMe)
	post(PathFoundingCheckout, a.foundingCheckout)
	post(PathFoundingTransfer, a.foundingTransfer)
	post(PathFoundingDirectoryOptIn, a.foundingDirectoryOptIn)
	post(PathFoundingRefund, a.foundingRefund)

	mux.HandleFunc(RoutePrefix+PathFoundingExpireOrder, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, r, methodNotAllowed{allow: http.MethodPost}, perUser)
			return
		}
		if a.options.FoundingExpireSecret == "" || r.Header.Get("X-Qnastage-Task-Secret") != a.options.FoundingExpireSecret {
			writeError(w, r, founding4qnastage.ErrUnauthorized, perUser)
			return
		}
		var body foundingExpireOrderBody
		if err := decodeBody(w, r, &body); err != nil {
			writeError(w, r, err, perUser)
			return
		}
		expired, err := a.options.Founding.ExpireOrder(r.Context(), body.SpaceID, body.OrderID)
		if err != nil {
			writeError(w, r, err, perUser)
			return
		}
		writeJSON(w, http.StatusOK, perUser, foundingExpireOrderAnswer{Expired: expired})
	})

	if a.options.PlatformAdmin == nil {
		return
	}
	mux.HandleFunc(RoutePrefix+PathAdminFounding, a.adminFounding(http.MethodGet, func(ctx context.Context, _ http.ResponseWriter, r *http.Request, _ f.Caller) (any, error) {
		campaignID := r.URL.Query().Get("campaignId")
		if campaignID == "" {
			campaignID = founding4qnastage.DefaultCampaignID
		}
		db, err := a.dbOrNil(ctx)
		if err != nil {
			return nil, err
		}
		return founding4qnastage.GetPublicSummary(ctx, db, campaignID)
	}))
	mux.HandleFunc(RoutePrefix+PathAdminFoundingRelease, a.adminFounding(http.MethodPost, func(ctx context.Context, w http.ResponseWriter, r *http.Request, c f.Caller) (any, error) {
		var body adminReleaseBody
		if err := decodeBody(w, r, &body); err != nil {
			return nil, err
		}
		if body.CampaignID == "" {
			body.CampaignID = founding4qnastage.DefaultCampaignID
		}
		db, err := a.dbOrNil(ctx)
		if err != nil {
			return nil, err
		}
		return founding4qnastage.ReleaseAllocation(ctx, db, body.CampaignID, body.Tier, body.AdditionalPlaces, c.UserID, a.now())
	}))
	mux.HandleFunc(RoutePrefix+PathAdminFoundingSetStatus, a.adminFounding(http.MethodPost, func(ctx context.Context, w http.ResponseWriter, r *http.Request, c f.Caller) (any, error) {
		var body adminSetStatusBody
		if err := decodeBody(w, r, &body); err != nil {
			return nil, err
		}
		if body.CampaignID == "" {
			body.CampaignID = founding4qnastage.DefaultCampaignID
		}
		db, err := a.dbOrNil(ctx)
		if err != nil {
			return nil, err
		}
		if err := founding4qnastage.SetCampaignStatus(ctx, db, body.CampaignID, body.Status, c.UserID, a.now()); err != nil {
			return nil, err
		}
		return adminSetStatusAnswer{CampaignID: body.CampaignID, Status: body.Status}, nil
	}))
	mux.HandleFunc(RoutePrefix+PathAdminFoundingOOBPropose, a.adminFounding(http.MethodPost, func(ctx context.Context, w http.ResponseWriter, r *http.Request, c f.Caller) (any, error) {
		var body adminOOBProposeBody
		if err := decodeBody(w, r, &body); err != nil {
			return nil, err
		}
		return a.options.Founding.ProposeOutOfBandRefund(ctx, body.EntitleSpaceID, founding4qnastage.ProposeOOBRequest{
			ProposalID:       body.ProposalID,
			OperatorUID:      c.UserID,
			PaymentIntentID:  body.PaymentIntentID,
			AmountMinor:      body.AmountMinor,
			Currency:         body.Currency,
			Reason:           body.Reason,
			Reference:        body.Reference,
			RefusedRequestID: body.RefusedRequestID,
		})
	}))
	mux.HandleFunc(RoutePrefix+PathAdminFoundingOOBApprove, a.adminFounding(http.MethodPost, func(ctx context.Context, w http.ResponseWriter, r *http.Request, c f.Caller) (any, error) {
		if a.options.FoundingRunner == nil {
			return nil, errPurchasesUnavailable
		}
		var body adminOOBApproveBody
		if err := decodeBody(w, r, &body); err != nil {
			return nil, err
		}
		mode := "test"
		if a.options.FoundingLive {
			mode = "live"
		}
		actionID := founding4qnastage.HashActionID("oob", body.EntitleSpaceID, body.ProposalID, body.RequestID)
		res, err := a.options.FoundingRunner.RunAction(ctx, exactlyonce.Action{
			ID:      actionID,
			Product: founding4qnastage.ProductID,
			Type:    moneymodule.ActionOutOfBandRefund,
			Refs: map[string]string{
				"pi":            body.PaymentIntentID,
				"mode":          mode,
				"entitle_space": body.EntitleSpaceID,
				"proposal_id":   body.ProposalID,
				// Authenticated four-eyes contract (A.2-7): approver_uid ALWAYS comes from verified Firebase token!
				"approver_uid": c.UserID,
			},
		})
		if err != nil {
			return nil, err
		}
		return adminOOBApproveAnswer{ActionID: actionID, Outcome: string(res.Outcome)}, nil
	}))
}

func (a *API) now() time.Time {
	if a.options.Now != nil {
		return a.options.Now()
	}
	return time.Now()
}

func (a *API) foundingStatus(w http.ResponseWriter, r *http.Request, _ *f.Facade) {
	db, err := a.dbOrNil(r.Context())
	if err != nil {
		writeError(w, r, err, publicNoStore)
		return
	}
	campaignID := strings.TrimSpace(r.URL.Query().Get("campaignId"))
	if campaignID == "" {
		campaignID = founding4qnastage.DefaultCampaignID
	}
	sum, err := founding4qnastage.GetPublicSummary(r.Context(), db, campaignID)
	if err != nil {
		writeError(w, r, err, publicNoStore)
		return
	}
	tierSubscribed := make(map[string]int, len(sum.Tiers))
	subscribedTotal := 0
	totalCap := 0
	for _, tier := range sum.Tiers {
		tierSubscribed[tier.ID] = tier.Sold + tier.Reserved
		subscribedTotal += tier.Sold + tier.Reserved
		totalCap += tier.Allocated
	}
	writeJSON(w, http.StatusOK, foundingPublicCache, foundingStatusAnswer{
		PublicCampaignSummary: sum,
		RaisedEurCents:        sum.NetProgressEurCents,
		SubscribedPlaces:      subscribedTotal,
		TotalCapacity:         totalCap,
		TierSubscribed:        tierSubscribed,
	})
}

func (a *API) foundingDirectory(w http.ResponseWriter, r *http.Request, _ *f.Facade) {
	db, err := a.dbOrNil(r.Context())
	if err != nil {
		writeError(w, r, err, publicNoStore)
		return
	}
	rows, err := founding4qnastage.ListDirectory(r.Context(), db, 200)
	if err != nil {
		writeError(w, r, err, publicNoStore)
		return
	}
	entries := make([]foundingDirectoryEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, foundingDirectoryEntry{
			MembershipID:  row.MembershipID,
			CampaignID:    row.CampaignID,
			Tier:          row.Tier,
			DisplayName:   row.DisplayName,
			ChannelHandle: row.ChannelHandle,
			ActivatedAt:   row.ActivatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		})
	}
	writeJSON(w, http.StatusOK, foundingPublicCache, foundingDirectoryAnswer{Members: entries})
}

func (a *API) foundingMe(w http.ResponseWriter, r *http.Request, _ *f.Facade) {
	r, c, err := caller(w, r)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	db, err := a.dbOrNil(r.Context())
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	requestedSpace := strings.TrimSpace(r.URL.Query().Get("space"))
	var ans foundingMeAnswer
	err = db.RunReadonlyTransaction(r.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		var u dbo4qnastage.UserExtDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey(c.UserID), &u))
		if err != nil && !record.IsNotFound(err) {
			return err
		}
		ans.FoundingSpaceID = u.FoundingSpaceID
		ans.Terminated = u.FoundingTerminated

		lookupSpace := u.FoundingSpaceID
		if lookupSpace == "" && requestedSpace != "" {
			if coretypes.ValidateSpaceID(coretypes.SpaceID(requestedSpace)) != nil {
				return founding4qnastage.ErrInvalid
			}
			if a.options.Founding != nil {
				// Enforce Space membership check when querying explicit Space.
				isOwner := true
				if owners := a.options.SpaceRoles; owners != nil {
					roles, roleErr := owners.SpaceRoles(ctx, c.UserID, coretypes.SpaceID(requestedSpace))
					if roleErr != nil {
						return roleErr
					}
					hasOwner := false
					for _, role := range roles {
						if role == f.SpaceRoleOwner {
							hasOwner = true
							break
						}
					}
					isOwner = hasOwner
				}
				if !isOwner {
					return founding4qnastage.ErrUnauthorized
				}
			}
			lookupSpace = requestedSpace
		}
		if lookupSpace != "" && coretypes.ValidateSpaceID(coretypes.SpaceID(lookupSpace)) == nil {
			var sp dbo4qnastage.SpaceDbo
			err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(lookupSpace)), &sp))
			if err != nil && !record.IsNotFound(err) {
				return err
			}
			if sp.Founding != nil {
				ans.Membership = sanitizeMembershipForCaller(sp.Founding, c.UserID)
				ans.Currency = sp.Founding.Currency
				if c.UserID != "" && c.UserID == sp.Founding.PayerUID {
					payingSpace := sp.Founding.PayingSpaceID
					if payingSpace == "" {
						payingSpace = lookupSpace
					}
					pos, posErr := wallets.CashPositionTx(ctx, tx, payingSpace, founding4qnastage.ProductID, sp.Founding.Currency)
					if posErr == nil {
						ans.BalanceMinor = pos.Balance
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	writeJSON(w, http.StatusOK, perUser, ans)
}

func (a *API) foundingCheckout(w http.ResponseWriter, r *http.Request, _ *f.Facade) {
	r, c, err := caller(w, r)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	var body foundingCheckoutBody
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, r, err, perUser)
		return
	}
	res, err := a.options.Founding.StartCheckout(r.Context(), founding4qnastage.StartCheckoutRequest{
		PayerUID:       c.UserID,
		SpaceID:        body.SpaceID,
		PayingSpaceID:  body.PayingSpaceID,
		CampaignID:     body.CampaignID,
		Tier:           body.Tier,
		BillingCountry: body.BillingCountry,
		Currency:       body.Currency,
		Upgrade:        body.Upgrade,
		SuccessURL:     body.SuccessURL,
		CancelURL:      body.CancelURL,
		CombinedPlan:   body.CombinedPlan,
	})
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	writeJSON(w, http.StatusOK, perUser, foundingCheckoutAnswer{
		Order:             res.Order,
		CheckoutSessionID: res.CheckoutSessionID,
		CheckoutURL:       res.CheckoutURL,
	})
}

func (a *API) foundingTransfer(w http.ResponseWriter, r *http.Request, _ *f.Facade) {
	r, c, err := caller(w, r)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	var body foundingTransferBody
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, r, err, perUser)
		return
	}
	if err := a.options.Founding.TransferToBusinessSpace(r.Context(), founding4qnastage.TransferRequest{
		ActorUID:    c.UserID,
		FromSpaceID: body.FromSpaceID,
		ToSpaceID:   body.ToSpaceID,
	}); err != nil {
		writeError(w, r, err, perUser)
		return
	}
	writeJSON(w, http.StatusOK, perUser, foundingTransferAnswer{Transferred: true})
}

func (a *API) foundingDirectoryOptIn(w http.ResponseWriter, r *http.Request, _ *f.Facade) {
	r, c, err := caller(w, r)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	var body foundingDirectoryOptInBody
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, r, err, perUser)
		return
	}
	if err := a.options.Founding.SetDirectoryOptIn(r.Context(), founding4qnastage.DirectoryOptInRequest{
		ActorUID:      c.UserID,
		SpaceID:       body.SpaceID,
		OptIn:         body.OptIn,
		DisplayName:   body.DisplayName,
		ChannelHandle: body.ChannelHandle,
	}); err != nil {
		writeError(w, r, err, perUser)
		return
	}
	writeJSON(w, http.StatusOK, perUser, foundingDirectoryOptInAnswer{OptIn: body.OptIn})
}

func (a *API) foundingRefund(w http.ResponseWriter, r *http.Request, _ *f.Facade) {
	r, c, err := caller(w, r)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	if a.options.FoundingRunner == nil {
		writeError(w, r, errPurchasesUnavailable, perUser)
		return
	}
	var body foundingRefundBody
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, r, err, perUser)
		return
	}
	if coretypes.ValidateSpaceID(coretypes.SpaceID(body.PayingSpaceID)) != nil || body.RequestID == "" {
		writeError(w, r, founding4qnastage.ErrInvalid, perUser)
		return
	}
	if a.options.SpaceRoles != nil {
		checkSpaces := []string{body.PayingSpaceID}
		if body.EntitleSpaceID != "" && body.EntitleSpaceID != body.PayingSpaceID {
			if coretypes.ValidateSpaceID(coretypes.SpaceID(body.EntitleSpaceID)) != nil {
				writeError(w, r, founding4qnastage.ErrInvalid, perUser)
				return
			}
			checkSpaces = append(checkSpaces, body.EntitleSpaceID)
		}
		for _, sp := range checkSpaces {
			roles, roleErr := a.options.SpaceRoles.SpaceRoles(r.Context(), c.UserID, coretypes.SpaceID(sp))
			if roleErr != nil {
				writeError(w, r, roleErr, perUser)
				return
			}
			isOwner := false
			for _, role := range roles {
				if role == f.SpaceRoleOwner {
					isOwner = true
					break
				}
			}
			if !isOwner {
				writeError(w, r, founding4qnastage.ErrUnauthorized, perUser)
				return
			}
		}
	}
	cur := body.Currency
	if cur == "" {
		cur = "EUR"
	}
	actionID := founding4qnastage.HashActionID("co", body.PayingSpaceID, body.RequestID)
	res, err := a.options.FoundingRunner.RunAction(r.Context(), founding4qnastage.ActionCashOut(
		actionID,
		body.PayingSpaceID,
		cur,
		a.options.FoundingLive,
		body.AmountMinor,
		body.FoundingConsent,
		body.FoundingReason,
		body.EntitleSpaceID,
		c.UserID,
	))
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	writeJSON(w, http.StatusOK, perUser, foundingRefundAnswer{ActionID: actionID, Outcome: string(res.Outcome)})
}

func (a *API) adminFounding(method string, h func(context.Context, http.ResponseWriter, *http.Request, f.Caller) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !checkedOrigin(w, r) {
			return
		}
		if r.Method != method {
			writeError(w, r, methodNotAllowed{allow: method}, perUser)
			return
		}
		if err := a.options.PlatformAdmin(r); err != nil {
			writeError(w, r, adminRefusal(err), perUser)
			return
		}
		r, c, err := caller(w, r)
		if err != nil {
			writeError(w, r, err, perUser)
			return
		}
		answer, err := h(r.Context(), w, r, c)
		if err != nil {
			writeError(w, r, err, perUser)
			return
		}
		writeJSON(w, http.StatusOK, perUser, answer)
	}
}
