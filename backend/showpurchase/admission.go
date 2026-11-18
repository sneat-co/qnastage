package showpurchase

import "errors"

// ErrAdmissionStopped refuses a new purchase or approval of another paid period.
var ErrAdmissionStopped = errors.New("AskStage purchase admission is stopped")

// AdmissionPolicy is selected once when composing product services. It blocks
// checkout issuance (including recovery links), new orders, and acceptance or
// authorization of another paid period. Previously issued provider URLs remain
// valid within their original claim window; settlement, cancellation, reversals
// and existing paid entitlements remain available. This does not cancel provider
// objects or schedules. The shared host retains its independent checkout gate.
// The zero value preserves existing explicitly configured hosts' behavior.
type AdmissionPolicy struct{ Stopped bool }

func (p AdmissionPolicy) Check() error {
	if p.Stopped {
		return ErrAdmissionStopped
	}
	return nil
}

// Multiple policies combine conservatively: any stop wins.
func admissionPolicy(policies []AdmissionPolicy) AdmissionPolicy {
	var result AdmissionPolicy
	for _, policy := range policies {
		result.Stopped = result.Stopped || policy.Stopped
	}
	return result
}
