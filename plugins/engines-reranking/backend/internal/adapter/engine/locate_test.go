package engine

import (
	"context"
	"errors"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/profile"
	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/internal/adapter/profilefiles"
)

func TestLocateRequestsTheFilesOfEachShippedModel(t *testing.T) {
	table, err := profilefiles.GetShippedProfiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range table.GetCurated() {
		var requested []string
		fetch := Fetch{
			Dependency: func(_ context.Context, id string) (string, error) {
				requested = append(requested, id)
				return "/files/" + id, nil
			},
			File: func(context.Context, string, string) (string, error) {
				t.Fatalf("%s is fetched by address", p.ID)
				return "", nil
			},
		}
		files, err := Locate(t.Context(), p, fetch)
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if files.Model != "/files/"+p.Dependencies[p.OnnxFile] || files.Tokenizer != "/files/"+p.Dependencies[tokenizerFile] {
			t.Errorf("%s: Locate = %+v", p.ID, files)
		}
		if want := slices.Sorted(maps.Values(p.Dependencies)); !slices.Equal(slices.Sorted(slices.Values(requested)), want) || len(want) != 2 {
			t.Errorf("%s: requested %v, want %v", p.ID, requested, want)
		}
	}
}

func TestCustomRerankerFetchesOnlyItsGraphAndExternalData(t *testing.T) {
	root := t.TempDir()
	t.Setenv("NUMEN_PLUGIN_CACHE_DIR", root)
	t.Setenv("NUMEN_SHARED_CACHE_DIR", root)
	t.Setenv("HF_ENDPOINT", "")
	list := filepath.Join(root, "index.json")
	if err := os.WriteFile(list, []byte(`{"sha":"current",
 "siblings":[
 {"rfilename":"encoder.onnx"},
 {"rfilename":"encoder.onnx_data"},
 {"rfilename":"tokenizer.json"},
 {"rfilename":"named-weights.bin"},
 {"rfilename":"pytorch_model.bin"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fetch := func(_ context.Context, address, sum string) (string, error) {
		if strings.Contains(address, "/api/models/") {
			return list, nil
		}
		name := path.Base(address)
		if name == "pytorch_model.bin" {
			t.Fatal("requested alternate model weights")
		}
		if name == "named-weights.bin" && sum != "owner pin" {
			t.Fatalf("named weight sum = %q", sum)
		}
		file := filepath.Join(root, name)
		if err := os.WriteFile(file, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		return file, nil
	}
	files, err := Locate(t.Context(), profile.Profile{ID: "team/model", OnnxFile: "encoder.onnx", SHA256: map[string]string{"named-weights.bin": "owner pin"}}, Fetch{Dependency: nil, File: fetch})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"encoder.onnx_data", "named-weights.bin"} {
		got, err := os.ReadFile(filepath.Join(filepath.Dir(files.Model), name))
		if err != nil || string(got) != name {
			t.Fatalf("%s = %q, %v", name, got, err)
		}
	}
}

func TestLocateDependencyErrors(t *testing.T) {
	t.Run("single dependency without tokenizer uses dependency path", func(t *testing.T) {
		p := profile.Profile{
			ID:           "owner/one-dep",
			OnnxFile:     "m.onnx",
			Dependencies: map[string]string{"m.onnx": "dep-m"},
		}
		fetch := Fetch{
			Dependency: func(_ context.Context, id string) (string, error) { return "/files/" + id, nil },
			File: func(context.Context, string, string) (string, error) {
				t.Fatal("unexpected File fetch for dependency profile")
				return "", nil
			},
		}
		_, err := Locate(t.Context(), p, fetch)
		if err == nil || !strings.Contains(err.Error(), tokenizerFile) {
			t.Errorf("error = %v, want missing %s", err, tokenizerFile)
		}
	})

	t.Run("missing onnxFile in dependencies", func(t *testing.T) {
		p := profile.Profile{
			ID:           "owner/no-graph",
			OnnxFile:     "m.onnx",
			Dependencies: map[string]string{tokenizerFile: "dep-tok"},
		}
		_, err := Locate(t.Context(), p, Fetch{})
		if err == nil || !strings.Contains(err.Error(), "m.onnx") {
			t.Errorf("error = %v, want missing m.onnx", err)
		}
	})

	t.Run("dependency fetch error wraps cause", func(t *testing.T) {
		cause := errors.New("network down")
		p := profile.Profile{
			ID:           "owner/fail",
			OnnxFile:     "m.onnx",
			Dependencies: map[string]string{"m.onnx": "dep-m", tokenizerFile: "dep-tok"},
		}
		fetch := Fetch{
			Dependency: func(context.Context, string) (string, error) { return "", cause },
		}
		_, err := Locate(t.Context(), p, fetch)
		if !errors.Is(err, cause) {
			t.Errorf("error = %v, want wrapped %v", err, cause)
		}
	})

	t.Run("place model files error propagates", func(t *testing.T) {
		t.Setenv("NUMEN_SHARED_CACHE_DIR", t.TempDir())
		p := profile.Profile{
			ID:       "owner/place-fail",
			OnnxFile: "m.onnx",
			Dependencies: map[string]string{
				"m.onnx":      "dep-m",
				"m.onnx_data": "dep-data",
				tokenizerFile: "dep-tok",
			},
		}
		missingDir := filepath.Join(t.TempDir(), "absent")
		fetch := Fetch{
			Dependency: func(_ context.Context, id string) (string, error) {
				return filepath.Join(missingDir, id), nil
			},
		}
		if _, err := Locate(t.Context(), p, fetch); err == nil {
			t.Fatal("Locate succeeded with missing local files")
		}
	})
}

func TestAPinnedProfileFetchesItsRevisionByAddress(t *testing.T) {
	t.Setenv("NUMEN_SHARED_CACHE_DIR", t.TempDir())
	t.Setenv("HF_ENDPOINT", "")
	const id = "onnx-community/gte-multilingual-reranker-base"
	const revision = "0123456789abcdef0123456789abcdef01234567"
	shipped, err := profilefiles.GetShippedProfiles()
	if err != nil {
		t.Fatal(err)
	}
	table := profilefiles.WithUserProfiles(shipped, "/data/profiles",
		[]profilefiles.File{{Path: "gte.json", Data: []byte(`{"id":"` + id + `","revision":"` + revision + `"}`)}},
		func(file string, err error) { t.Errorf("reported %s: %v", file, err) })
	p, err := table.GetLocal(id)
	if err != nil {
		t.Fatal(err)
	}
	offline := errors.New("offline")
	var addresses []string
	fetch := Fetch{
		Dependency: func(_ context.Context, dependency string) (string, error) {
			t.Fatalf("the shipped file %s is fetched instead of the pinned revision", dependency)
			return "", nil
		},
		File: func(_ context.Context, address, _ string) (string, error) {
			addresses = append(addresses, address)
			return "", offline
		},
	}

	_, err = Locate(t.Context(), p, fetch)

	if !errors.Is(err, offline) {
		t.Errorf("error = %v, want the fetch error %v", err, offline)
	}
	want := "https://huggingface.co/api/models/" + id + "/revision/" + revision + "?blobs=true"
	if len(addresses) == 0 || addresses[0] != want {
		t.Errorf("fetched %v, want first %s", addresses, want)
	}
}
