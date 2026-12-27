package compute_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
)

func TestTheModelsAreNamedByTheirIDWhereTheyHaveNoNameMarkedFreeAndThoseWithoutIDAreSkipped(t *testing.T) {
	address := answerWith(t, http.StatusOK, `{"data":[{"id":"example/heron","name":"Heron","free":true},{"id":"","name":"Nameless"},{"id":"example/wren","free":false}]}`)

	models, err := compute.New(http.DefaultClient).ListModels(t.Context(), address, token)

	want := []chatmodel.Model{{ID: "example/heron", Title: "Heron", IsFree: true}, {ID: "example/wren", Title: "example/wren"}}
	if err != nil || !slices.Equal(models, want) {
		t.Errorf("models = %v, %v, want %v", models, err, want)
	}
	if _, err := compute.New(http.DefaultClient).ListModels(t.Context(), answerWith(t, http.StatusOK, `not json`), token); err == nil {
		t.Error("an answer that is no JSON gave no error")
	}
}

func TestThePublicModelsAreAskedWithoutASession(t *testing.T) {
	var authorization []string
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Values("Authorization")
		if _, err := w.Write([]byte(`{"data":[]}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)

	_, err := compute.New(http.DefaultClient).ListModels(t.Context(), answering.URL, "")

	if err != nil || len(authorization) != 0 {
		t.Errorf("Authorization = %q, err = %v, want none", authorization, err)
	}
}
