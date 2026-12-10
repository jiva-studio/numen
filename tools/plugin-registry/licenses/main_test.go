package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/google/licensecheck"
)

const mitText = `MIT License

Copyright (c) 2026 Example Author

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`

func writeFile(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestListLicensesReadsTheLicenseFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "LICENSE", mitText)
	writeFile(t, dir, "README.md", "# Example\n")

	ids, err := listLicenses(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []string{"MIT"}) {
		t.Fatalf("ids = %v, want [MIT]", ids)
	}
}

func TestListLicensesIgnoresTextThatIsNotALicense(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "LICENSE.md", "All rights reserved by the author.\n")

	ids, err := listLicenses(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 0 {
		t.Fatalf("ids = %v, want none", ids)
	}
}

func TestListLicensesOfAFolderWithNoLicenseFileIsEmpty(t *testing.T) {
	ids, err := listLicenses(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 0 {
		t.Fatalf("ids = %v, want none", ids)
	}
}

func TestListLicensesMissingDirectoryReturnsError(t *testing.T) {
	ids, err := listLicenses(filepath.Join(t.TempDir(), "does-not-exist"))
	if err == nil {
		t.Fatalf("listLicenses() = %v, nil; want error", ids)
	}
	if ids != nil {
		t.Errorf("listLicenses() ids = %v, want nil", ids)
	}
}

func TestListLicensesSkipsDirectoriesAndNonLicenseFilesBeforeMatch(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "LICENSE"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "AAA-README.md", mitText)
	writeFile(t, dir, "LICENSE.txt", mitText)

	ids, err := listLicenses(dir)
	if err != nil {
		t.Fatalf("listLicenses() unexpected error = %v", err)
	}
	if !reflect.DeepEqual(ids, []string{"MIT"}) {
		t.Fatalf("ids = %v, want [MIT]", ids)
	}
}

func TestListLicensesIgnoresNonLicenseFileContainingLicenseText(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "README.md", mitText)

	ids, err := listLicenses(dir)
	if err != nil {
		t.Fatalf("listLicenses() unexpected error = %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("ids = %v, want none", ids)
	}
}

func TestListLicensesUnreadableFileReturnsError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "missing-target"), filepath.Join(dir, "LICENSE")); err != nil {
		t.Fatal(err)
	}

	ids, err := listLicenses(dir)
	if err == nil {
		t.Fatalf("listLicenses() = %v, nil; want error", ids)
	}
	if ids != nil {
		t.Errorf("listLicenses() ids = %v, want nil", ids)
	}
}

func TestListLicensesContinuesPastLowCoverageFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "COPYING", "All rights reserved.\n")
	writeFile(t, dir, "LICENSE", mitText)

	ids, err := listLicenses(dir)
	if err != nil {
		t.Fatalf("listLicenses() unexpected error = %v", err)
	}
	if !reflect.DeepEqual(ids, []string{"MIT"}) {
		t.Fatalf("ids = %v, want [MIT]", ids)
	}
}

