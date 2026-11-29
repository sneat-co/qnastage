package facade4qnastage

import (
	"context"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

// DeliveryReporter reports a delivered purchased show to the referral
// commission owner. It is idempotent, runs outside any QnAStage transaction
// and treats a show with nothing to report as success.
type DeliveryReporter interface {
	ReportDelivered(context.Context, dal4qnastage.ShowRef) error
}

// reportDelivered is the best-effort report after ResolveEnded committed.
func (f *Facade) reportDelivered(ctx context.Context, show dal4qnastage.ShowRef) error {
	if f.deliveryReports == nil {
		return nil
	}
	return f.deliveryReports.ReportDelivered(ctx, show)
}
