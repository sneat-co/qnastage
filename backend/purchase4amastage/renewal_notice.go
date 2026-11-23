package purchase4amastage

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	s "github.com/sneat-co/amastage/backend/showpurchase"
)

const RenewalNoticeKind = "renewal"
const RenewalNoticeEvent = "priceChanged"

// RenewalNotice is rendered only for the original buyer. Its fixed action
// opens the existing signed billing route. The link cannot accept an offer.
type RenewalNotice struct {
	PayerID, SubjectID, Title, Body string
}

var noticeRevision = regexp.MustCompile(`^[a-f0-9]{64}$`)

func NewRenewalNotice(scope s.Scope, q s.RenewalQuote) (RenewalNotice, error) {
	if !validScope(scope) || strings.Contains(scope.PayerUserID, "/") || !validID(q.PurchaseID) || q.PeriodStart.IsZero() ||
		q.Decision != s.RenewalAwaiting || q.Currency != "EUR" ||
		q.CurrentAmountMinor == q.AmountMinor || q.CurrentAmountMinor <= 0 || q.AmountMinor <= 0 || !noticeRevision.MatchString(q.Revision) {
		return RenewalNotice{}, s.ErrInvalid
	}
	period := q.PeriodStart.UTC()
	action := url.URL{Scheme: "https", Host: "amastage.tv", Path: "/purchases",
		RawQuery: url.Values{"space": {scope.SpaceID}, "billing": {"1"}}.Encode(), Fragment: "plan-" + q.PurchaseID}
	return RenewalNotice{
		PayerID:   scope.PayerUserID,
		SubjectID: "renewal!" + period.Format("20060102T150405Z") + "!" + scope.SpaceID + "!" + q.PurchaseID + "!" + q.Revision,
		Title:     "Review your next AMAStage renewal",
		Body: fmt.Sprintf("Your renewal price for %s changed from €%d.%02d to €%d.%02d. Open Purchases to review the current offer before the paid period ends. %s",
			period.Format(time.DateOnly), q.CurrentAmountMinor/100, q.CurrentAmountMinor%100,
			q.AmountMinor/100, q.AmountMinor%100, action.String()),
	}, nil
}
