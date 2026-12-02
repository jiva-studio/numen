package onnx

import (
	"errors"
	"strings"
	"testing"
)

func TestAGPUProviderTheLibraryLacksIsRefused(t *testing.T) {
	cpuBuild := []string{"CoreMLExecutionProvider", "CPUExecutionProvider"}
	for _, provider := range []Provider{"cuda", "ROCm", "directml", "dml"} {
		name, isGPU := getRuntimeName(provider)
		if !isGPU {
			t.Fatalf("%s is not a GPU provider", provider)
		}
		err := checkProviders(provider, name, "/models/libonnxruntime.so", cpuBuild)
		if err == nil || !strings.Contains(err.Error(), "GPU build") || !strings.Contains(err.Error(), EnvLibrary) {
			t.Errorf("%s on a CPU build: error = %v", provider, err)
		}
	}
}

func TestCheckProvidersAcceptsAGPUProviderInTheLibrary(t *testing.T) {
	gpuBuild := []string{"CUDAExecutionProvider", "CPUExecutionProvider"}
	name, _ := getRuntimeName(ProviderCUDA)
	if err := checkProviders(ProviderCUDA, name, "/models/libonnxruntime.so", gpuBuild); err != nil {
		t.Errorf("cuda on a CUDA build: %v", err)
	}
}

func TestAProviderOtherThanAGPUOneIsNotChecked(t *testing.T) {
	for _, provider := range []Provider{"", ProviderAuto, ProviderCPU, ProviderCoreML, "unknown"} {
		if err := checkProvider("/no/such/library", provider); err != nil {
			t.Errorf("%q: %v", provider, err)
		}
	}
}

func TestALibraryThatWasNotOpenedPasses(t *testing.T) {
	name, _ := getRuntimeName(ProviderCUDA)
	if err := checkProviders(ProviderCUDA, name, "/models/libonnxruntime.so", nil); err != nil {
		t.Errorf("an unopened library: %v", err)
	}
}

func TestAGPUProviderOnALibraryThatDoesNotOpenFails(t *testing.T) {
	err := checkProvider("/no/such/libonnxruntime.so", ProviderCUDA)
	if err == nil {
		t.Error("a library that is not there passed the check")
	}
	if errors.Unwrap(err) == nil {
		t.Errorf("error %v does not wrap underlying open failure", err)
	}
}

func TestGetRuntimeNameValues(t *testing.T) {
	cases := []struct {
		provider Provider
		want     string
		isGPU    bool
	}{
		{ProviderCUDA, "CUDAExecutionProvider", true},
		{ProviderROCm, "ROCMExecutionProvider", true},
		{ProviderDirectML, "DmlExecutionProvider", true},
		{ProviderCPU, "", false},
		{"unknown", "", false},
	}
	for _, tc := range cases {
		got, isGPU := getRuntimeName(tc.provider)
		if got != tc.want || isGPU != tc.isGPU {
			t.Errorf("getRuntimeName(%q) = (%q, %v), want (%q, %v)", tc.provider, got, isGPU, tc.want, tc.isGPU)
		}
	}
}
