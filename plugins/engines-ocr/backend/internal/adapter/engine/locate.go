package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	ort "github.com/getcharzp/onnxruntime_purego"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"

	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/ports"
)

type paths struct {
	layout    string
	detect    string
	recognize string
	from      string
}

func findInFolder(dir, fileName string) string {
	if dir == "" || fileName == "" {
		return ""
	}
	candidate := filepath.Join(dir, fileName)
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	return ""
}

func locateModel(explicitPath, fileName, dir string) (string, error) {
	if explicitPath != "" {
		if _, err := os.Stat(explicitPath); err != nil {
			return "", fmt.Errorf("configured model path not found: %w", err)
		}
		return explicitPath, nil
	}
	if found := findInFolder(dir, fileName); found != "" {
		return found, nil
	}
	return "", fmt.Errorf("model %s not found", fileName)
}

// FetchDependency resolves a model that the manifest declares under an id through the host.
type FetchDependency func(ctx context.Context, id string) (string, error)

type modelFiles struct {
	dir            string
	shouldDownload bool
	fetch          FetchDependency
}

func (files modelFiles) resolve(ctx context.Context, path, id, name string) (string, error) {
	if id == settings.RecognizerCustom && path == "" {
		return "", fmt.Errorf("a custom recognizer needs a model path")
	}
	local, err := locateModel(path, name, files.dir)
	if err == nil || path != "" || !files.shouldDownload {
		return local, err
	}
	return files.fetch(ctx, id)
}

// locatedModels is the runtime the models are run with, where its library is and where the models are.
type locatedModels struct {
	engine  *ort.Engine
	libPath string
	models  paths
}

func locateModels(ctx context.Context, library *onnx.Library, cfg settings.Config, fetch FetchDependency) (locatedModels, error) {
	opened, err := library.Open(ctx, onnx.ResolveLibrary(cfg.Runtime, cfg.Dir))
	if err != nil {
		return locatedModels{}, err
	}
	engine, pos := opened.Engine, opened.LibPath
	files := modelFiles{dir: cfg.Dir, shouldDownload: cfg.ShouldDownload, fetch: fetch}
	layout, err := files.resolve(ctx, cfg.Layout.Path, cfg.Layout.Name, "pp-doclayout.onnx")
	if err != nil {
		return locatedModels{}, newModelError("layout", cfg.Layout.Name, cfg.Layout.Path, err)
	}
	detect, err := files.resolve(ctx, cfg.Detect.Path, cfg.Detect.Name, "pp-ocr-det.onnx")
	if err != nil {
		return locatedModels{}, newModelError("detect", cfg.Detect.Name, cfg.Detect.Path, err)
	}
	recognize, err := files.resolve(ctx, cfg.Recognize.Path, cfg.Recognize.Name, "pp-ocr-rec.onnx")
	if err != nil {
		return locatedModels{}, newModelError("recognize", cfg.Recognize.Name, cfg.Recognize.Path, err)
	}

	found := paths{
		layout:    layout,
		detect:    detect,
		recognize: recognize,
		from:      "provisioned",
	}
	if cfg.Dir != "" {
		found.from = cfg.Dir
	}
	return locatedModels{engine: engine, libPath: pos, models: found}, nil
}

func getModelName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func getCacheRoot() string {
	root, err := cache.GetSharedDir()
	if err != nil {
		return ""
	}
	return root
}

func newModelError(role, id, path string, err error) error {
	where := id
	if path != "" {
		where = path
	}
	return &ports.ModelError{Role: role, Model: where, Err: err}
}
