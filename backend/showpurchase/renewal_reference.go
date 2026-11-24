package showpurchase

import (
	"crypto/hmac"
	"encoding/json"
	"strings"
)

// ProviderRenewalReference is signed by QnAStage for the original Stripe
// session/subscription. A later period also identifies its preceding paid
// invoice. No actor contact or monetary secret is stored in provider metadata.
type ProviderRenewalReference struct {
	Channel         RenewalReference `json:"c"`
	PreviousInvoice string           `json:"p,omitempty"`
}
type storedReference struct {
	Binding string `json:"b"`
	ProviderRenewalReference
}

func providerReferenceBinding(mode, account string, o Order) string {
	return commitment([]any{"qnastage.stripe.renewal.reference.1", mode, account, o})
}
func (k *QuoteKeys) SealRenewalReference(mode, account string, o Order, ref ProviderRenewalReference) (string, error) {
	if k == nil || k.active == "" || len(k.secrets[k.active]) < 32 {
		return "", ErrQuoteKeyUnavailable
	}
	if (mode != "test" && mode != "live") || !strings.HasPrefix(account, "acct_") || len(account) <= 5 || o.ID == "" || o.Scope.PayerUserID == "" || o.Scope.SpaceID == "" || !o.Offer.Recurring() || !ref.Channel.Valid() || (ref.PreviousInvoice != "" && !ValidCheckoutRequestID(ref.PreviousInvoice)) {
		return "", ErrInvalid
	}
	raw, _ := json.Marshal(storedReference{providerReferenceBinding(mode, account, o), ref})
	msg := k.active + "." + tokenEncoding.EncodeToString(raw)
	token := msg + "." + tokenEncoding.EncodeToString(quoteMAC(k.secrets[k.active], "stripe-renewal:"+msg))
	if len(token) > 500 {
		return "", ErrInvalid
	}
	return token, nil
}
func (k *QuoteKeys) OpenRenewalReference(mode, account string, o Order, token string) (ProviderRenewalReference, error) {
	var empty ProviderRenewalReference
	p := strings.Split(token, ".")
	if len(token) > 500 || len(p) != 3 {
		return empty, ErrInvalid
	}
	key := k.secrets[p[0]]
	if len(key) == 0 {
		return empty, ErrQuoteKeyUnavailable
	}
	sig, err := tokenEncoding.DecodeString(p[2])
	if err != nil || !hmac.Equal(sig, quoteMAC(key, "stripe-renewal:"+p[0]+"."+p[1])) {
		return empty, ErrConflict
	}
	var source storedReference
	raw, err := tokenEncoding.DecodeString(p[1])
	if err != nil || json.Unmarshal(raw, &source) != nil || source.Binding != providerReferenceBinding(mode, account, o) || !source.Channel.Valid() {
		return empty, ErrConflict
	}
	return source.ProviderRenewalReference, nil
}

// NextRenewalOrderID names one financial order for this period's single
// authorized successor, across retries, price changes and provider restarts.
func NextRenewalOrderID(p Purchase) string {
	return "qnastage_cycle_" + commitment([]any{p.Scope, p.OrderID, p.ID, p.End.UTC()})
}
