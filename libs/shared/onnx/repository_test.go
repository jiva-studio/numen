package onnx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareModelPreservesExternalDataPaths(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"metadata": `{"sha":"immutable",
 "siblings":[
 {"rfilename":"onnx/a.onnx","lfs":{"sha256":"lfs digest"}},
 {"rfilename":"onnx/a.onnx_data"},
 {"rfilename":"onnx/a.onnx/other"},
 {"rfilename":"onnx/b.onnx_data"},
 {"rfilename":"onnx/b.onnx"},
 {"rfilename":"onnx/chunks/weights.bin"},
 {"rfilename":"tokenizer.json"}]}`,
		"graph": "model bytes", "tokens": "tokenizer bytes", "data": "external bytes",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	type result struct{ file, digest string }
	answers := map[string]result{
		"https://huggingface.co/api/models/team/repo/revision/immutable?blobs=true":  {"metadata", ""},
		"https://huggingface.co/team/repo/resolve/immutable/onnx/chunks/weights.bin": {"data", ""},
		"https://huggingface.co/team/repo/resolve/immutable/onnx/a.onnx":             {"graph", "graph pin"},
		"https://huggingface.co/team/repo/resolve/immutable/onnx/a.onnx_data":        {"data", ""},
		"https://huggingface.co/team/repo/resolve/immutable/tokenizer.json":          {"tokens", "owner pin"},
	}
	fetch := func(_ context.Context, url, sum string) (string, error) {
		got, ok := answers[url]
		if !ok || got.digest != sum {
			t.Fatalf("unexpected request %q with %q", url, sum)
		}
		return filepath.Join(root, got.file), nil
	}
	spec := RepositoryModel{ID: "team/repo", Revision: "immutable", Graph: "onnx/a.onnx", Sums: map[string]string{"tokenizer.json": "owner pin", "onnx/a.onnx": "graph pin"}}
	for range 2 {
		located, err := PrepareModel(t.Context(), spec, root, fetch)
		if err != nil {
			t.Fatal(err)
		}
		if located.Tokenizer != filepath.Join(root, "tokens") || filepath.Base(located.Model) != "a.onnx" {
			t.Fatalf("paths = %+v", located)
		}
		for name, body := range map[string]string{"a.onnx": "model bytes", "a.onnx_data": "external bytes", "chunks/weights.bin": "external bytes"} {
			b, err := os.ReadFile(filepath.Join(filepath.Dir(located.Model), name))
			if err != nil || string(b) != body {
				t.Fatalf("%s = %q, %v", name, b, err)
			}
		}
	}
}

func TestPrepareModelReportsFetchFailuresAndRejectsInvalidNames(t *testing.T) {
	failed := errors.New("model unavailable")
	fetch := func(context.Context, string, string) (string, error) { return "", failed }
	_, err := PrepareModel(t.Context(), RepositoryModel{ID: "team/repo", Graph: "onnx/model.onnx"}, "", fetch)
	if !errors.Is(err, failed) {
		t.Fatalf("fetch error = %v", err)
	}
	_, err = PrepareModel(t.Context(), RepositoryModel{ID: "team/repo", Graph: "../outside"}, "", fetch)
	if err == nil || errors.Is(err, failed) {
		t.Fatalf("invalid path = %v", err)
	}
}

