package fakecompute_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

type allowanceAnswer struct {
	UsedPercent int       `json:"used_percent"`
	ResetAt     time.Time `json:"reset_at"`
}

func readAllowance(t *testing.T, server *fakecompute.Server, bearer string) (int, allowanceAnswer) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fakecompute.UsagePath, http.NoBody)
	req.Header.Set("Authorization", bearer)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	var answer allowanceAnswer
	if err := json.NewDecoder(recorder.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}
	return recorder.Code, answer
}

func TestTheUsageIsNoneUntilLimitEndUntilItIsSet(t *testing.T) {
	server := fakecompute.New()
	resetAt := time.Date(2027, time.January, 13, 21, 38, 47, 0, time.UTC)

	_, before := readAllowance(t, server, "Bearer "+token)
	server.SetUsage(42, resetAt)
	_, after := readAllowance(t, server, "Bearer "+token)

	if before != (allowanceAnswer{UsedPercent: 0, ResetAt: time.Unix(fakecompute.LimitEnd, 0).UTC()}) || after != (allowanceAnswer{UsedPercent: 42, ResetAt: resetAt}) {
		t.Errorf("before %+v, after %+v, want none used until LimitEnd and then what was set", before, after)
	}
}

func TestAnUnauthorizedReadOfTheUsageIsCounted(t *testing.T) {
	server := fakecompute.New()
	server.AnswerUnauthorized(fakecompute.UsagePath)

	status, _ := readAllowance(t, server, "Bearer "+token)

	if status != http.StatusUnauthorized || server.CountUsageReads() != 1 {
		t.Errorf("status %d after %d reads, want 401 after one", status, server.CountUsageReads())
	}
}
