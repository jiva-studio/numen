package compute_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/usage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
)

func TestTheUsageIsReadWithTheSessionAndAnythingButAPercentAndAResetTimeIsAnError(t *testing.T) {
	var method, path, authorization string
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, authorization = r.Method, r.URL.Path, r.Header.Get("Authorization")
		if _, err := w.Write([]byte(`{"used_percent":42,"reset_at":"2027-01-13T21:38:47Z"}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)

	read, err := compute.New(http.DefaultClient).GetUsage(t.Context(), answering.URL, token)

	want := usage.Usage{Percent: 42, ResetsAt: time.Date(2027, time.January, 13, 21, 38, 47, 0, time.UTC)}
	if err != nil || read != want {
		t.Errorf("usage = %+v, %v, want %+v", read, err, want)
	}
	if method != http.MethodGet || path != "/v1/usage" || authorization != "Bearer "+token {
		t.Errorf("the server got %s %s with %q, want GET /v1/usage with the session", method, path, authorization)
	}
	for _, body := range []string{
		`not json`,
		`{"reset_at":"2027-01-13T21:38:47Z"}`,
		`{"used_percent":42}`,
		`{"used_percent":-1,"reset_at":"2027-01-13T21:38:47Z"}`,
		`{"used_percent":101,"reset_at":"2027-01-13T21:38:47Z"}`,
	} {
		if _, err := compute.New(http.DefaultClient).GetUsage(t.Context(), answerWith(t, http.StatusOK, body), token); err == nil || errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want an answer that is not a usage", body, err)
		}
	}
	for _, percent := range []int{0, 100} {
		body := `{"used_percent":` + strconv.Itoa(percent) + `,"reset_at":"2027-01-13T21:38:47Z"}`
		if read, err := compute.New(http.DefaultClient).GetUsage(t.Context(), answerWith(t, http.StatusOK, body), token); err != nil || read.Percent != percent {
			t.Errorf("%s: usage = %+v, %v, want it taken", body, read, err)
		}
	}
}
