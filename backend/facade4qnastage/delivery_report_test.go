package facade4qnastage

import (
	"context"
	"testing"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

type recordingReporter struct {
	shows []dal4qnastage.ShowRef
	err   error
	// seen runs inside the report, to read what is committed by then.
	seen func(dal4qnastage.ShowRef)
}

func (r *recordingReporter) ReportDelivered(_ context.Context, show dal4qnastage.ShowRef) error {
	r.shows = append(r.shows, show)
	if r.seen != nil {
		r.seen(show)
	}
	return r.err
}

func TestReportDeliveredIsOffWithoutAReporter(t *testing.T) {
	v := newPaidPlan(t)
	wantErr(t, v.f.reportDelivered(t.Context(), v.show), nil)
}

func TestEndShowReportsOnlyAfterTheDeliveryCommitted(t *testing.T) {
	for _, failure := range []error{nil, errFault} {
		v := newPaidPlan(t)
		v.store.delivered = true
		rep := &recordingReporter{err: failure}
		// The reporter reads the committed purchase use in its own transaction.
		rep.seen = func(show dal4qnastage.ShowRef) {
			b := v.booking()
			if len(b.Book[0].Uses) != 1 || !b.Book[0].Uses[0].Delivered || b.Released {
				t.Error("reported before the delivery committed", b)
			}
			if s := v.stored(); s.State != dbo4qnastage.ShowStateEnded {
				t.Error("reported before the show ended", s.State)
			}
		}
		v.f.deliveryReports = rep
		v.publish()
		v.start()
		_, err := v.f.EndShow(t.Context(), organiser, v.show)
		wantErr(t, err, nil)
		if len(rep.shows) != 1 || rep.shows[0] != v.show {
			t.Fatal(rep.shows)
		}
	}
}

func TestEndShowDoesNotReportWithoutResolvedDelivery(t *testing.T) {
	v := newPaidPlan(t)
	rep := &recordingReporter{}
	v.f.deliveryReports = rep
	v.publish()
	v.start()
	v.store.evidenceErr = errFault
	_, err := v.f.EndShow(t.Context(), organiser, v.show)
	wantErr(t, err, errFault)
	if len(rep.shows) != 0 {
		t.Fatal("reported a delivery that was never resolved", rep.shows)
	}
}

func TestSweepReportsBeforeRetiringAndRetriesAFailure(t *testing.T) {
	v := newPaidPlan(t)
	rep := &recordingReporter{err: errFault}
	v.f.deliveryReports = rep
	v.publish()
	v.start()
	v.sweepDue(sweepEnded, nil)
	if len(rep.shows) != 0 {
		t.Fatal("only the counted pass reports", rep.shows)
	}
	v.sweepDue(sweepNothing, errFault)
	if s := v.stored(); s.SweepAt == nil || s.Usage == nil || !s.SweepAt.Equal(v.clock.now().Add(sweepRetryAfter)) {
		t.Fatal("a failed report keeps the show due after its count", s)
	}
	rep.err = nil
	v.sweepDue(sweepCounted, nil)
	if s := v.stored(); s.SweepAt != nil || len(rep.shows) != 2 {
		t.Fatal(s, rep.shows)
	}
}

// A reporter that finds a permanent refusal returns nil (the purchase4qnastage
// reporter logs it), so the sweep retires the show instead of retrying forever.
func TestSweepRetiresAShowWhoseReportIsFinal(t *testing.T) {
	v := newPaidPlan(t)
	rep := &recordingReporter{} // nil: the final-refusal outcome
	v.f.deliveryReports = rep
	v.publish()
	v.start()
	v.sweepDue(sweepEnded, nil)
	v.sweepDue(sweepCounted, nil)
	if s := v.stored(); s.SweepAt != nil || s.Usage == nil || len(rep.shows) != 1 {
		t.Fatal("the show must retire after a final report", s, rep.shows)
	}
}
