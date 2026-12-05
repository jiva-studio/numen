package onnx

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
)

// Provider is an execution provider backend for ONNX Runtime.
type Provider string

const (
	// ProviderAuto selects the best hardware accelerator available on the
	// machine (CoreML on Apple Silicon, CUDA on supported Linux/Windows GPUs,
	// DirectML on Windows DirectX 12 GPUs) and falls back to CPU if unavailable.
	ProviderAuto Provider = "auto"

	// ProviderCPU runs inference on CPU using the configured intra-op threads.
	ProviderCPU Provider = "cpu"

	// ProviderCoreML runs inference on Apple Neural Engine and Apple GPU via CoreML.
	ProviderCoreML Provider = "coreml"

	// ProviderCUDA runs inference on NVIDIA GPUs via CUDA.
	ProviderCUDA Provider = "cuda"

	// ProviderDirectML runs inference on DirectX 12 GPUs on Windows.
	ProviderDirectML Provider = "directml"

	// ProviderROCm runs inference on AMD GPUs on Linux.
	ProviderROCm Provider = "rocm"
)

type providerEntry struct {
	provider Provider
	aliases  []string
	title    string
}

func listProviderEntries() []providerEntry {
	return []providerEntry{
		{ProviderAuto, []string{"", "auto"}, "Auto"},
		{ProviderCPU, []string{"cpu"}, "CPU"},
		{ProviderCoreML, []string{"coreml", "core-ml"}, "Core ML"},
		{ProviderCUDA, []string{"cuda"}, "CUDA"},
		{ProviderDirectML, []string{"directml", "direct-ml", "dml"}, "DirectML"},
		{ProviderROCm, []string{"rocm"}, "ROCm"},
	}
}

// ParseProvider converts a string into a valid Provider. An unknown name returns ProviderCPU and an
// error that lists the known names.
func ParseProvider(name string) (Provider, error) {
	clean := strings.ToLower(strings.TrimSpace(name))
	var known []string
	for _, entry := range listProviderEntries() {
		if slices.Contains(entry.aliases, clean) {
			return entry.provider, nil
		}
		known = append(known, string(entry.provider))
	}
	return ProviderCPU, fmt.Errorf("unknown execution provider %q, expected one of: %s", name, strings.Join(known, ", "))
}

// GetProviderTitle returns the text that names a provider to a person: "CPU" for ProviderCPU, "Core ML"
// for ProviderCoreML. A provider it does not know is returned as it is.
func GetProviderTitle(provider Provider) string {
	for _, entry := range listProviderEntries() {
		if entry.provider == provider {
			return entry.title
		}
	}
	return string(provider)
}

// ComputeUnits names the hardware CoreML may place a model on.
type ComputeUnits string

const (
	// ComputeUnitsDefault leaves the choice to the runtime's setup, which is
	// ComputeUnitsAll.
	ComputeUnitsDefault ComputeUnits = ""

	// ComputeUnitsAll places the model on the CPU, the GPU and the Neural Engine.
	ComputeUnitsAll ComputeUnits = "ALL"

	ComputeUnitsCPUAndNeuralEngine ComputeUnits = "CPUAndNeuralEngine"

	// ComputeUnitsCPUAndGPU places the model on the CPU and the GPU.
	ComputeUnitsCPUAndGPU ComputeUnits = "CPUAndGPU"

	// ComputeUnitsCPUOnly places the model on the CPU.
	ComputeUnitsCPUOnly ComputeUnits = "CPUOnly"
)

// ParseComputeUnits converts a string into valid ComputeUnits. The spelling is
// the runtime's own and the match ignores case.
func ParseComputeUnits(name string) (ComputeUnits, error) {
	clean := strings.TrimSpace(name)
	if clean == "" {
		// gomutants:disable-next-line RETURN_ZERO reason="the mutant replaces only ComputeUnitsDefault with *new(ComputeUnits), the same empty string; the error value is untouched"
		return ComputeUnitsDefault, nil
	}
	for _, units := range []ComputeUnits{
		ComputeUnitsAll, ComputeUnitsCPUAndNeuralEngine, ComputeUnitsCPUAndGPU, ComputeUnitsCPUOnly,
	} {
		if strings.EqualFold(clean, string(units)) {
			return units, nil
		}
	}
	// gomutants:disable-next-line RETURN_ZERO reason="the mutant replaces only ComputeUnitsDefault with *new(ComputeUnits), the same empty string; the error value is untouched"
	return ComputeUnitsDefault, fmt.Errorf("unknown compute units %q, expected one of: ALL, CPUAndNeuralEngine, CPUAndGPU, CPUOnly", name)
}

// SessionSettings configures how an ONNX session is initialized. Only the
// CoreML provider reads ComputeUnits and CacheRoot, the folder its compiled
// models are kept under.
type SessionSettings struct {
	Provider     Provider
	Threads      int
	ComputeUnits ComputeUnits
	CacheRoot    string
	ModelPath    string
}

// GetDefaultThreads returns the default intra-op thread count for ONNX sessions.
func GetDefaultThreads() int {
	// gomutants:disable-next-line INTEGER_DECREMENT reason="runtime.GOMAXPROCS queries without changing the setting for any argument less than 1."
	return min(runtime.GOMAXPROCS(0), 8)
}
