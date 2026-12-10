package onnx

import (
	"fmt"
	"math"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	ort "github.com/getcharzp/onnxruntime_purego"
)

type graphOptimization struct {
	mu            sync.Mutex
	setLevel      func(options uintptr, level uint32) uintptr
	releaseStatus func(status uintptr)
}

type ortAPIBase struct {
	GetAPI           uintptr
	GetVersionString uintptr
}

type ortAPI struct {
	_                                [23]uintptr
	SetSessionGraphOptimizationLevel uintptr
	_                                [69]uintptr
	ReleaseStatus                    uintptr
}

func (l *Library) bindGraphOptimization(libPath string) error {
	l.graph.mu.Lock()
	defer l.graph.mu.Unlock()
	if l.graph.setLevel != nil {
		return nil
	}
	if libPath == "" {
		return fmt.Errorf("onnx runtime not loaded")
	}

	handle, err := OpenLibrary(libPath)
	if err != nil {
		return err
	}

	var ortGetAPIBase func() *ortAPIBase
	purego.RegisterLibFunc(&ortGetAPIBase, handle, "OrtGetApiBase")
	if ortGetAPIBase == nil {
		return fmt.Errorf("symbol OrtGetApiBase not found")
	}

	apiBase := ortGetAPIBase()
	if apiBase == nil {
		return fmt.Errorf("OrtGetApiBase returned nil")
	}

	var getAPI func(uint32) *ortAPI
	purego.RegisterFunc(&getAPI, apiBase.GetAPI)
	api := getAPI(23)
	if api == nil || api.SetSessionGraphOptimizationLevel == 0 || api.ReleaseStatus == 0 {
		return fmt.Errorf("failed to get OrtApi, SetSessionGraphOptimizationLevel or ReleaseStatus")
	}

	var setOptLevel func(options uintptr, level uint32) uintptr
	purego.RegisterFunc(&setOptLevel, api.SetSessionGraphOptimizationLevel)
	var releaseStatus func(status uintptr)
	purego.RegisterFunc(&releaseStatus, api.ReleaseStatus)
	l.graph.setLevel, l.graph.releaseStatus = setOptLevel, releaseStatus
	return nil
}

func (l *Library) setGraphOptimizationLevel(opts *ort.SessionOptions, level uint32) error {
	l.graph.mu.Lock()
	fn, release := l.graph.setLevel, l.graph.releaseStatus
	l.graph.mu.Unlock()

	if fn == nil {
		_, loadedPath := l.runtime.GetLoaded()

		if err := l.bindGraphOptimization(loadedPath); err != nil {
			return err
		}
		l.graph.mu.Lock()
		fn, release = l.graph.setLevel, l.graph.releaseStatus
		l.graph.mu.Unlock()
	}

	optHandle := *(*uintptr)(unsafe.Pointer(opts))
	if optHandle == 0 {
		return fmt.Errorf("invalid session options handle")
	}

	return applyGraphOptimizationLevel(fn, release, optHandle, level)
}

func applyGraphOptimizationLevel(
	setLevel func(uintptr, uint32) uintptr, releaseStatus func(uintptr), options uintptr, level uint32,
) error {
	status := setLevel(options, level)
	if status == 0 {
		return nil
	}
	releaseStatus(status)
	return fmt.Errorf("OrtSetSessionGraphOptimizationLevel failed with level %d", level)
}

func resolveSessionThreads(threads int) (int32, error) {
	if threads <= 0 {
		threads = GetDefaultThreads()
	}
	if threads < 1 || threads > math.MaxInt32 {
		return 0, fmt.Errorf("session thread count %d is outside 1..%d", threads, math.MaxInt32)
	}
	return int32(threads), nil
}

func (l *Library) configureBaseSessionOptions(opts *ort.SessionOptions, threads int32, computeUnits ComputeUnits) error {
	if err := opts.SetIntraOpNumThreads(threads); err != nil {
		return err
	}
	if err := opts.SetCpuMemArena(true); err != nil {
		return err
	}
	if err := l.setGraphOptimizationLevel(opts, 99); err != nil {
		return err
	}
	if err := l.disableSpinning(opts); err != nil {
		return err
	}
	_, err := ParseComputeUnits(string(computeUnits))
	return err
}

// NewSessionOptions creates and configures session options according to the
// requested provider, applying hardware acceleration with fallback to CPU.
func (l *Library) NewSessionOptions(engine *ort.Engine, s SessionSettings) (*ort.SessionOptions, Provider, error) {
	threads, err := resolveSessionThreads(s.Threads)
	if err != nil {
		return nil, "", err
	}
	_, libPath := l.runtime.GetLoaded()
	if err := checkProvider(libPath, s.Provider); err != nil {
		return nil, "", err
	}
	opts, err := engine.NewSessionOptions()
	if err != nil {
		return nil, "", err
	}
	if err := l.configureBaseSessionOptions(opts, threads, s.ComputeUnits); err != nil {
		opts.Destroy()
		return nil, "", err
	}

	used, err := l.applyProvider(opts, s.Provider, s.ComputeUnits, s.CacheRoot, s.ModelPath)
	if err != nil {
		if s.Provider != ProviderAuto && s.Provider != "" {
			opts.Destroy()
			return nil, "", fmt.Errorf("failed to enable execution provider %s: %w", s.Provider, err)
		}
		used = ProviderCPU
	}

	return opts, used, nil
}
