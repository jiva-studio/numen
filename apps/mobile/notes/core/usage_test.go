package core_test

import (
	"net/http"
	"testing"
	"time"
)

// The window reads the used allowance through the service of Numen Compute. Without an identity no server is asked and
// none is created; with one, Numen Compute signs in and answers what its server counts.
func TestTheWindowReadsTheUsedAllowanceOnceThePhoneHasAnIdentity(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetUsage(42, time.Date(2027, time.January, 13, 21, 38, 47, 0, time.UTC))
	p := startPhoneWithoutIdentityOnCompute(t, stand)
	path := "/" + p.core.GetServiceName("compute") + "/GetUsage"

	status, answer := p.send(t, path, map[string]any{}, true)

	if status != http.StatusPreconditionFailed {
		t.Errorf("GetUsage without an identity answered %d %s, want %d", status, answer, http.StatusPreconditionFailed)
	}
	if stand.signIn.CountSignIns() != 0 || stand.compute.CountUsageReads() != 0 {
		t.Errorf("without an identity the phone signed in %d times and read the usage %d times, want never", stand.signIn.CountSignIns(), stand.compute.CountUsageReads())
	}
	if fingerprint := p.getAccountFingerprint(t); fingerprint != "" {
		t.Errorf("the read created the identity %q, want none", fingerprint)
	}

	createIdentity(t, p)
	usage := p.ask(t, path, map[string]any{})

	if usage["percent"] != float64(42) || usage["resetsAt"] != "2027-01-13T21:38:47Z" {
		t.Errorf("GetUsage answered %v, want 42 percent until 13 January 2027", usage)
	}
}
