package onnx

import (
	"runtime"
	"strings"
	"testing"
)

func TestParseProviderAcceptsEverySpelling(t *testing.T) {
	for _, tc := range []struct {
		name string
		want Provider
	}{
		{"", ProviderAuto}, {" Auto ", ProviderAuto}, {"cpu", ProviderCPU},
		{"coreml", ProviderCoreML}, {"core-ml", ProviderCoreML}, {"CUDA", ProviderCUDA},
		{"directml", ProviderDirectML}, {"direct-ml", ProviderDirectML}, {"dml", ProviderDirectML},
		{"rocm", ProviderROCm},
	} {
		if got, err := ParseProvider(tc.name); err != nil || got != tc.want {
			t.Errorf("ParseProvider(%q) = %q, %v, want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestParseProviderRejectsAnUnknownNameAndFallsBackToTheCPU(t *testing.T) {
	got, err := ParseProvider("tpu")
	if err == nil || got != ProviderCPU {
		t.Errorf("ParseProvider(tpu) = %q, %v, want cpu and an error", got, err)
	}
}

func TestParseComputeUnitsIgnoresCase(t *testing.T) {
	for _, tc := range []struct {
		name string
		want ComputeUnits
	}{
		{"", ComputeUnitsDefault}, {" all ", ComputeUnitsAll}, {"cpuandneuralengine", ComputeUnitsCPUAndNeuralEngine},
		{"CPUAndGPU", ComputeUnitsCPUAndGPU}, {"cpuonly", ComputeUnitsCPUOnly},
	} {
		if got, err := ParseComputeUnits(tc.name); err != nil || got != tc.want {
			t.Errorf("ParseComputeUnits(%q) = %q, %v, want %q", tc.name, got, err, tc.want)
		}
	}
	if got, err := ParseComputeUnits("GPUOnly"); err == nil || got != ComputeUnitsDefault {
		t.Errorf("ParseComputeUnits(GPUOnly) = %q, %v, want the default and an error", got, err)
	}
}

func TestGetDefaultThreadsIsAtMostEight(t *testing.T) {
	prev := runtime.GOMAXPROCS(12)
	t.Cleanup(func() { runtime.GOMAXPROCS(prev) })
	if got := GetDefaultThreads(); got != 8 {
		t.Errorf("GetDefaultThreads() at GOMAXPROCS=12 = %d, want 8", got)
	}
	if got := GetDefaultThreads(); got != 8 {
		t.Errorf("second GetDefaultThreads() at GOMAXPROCS=12 = %d, want 8", got)
	}
	runtime.GOMAXPROCS(3)
	if got := GetDefaultThreads(); got != 3 {
		t.Errorf("GetDefaultThreads() at GOMAXPROCS=3 = %d, want 3", got)
	}
}

func TestGetProviderTitleNamesEveryProvider(t *testing.T) {
	for provider, want := range map[Provider]string{
		ProviderAuto: "Auto", ProviderCPU: "CPU", ProviderCoreML: "Core ML", ProviderCUDA: "CUDA",
		ProviderDirectML: "DirectML", ProviderROCm: "ROCm", Provider("tpu"): "tpu",
	} {
		if got := GetProviderTitle(provider); got != want {
			t.Errorf("GetProviderTitle(%q) = %q, want %q", provider, got, want)
		}
	}
}

func TestParseProviderErrorListsEveryKnownName(t *testing.T) {
	_, err := ParseProvider("tpu")
	if err == nil || !strings.Contains(err.Error(), "auto, cpu, coreml, cuda, directml, rocm") {
		t.Errorf("ParseProvider(tpu) error = %v, want the known names", err)
	}
}
