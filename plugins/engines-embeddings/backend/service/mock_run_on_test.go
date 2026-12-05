//go:build numen_debug

package service

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

type normalCatalog struct{ ports.ModelCatalog }

func TestAMockRunServesTheMockModel(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, hostcall.RunModeMock)

	local := chooseLocalModel(localModel{catalog: normalCatalog{}})

	info, _ := local.catalog.GetModel()
	if info.Name != mockembedder.GetModel().Name {
		t.Errorf("the model is %q, want %q", info.Name, mockembedder.GetModel().Name)
	}
	opened, err := local.open(t.Context(), model.ModelInfo{}, model.LocalModel{})
	if err != nil {
		t.Fatal(err)
	}
	if _, isMock := opened.(mockembedder.Embedder); !isMock {
		t.Errorf("opened %T, want the mock embedder", opened)
	}
}

func TestANormalRunServesTheGivenModel(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, "")
	given := normalCatalog{}

	local := chooseLocalModel(localModel{catalog: given})

	if local.catalog != (ports.ModelCatalog)(given) {
		t.Errorf("the catalog is %T, want the given one", local.catalog)
	}
}

func TestTheMockOpensAfterTheMillisecondsTheVariableNames(t *testing.T) {
	for value, want := range map[string]time.Duration{"": 0, "bad": 0, "0": 0, "-1": 0, "200": 200 * time.Millisecond} {
		if got := getOpenHold(value); got != want {
			t.Errorf("getOpenHold(%q) = %v, want %v", value, got, want)
		}
	}
}
