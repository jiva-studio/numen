package container

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/searchwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	machinedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
)

func makePlan(workers int) machinedomain.ResolvedCompute {
	return machinedomain.ResolvedCompute{Workers: workers}
}

func TestASearchExtractsAsManySourcesAtOnceAsThePlanHasWorkers(t *testing.T) {
	t.Parallel()
	cfg := NewTestInstallation(Config{}, nil)
	cfg.machine = Machine{ResolvedCompute: makePlan(5)}
	got := searchwiring.NewSearchOver(vaultwiring.NewTextSearch(indexPlanOf(cfg), cfg.machine.ResolvedCompute.Workers), nil, nil, search.SourceStatus{}).Extractors
	if got != 5 {
		t.Errorf("a search extracts %d sources at once, want the 5 planned", got)
	}
}

func TestNewSearchOver_UsesDefaultExtractorCountWithoutPlan(t *testing.T) {
	t.Parallel()
	want := search.New(nil, nil, nil, nil, search.SourceStatus{}).Extractors
	if got := searchwiring.NewSearchOver(vaultwiring.NewTextSearch(indexPlanOf(NewTestInstallation(Config{}, nil)), 0), nil, nil, search.SourceStatus{}).Extractors; got != want {
		t.Errorf("a search extracts %d sources at once, want %d", got, want)
	}
}
