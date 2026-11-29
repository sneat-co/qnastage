package facade4qnastage

import (
	"context"
	"testing"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

type recordingReporter struct {
	shows []dal4qnastage.ShowRef
	err   error
}

func (r *recordingReporter) ReportDelivered(_ context.Context, show dal4qnastage.ShowRef) error {
	r.shows = append(r.shows, show)
	return r.err
}

func TestReportDeliveredIsOffWithoutAReporter(t *testing.T) {
	v := newPaidPlan(t)
	wantErr(t, v.f.reportDelivered(t.Context(), v.show), nil)
}

func TestEndShowReportsAfterResolveEndedAndFailureIsOnlyLogged(t *testing.T) {
	for _, failure := range []error{nil, errFault} {
		v := newPaidPlan(t)
		rep := &recordingReporter{err: failure}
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