func buildTextWithCoverage(t *testing.T, base string, low, high float64) string {
	t.Helper()
	lo, hi := 0, 4000
	for lo < hi {
		mid := (lo + hi) / 2
		candidate := base + strings.Repeat(" x", mid)
		if licensecheck.Scan([]byte(candidate)).Percent >= high {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	var fallback string
	for n := lo; n <= lo+30; n++ {
		candidate := base + strings.Repeat(" x", n)
		p := licensecheck.Scan([]byte(candidate)).Percent
		if p == low {
			return candidate
		}
		if fallback == "" && p >= low && p < high {
			fallback = candidate
		}
	}
	if fallback != "" {
		return fallback
	}
	t.Fatalf("could not build text with coverage in [%v, %v)", low, high)
	return ""
}

func buildExactCoverageText(t *testing.T, base string, target float64) string {
	t.Helper()
	lo, hi := 0, 4000
	for lo < hi {
		mid := (lo + hi) / 2
		candidate := base + strings.Repeat(" x", mid)
		if licensecheck.Scan([]byte(candidate)).Percent > target {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	candidate := base + strings.Repeat(" x", lo)
	if got := licensecheck.Scan([]byte(candidate)).Percent; got != target {
		t.Fatalf("coverage = %v, want exact %v", got, target)
	}
	return candidate
}

func TestListLicensesEnforcesMinCoverageBoundary(t *testing.T) {
	belowDir := t.TempDir()
	belowText := buildTextWithCoverage(t, mitText, 74.01, 75.0)
	if cov := licensecheck.Scan([]byte(belowText)); cov.Percent <= minCoverage-1 || cov.Percent >= minCoverage {
		t.Fatalf("below fixture coverage = %v, want in (%v, %v)", cov.Percent, minCoverage-1, minCoverage)
	}
	writeFile(t, belowDir, "LICENSE", belowText)
	belowIDs, err := listLicenses(belowDir)
	if err != nil {
		t.Fatalf("listLicenses(below) unexpected error = %v", err)
	}
	if len(belowIDs) != 0 {
		t.Fatalf("belowIDs = %v, want none", belowIDs)
	}

	exactDir := t.TempDir()
	exactText := buildExactCoverageText(t, strings.Repeat(mitText, 3), minCoverage)
	if cov := licensecheck.Scan([]byte(exactText)); cov.Percent != minCoverage {
		t.Fatalf("exact fixture coverage = %v, want %v", cov.Percent, float64(minCoverage))
	}
	writeFile(t, exactDir, "LICENSE", exactText)
	exactIDs, err := listLicenses(exactDir)
	if err != nil {
		t.Fatalf("listLicenses(exact) unexpected error = %v", err)
	}
	if !reflect.DeepEqual(exactIDs, []string{"MIT"}) {
		t.Fatalf("exactIDs = %v, want [MIT]", exactIDs)
	}
}

func TestListLicensesSortsDistinctIDs(t *testing.T) {
	rootLicense, err := os.ReadFile("../../../LICENSE")
	if err != nil {
		t.Fatalf("read repo LICENSE: %v", err)
	}
	dir := t.TempDir()
	writeFile(t, dir, "COPYING", string(rootLicense))
	writeFile(t, dir, "LICENSE", mitText)

	for range 20 {
		ids, err := listLicenses(dir)
		if err != nil {
			t.Fatalf("listLicenses() unexpected error = %v", err)
		}
		if len(ids) < 2 {
			t.Fatalf("ids = %v, want at least 2 distinct licenses", ids)
		}
		if !sort.StringsAreSorted(ids) {
			t.Fatalf("ids = %v, want sorted order", ids)
		}
	}
}

func TestMainWritesJSONMapForDirectories(t *testing.T) {
	dirA := t.TempDir()
	writeFile(t, dirA, "LICENSE", mitText)
	dirB := t.TempDir()

	origArgs := os.Args
	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Args = origArgs
		os.Stdout = origStdout
		for _, end := range []*os.File{r, w} {
			if err := end.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
				t.Error(err)
			}
		}
	})

	os.Args = []string{"licenses", dirA, dirB}
	os.Stdout = w
	main()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string][]string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("unmarshal stdout %q: %v", string(out), err)
	}
	want := map[string][]string{
		dirA: {"MIT"},
		dirB: {},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("main() JSON = %#v, want %#v", got, want)
	}
}

func TestMainExitsWithErrorWhenDirectoryIsMissing(t *testing.T) {
	if missing := os.Getenv("LICENSES_MAIN_MISSING_DIR"); missing != "" {
		os.Args = []string{"licenses", missing}
		main()
		return
	}
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMainExitsWithErrorWhenDirectoryIsMissing$")
	cmd.Env = append(os.Environ(), "LICENSES_MAIN_MISSING_DIR="+missing)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("main() exit = %v (stderr=%q), want exit code 1", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "does-not-exist") {
		t.Errorf("stderr = %q, want missing path in message", stderr.String())
	}
}

func TestMainExitsWithErrorWhenStdoutWriteFails(t *testing.T) {
	if dir := os.Getenv("LICENSES_MAIN_CLOSED_STDOUT_DIR"); dir != "" {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(r.Close(), w.Close()); err != nil {
			t.Fatal(err)
		}
		os.Stdout = w
		os.Args = []string{"licenses", dir}
		main()
		return
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMainExitsWithErrorWhenStdoutWriteFails$")
	cmd.Env = append(os.Environ(), "LICENSES_MAIN_CLOSED_STDOUT_DIR="+dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("main() exit = %v (stderr=%q), want exit code 1", err, stderr.String())
	}
	if strings.TrimSpace(stderr.String()) == "" {
		t.Errorf("stderr is empty, want encode error message")
	}
}