func TestPrepareModelDefaultRevisionAndLFSSum(t *testing.T) {
	root := t.TempDir()
	meta := filepath.Join(root, "meta.json")
	graph := filepath.Join(root, "a.onnx")
	tok := filepath.Join(root, "tokenizer.json")
	if err := os.WriteFile(meta, []byte(`{"sha":"rev1","siblings":[{"rfilename":"a.onnx","lfs":{"sha256":"lfs-sum"}},{"rfilename":"tokenizer.json"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(graph, []byte("g"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tok, []byte("t"), 0o600); err != nil {
		t.Fatal(err)
	}

	var sawMain, sawLFSSum bool
	fetch := func(_ context.Context, addr, sum string) (string, error) {
		switch addr {
		case "https://huggingface.co/api/models/team/repo/revision/main?blobs=true":
			sawMain = true
			return meta, nil
		case "https://huggingface.co/team/repo/resolve/rev1/a.onnx":
			if sum == "lfs-sum" {
				sawLFSSum = true
			}
			return graph, nil
		case "https://huggingface.co/team/repo/resolve/rev1/tokenizer.json":
			return tok, nil
		default:
			t.Fatalf("unexpected url %q (sum=%q)", addr, sum)
			return "", nil
		}
	}
	got, err := PrepareModel(t.Context(), RepositoryModel{ID: "team/repo", Graph: "a.onnx"}, root, fetch)
	if err != nil {
		t.Fatal(err)
	}
	if !sawMain || !sawLFSSum || got.Model != graph || got.Tokenizer != tok {
		t.Errorf("sawMain=%v sawLFSSum=%v got=%+v", sawMain, sawLFSSum, got)
	}
}

func TestPrepareModelExplicitFilesAndErrors(t *testing.T) {
	root := t.TempDir()
	graph := filepath.Join(root, "a.onnx")
	data := filepath.Join(root, "a.onnx_data")
	if err := os.WriteFile(graph, []byte("g"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(data, []byte("d"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Single explicit file uses Files branch (not api/models).
	var gotURL string
	files, err := PrepareModel(t.Context(), RepositoryModel{
		ID:    "team/repo",
		Graph: "a.onnx",
		Files: []string{"a.onnx"},
	}, root, func(_ context.Context, addr, _ string) (string, error) {
		gotURL = addr
		return graph, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotURL != "https://huggingface.co/team/repo/resolve/main/a.onnx" || files.Model != graph {
		t.Errorf("gotURL=%q files=%+v", gotURL, files)
	}

	// Fetch failure during file download is wrapped and returned.
	fetchErr := errors.New("download failed")
	_, err = PrepareModel(t.Context(), RepositoryModel{
		ID:    "team/repo",
		Graph: "a.onnx",
		Files: []string{"a.onnx"},
	}, root, func(context.Context, string, string) (string, error) {
		return "", fetchErr
	})
	if !errors.Is(err, fetchErr) {
		t.Errorf("file fetch err = %v, want %v", err, fetchErr)
	}

	// PlaceModelFiles error propagates when cache is empty for multi-file model.
	_, err = PrepareModel(t.Context(), RepositoryModel{
		ID:    "team/repo",
		Graph: "a.onnx",
		Files: []string{"a.onnx", "a.onnx_data"},
	}, "", func(_ context.Context, addr, _ string) (string, error) {
		if strings.HasSuffix(addr, "a.onnx") {
			return graph, nil
		}
		return data, nil
	})
	if err == nil {
		t.Error("expected PlaceModelFiles error with empty cache")
	}

	// Invalid ID is rejected even when Graph is valid.
	_, err = PrepareModel(t.Context(), RepositoryModel{ID: "../bad", Graph: "a.onnx"}, root, func(context.Context, string, string) (string, error) {
		t.Fatal("fetch should not be called for invalid ID")
		return "", nil
	})
	if err == nil {
		t.Error("expected error for invalid repository ID")
	}

	// Invalid endpoint fails in listFiles and in resolve url.JoinPath.
	_, err = PrepareModel(t.Context(), RepositoryModel{Endpoint: "://bad", ID: "team/repo", Graph: "a.onnx"}, root, func(context.Context, string, string) (string, error) {
		t.Fatal("fetch should not be called for bad endpoint in listFiles")
		return "", nil
	})
	if err == nil {
		t.Error("expected url.JoinPath error in listFiles")
	}
	_, err = PrepareModel(t.Context(), RepositoryModel{Endpoint: "://bad", ID: "team/repo", Graph: "a.onnx", Files: []string{"a.onnx"}}, root, func(context.Context, string, string) (string, error) {
		t.Fatal("fetch should not be called for bad endpoint in resolve")
		return "", nil
	})
	if err == nil {
		t.Error("expected url.JoinPath error in resolve")
	}
}

func TestReadFilesErrors(t *testing.T) {
	dir := t.TempDir()
	model := RepositoryModel{ID: "team/repo", Graph: "onnx/a.onnx"}

	if _, _, err := model.readFiles(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("readFiles accepted missing file")
	}

	cases := []struct {
		name string
		body string
		want string
	}{
		{"bad json", `{`, ""},
		{"no revision", `{"sha":"","siblings":[]}`, "returned no revision"},
		{"no graph", `{"sha":"r1","siblings":[{"rfilename":"tokenizer.json"}]}`, "publishes no onnx/a.onnx"},
		{"no tokenizer", `{"sha":"r1","siblings":[{"rfilename":"onnx/a.onnx"}]}`, "publishes no tokenizer.json"},
	}
	for _, tc := range cases {
		p := filepath.Join(dir, tc.name+".json")
		if err := os.WriteFile(p, []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err := model.readFiles(p)
		if err == nil {
			t.Errorf("%s: expected error", tc.name)
		} else if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %q, want %q", tc.name, err, tc.want)
		}
	}
}

func TestIsMemberAndRepositoryPath(t *testing.T) {
	for _, bad := range []string{".", "../a", `a\b`, "a?b", "a#b"} {
		if isRepositoryPath(bad) {
			t.Errorf("isRepositoryPath(%q) = true, want false", bad)
		}
	}
	if !isRepositoryPath("onnx/a.onnx") {
		t.Error("isRepositoryPath(onnx/a.onnx) = false, want true")
	}

	rootModel := RepositoryModel{
		ID:             "team/repo",
		Graph:          "a.onnx",
		Sums:           map[string]string{"pinned.bin": "sum"},
		SelectExternal: func(name string) bool { return strings.HasPrefix(name, "a.onnx") },
	}
	names := []string{"a.onnx", "a.onnx_data", "pinned.bin", "other.bin", "../evil"}
	if rootModel.isMember("../evil", names) {
		t.Error("isMember accepted invalid path")
	}
	if !rootModel.isMember("a.onnx_data", names) {
		t.Error("isMember rejected root-level external data")
	}
	if !rootModel.isMember("pinned.bin", names) {
		t.Error("isMember rejected pinned file")
	}
	if rootModel.isMember("other.bin", names) {
		t.Error("isMember accepted unselected unpinned file")
	}

	rejectAll := RepositoryModel{
		ID:             "team/repo",
		Graph:          "onnx/a.onnx",
		SelectExternal: func(string) bool { return false },
	}
	if !rejectAll.isMember("onnx/a.onnx", []string{"onnx/a.onnx"}) {
		t.Error("isMember rejected model.Graph when SelectExternal returns false")
	}
	if rejectAll.isMember("other/weights.bin", []string{"onnx/a.onnx", "other/weights.bin"}) {
		t.Error("isMember accepted file outside graph folder")
	}

	subNoFilter := RepositoryModel{ID: "team/repo", Graph: "onnx/a.onnx"}
	if subNoFilter.isMember("other/weights.bin", []string{"onnx/a.onnx", "other/weights.bin"}) {
		t.Error("isMember accepted sibling outside graph folder without SelectExternal")
	}
}

func TestPlaceModelFilesCases(t *testing.T) {
	root := t.TempDir()
	graph := filepath.Join(root, "a.onnx")
	data1 := filepath.Join(root, "d1.bin")
	data2 := filepath.Join(root, "d2.bin")
	for _, p := range []string{graph, data1, data2} {
		if err := os.WriteFile(p, []byte(filepath.Base(p)), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Single file returns graph path even with empty cache.
	got, err := PlaceModelFiles("", "a.onnx", map[string]string{"a.onnx": graph})
	if err != nil || got != graph {
		t.Fatalf("single file = %q, %v, want %q", got, err, graph)
	}

	// Zero or two files with empty cache fails.
	if _, err := PlaceModelFiles("", "a.onnx", map[string]string{}); err == nil {
		t.Error("empty files with empty cache succeeded")
	}
	if _, err := PlaceModelFiles("", "a.onnx", map[string]string{"a.onnx": graph, "a.onnx_data": data1}); err == nil {
		t.Error("two files with empty cache succeeded")
	}

	// Distinct file sets produce distinct cache folders and hardlink sources.
	cacheDir := filepath.Join(root, "cache")
	p1, err := PlaceModelFiles(cacheDir, "a.onnx", map[string]string{"a.onnx": graph, "a.onnx_data": data1})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := PlaceModelFiles(cacheDir, "a.onnx", map[string]string{"a.onnx": graph, "a.onnx_data": data2})
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 {
		t.Errorf("distinct external data maps collided at %q", p1)
	}
	probe := filepath.Join(root, "link-probe")
	if err := os.Link(graph, probe); err == nil {
		srcInfo, err := os.Stat(graph)
		if err != nil {
			t.Fatal(err)
		}
		dstInfo, err := os.Stat(p1)
		if err != nil {
			t.Fatal(err)
		}
		if !os.SameFile(srcInfo, dstInfo) {
			t.Error("PlaceModelFiles copied instead of hardlinking on same filesystem")
		}
	} else {
		gotBody, err := os.ReadFile(p1)
		if err != nil || string(gotBody) != "a.onnx" {
			t.Errorf("copied graph = %q, %v, want %q", gotBody, err, "a.onnx")
		}
	}

	// Cache path that is a regular file causes lockDir to fail.
	if _, err := PlaceModelFiles(graph, "a.onnx", map[string]string{"a.onnx": graph, "a.onnx_data": data1}); err == nil {
		t.Error("PlaceModelFiles succeeded with regular file as cache dir")
	}

	// Non-local relative path fails in linkGraphFiles and propagates.
	if _, err := PlaceModelFiles(cacheDir, "onnx/a.onnx", map[string]string{"onnx/a.onnx": graph, "../escape.bin": data1}); err == nil {
		t.Error("PlaceModelFiles accepted non-local external file")
	}

	// Existing destination file is skipped without stopping remaining files.
	for i := range 20 {
		sub := filepath.Join(root, fmt.Sprintf("skip-%d", i))
		if err := os.MkdirAll(sub, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "a.onnx"), []byte("existing"), 0o600); err != nil {
			t.Fatal(err)
		}
		err := linkGraphFiles(sub, ".", map[string]string{
			"a.onnx": filepath.Join(root, "does-not-exist"),
			"b.bin":  data1,
		})
		if err != nil {
			t.Fatalf("trial %d: linkGraphFiles = %v", i, err)
		}
		if _, err := os.Stat(filepath.Join(sub, "b.bin")); err != nil {
			t.Fatalf("trial %d: b.bin was not linked: %v", i, err)
		}
	}
}
