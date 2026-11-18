package showpurchase

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRenewalMetadataStaysBoundToFinancialOwnerAndReference(t *testing.T) {
	key := bytes.Repeat([]byte{'k'}, 32)
	keys, err := NewQuoteKeys("scope", map[string][]byte{"scope": key})
	require.NoError(t, err)
	offer, _ := SelectOffer("weekly", "0")
	order := Order{ID: "orderA", Scope: Scope{"space", "payer"}, Offer: offer}
	ref := ProviderRenewalReference{Channel: RenewalReference{"youtube", "UCaaaaaaaaaaaaaaaaaaaaaa"}, PreviousInvoice: "in_paid"}
	token, err := keys.SealRenewalReference("test", "acct_test", order, ref)
	require.NoError(t, err)
	got, err := keys.OpenRenewalReference("test", "acct_test", order, token)
	require.NoError(t, err)
	require.Equal(t, ref, got)
	_, err = keys.OpenRenewalReference("live", "acct_test", order, token)
	require.ErrorIs(t, err, ErrConflict)
	_, err = keys.OpenRenewalReference("test", "acct_other", order, token)
	require.ErrorIs(t, err, ErrConflict)
	other := order
	other.Offer.PaidCents++
	_, err = keys.OpenRenewalReference("test", "acct_test", other, token)
	require.ErrorIs(t, err, ErrConflict)
	_, err = keys.SealRenewalReference("other", "acct_test", order, ref)
	require.ErrorIs(t, err, ErrInvalid)
	missing := ref
	missing.Channel.ChannelID = "@mutable"
	_, err = keys.SealRenewalReference("test", "acct_test", order, missing)
	require.ErrorIs(t, err, ErrInvalid)
	oversize := ProviderRenewalReference{Channel: RenewalReference{strings.Repeat("p", 100), strings.Repeat("i", 100)}, PreviousInvoice: strings.Repeat("x", 128)}
	_, err = keys.SealRenewalReference("test", "acct_test", order, oversize)
	require.ErrorIs(t, err, ErrInvalid)
	_, err = keys.OpenRenewalReference("test", "acct_test", order, "bad")
	require.ErrorIs(t, err, ErrInvalid)
	parts := strings.Split(token, ".")
	_, err = keys.OpenRenewalReference("test", "acct_test", order, "missing."+parts[1]+"."+parts[2])
	require.ErrorIs(t, err, ErrQuoteKeyUnavailable)
	_, err = keys.OpenRenewalReference("test", "acct_test", order, parts[0]+"."+parts[1]+".bad")
	require.ErrorIs(t, err, ErrConflict)
}
func TestRenewalStateRejectsCorruptOrTransferredDecisions(t *testing.T) {
	offer, _ := SelectOffer("weekly", "0")
	p := Purchase{Settlement: Settlement{Scope: Scope{"s", "payer"}, Offer: offer, End: time.Now().UTC()}}
	require.True(t, p.ValidRenewalState())
	p.NextRenewal = &NextRenewal{}
	require.False(t, p.ValidRenewalState())
	p.RenewalReference = &RenewalReference{"youtube", "@not-canonical"}
	require.False(t, p.ValidRenewalState())
	p.RenewalReference.ChannelID = "UCaaaaaaaaaaaaaaaaaaaaaa"
	require.False(t, p.ValidRenewalState())
	n := p.NextRenewal
	n.PeriodStart = p.End
	n.QuotedRevision = strings.Repeat("a", 64)
	n.Decision = "unknown"
	require.False(t, p.ValidRenewalState())
	n.Decision = RenewalAccepted
	n.AcceptedBy = "someone"
	accepted := p.End.Add(-time.Second)
	n.AcceptedAt = &accepted
	require.False(t, p.ValidRenewalState())
	n.AcceptedBy = "payer"
	require.True(t, p.ValidRenewalState())
	n.Decision = RenewalAwaiting
	require.False(t, p.ValidRenewalState())
	raw, err := json.Marshal(n)
	require.NoError(t, err)
	require.NotEmpty(t, raw)
}
