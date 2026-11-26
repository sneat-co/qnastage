package showpurchase

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

var ErrQuoteKeyUnavailable = errors.New("original checkout verification key is unavailable")

// QuoteKeys is scoped by the host to one product and provider environment.
// Retain verification keys while original admitted checkout retries are supported.
type QuoteKeys struct {
	active  string
	secrets map[string][]byte
}

func NewQuoteKeys(active string, secrets map[string][]byte) (*QuoteKeys, error) {
	keys := make(map[string][]byte, len(secrets))
	for id, key := range secrets {
		if id == "" || len(id) > 32 || !channelText(id) || strings.Contains(id, ".") || len(key) < 32 {
			return nil, ErrInvalid
		}
		keys[id] = append([]byte(nil), key...)
	}
	if keys[active] == nil {
		return nil, ErrInvalid
	}
	return &QuoteKeys{active, keys}, nil
}

// Only commitments and public prices are exposed. Operator and payer identities
// and the private request ID are absent from the bearer-visible payload.
type quoteClaims struct {
	Reference *RenewalReference `json:"r,omitempty"`
	Binding   string            `json:"b"`
	Terms     string            `json:"t"`
	Offer     Offer             `json:"o"`
	Expires   int64             `json:"e"`
	// Discount is the signed first-purchase discount; omitted when none, so
	// an undiscounted quote keeps its original token.
	Discount         *FirstDiscount    `json:"d,omitempty"`
	PrivatePackOffer *PrivatePackOffer `json:"p,omitempty"`
}

func requestBinding(scope Scope, locator ChannelLocator, plan, request string) string {
	raw, _ := json.Marshal([]any{scope, locator, plan, request})
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}
func quoteMAC(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("qnastage.purchase.quote.v1\x00"))
	mac.Write([]byte(message))
	return mac.Sum(nil)
}

var tokenEncoding = base64.RawURLEncoding.Strict()

func (k *QuoteKeys) sign(c quoteClaims) string {
	raw, _ := json.Marshal(c)
	message := k.active + "." + tokenEncoding.EncodeToString(raw)
	return message + "." + tokenEncoding.EncodeToString(quoteMAC(k.secrets[k.active], message))
}
func (k *QuoteKeys) verify(token string) (quoteClaims, error) {
	var c quoteClaims
	if len(token) > 2048 {
		return c, ErrInvalid
	}
	p := strings.Split(token, ".")
	if len(p) != 3 {
		return c, ErrInvalid
	}
	key := k.secrets[p[0]]
	if len(key) == 0 {
		return c, ErrQuoteKeyUnavailable
	}
	sig, err := tokenEncoding.DecodeString(p[2])
	if err != nil || !hmac.Equal(sig, quoteMAC(key, p[0]+"."+p[1])) {
		return c, ErrPurchaseQuoteChanged
	}
	raw, err := tokenEncoding.DecodeString(p[1])
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return c, ErrInvalid
	}
	return c, nil
}
