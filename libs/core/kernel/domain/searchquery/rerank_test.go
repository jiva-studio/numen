package searchquery

import (
	"strings"
	"testing"
)

func TestRerankErrorNamesEachServiceAndItsReason(t *testing.T) {
	err := &RerankError{Failures: []RerankFailure{{ConnectionName: "c1", Reason: "timeout"}, {ConnectionName: "c2", Reason: "500"}}}
	if !strings.Contains(err.Error(), "c1: timeout; c2: 500") {
		t.Errorf("Error() = %q", err.Error())
	}
}

func TestTheDefaultRerankQueryHasNoNegatedCondition(t *testing.T) {
	q := Query{Conditions: []Condition{{IsMeaning: true, IsPositive: true, Text: "alpha"}, {IsMeaning: true, IsPositive: false, Text: "beta"}}}
	if got := GetDefaultRerankQuery(q); got != "alpha" {
		t.Errorf("GetDefaultRerankQuery = %q, want alpha", got)
	}
}
