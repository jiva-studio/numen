package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/onnx"
)

type recordedOpens struct {
	asked  []onnx.Provider
	failOn onnx.Provider
}

func (r *recordedOpens) open(provider onnx.Provider) (string, onnx.Provider, error) {
	r.asked = append(r.asked, provider)
	if provider == r.failOn {
		return "", provider, errors.New("failed to build the model execution plan")
	}
	return "session on " + string(provider), provider, nil
}

func TestOpenOnProviderTakesTheCPUWhenCoreMLCannotBuildTheModel(t *testing.T) {
	opens := &recordedOpens{failOn: onnx.ProviderCoreML}
	session, actual, err := openOnProvider(onnx.ProviderCoreML, opens.open)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if actual != onnx.ProviderCPU || session != "session on cpu" {
		t.Errorf("got %q on %s, want the session on the CPU", session, actual)
	}
	if want := []onnx.Provider{onnx.ProviderCoreML, onnx.ProviderCPU}; !slices.Equal(opens.asked, want) {
		t.Errorf("asked %v, want %v", opens.asked, want)
	}
}

func TestOpenOnProviderKeepsCoreMLWhenItBuildsTheModel(t *testing.T) {
	opens := &recordedOpens{}
	_, actual, err := openOnProvider(onnx.ProviderCoreML, opens.open)
	if err != nil || actual != onnx.ProviderCoreML || len(opens.asked) != 1 {
		t.Errorf("got %s, %v after %v, want Core ML on the first try", actual, err, opens.asked)
	}
}

func TestOpenOnProviderReportsBothErrorsWhenTheCPUFailsToo(t *testing.T) {
	opens := &recordedOpens{failOn: onnx.ProviderCoreML}
	failing := func(provider onnx.Provider) (string, onnx.Provider, error) {
		if provider == onnx.ProviderCPU {
			opens.asked = append(opens.asked, provider)
			return "", provider, errors.New("the model file is damaged")
		}
		return opens.open(provider)
	}
	_, _, err := openOnProvider(onnx.ProviderCoreML, failing)
	if err == nil || len(opens.asked) != 2 {
		t.Fatalf("got %v after %v, want an error after Core ML and the CPU", err, opens.asked)
	}
	for _, part := range []string{"execution plan", "damaged"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not name %q", err, part)
		}
	}
}

func TestOpenOnProviderDoesNotRetryAFailureOnTheCPU(t *testing.T) {
	opens := &recordedOpens{failOn: onnx.ProviderCPU}
	_, _, err := openOnProvider(onnx.ProviderCPU, opens.open)
	if err == nil || len(opens.asked) != 1 {
		t.Errorf("got %v after %v, want one failed try", err, opens.asked)
	}
}
