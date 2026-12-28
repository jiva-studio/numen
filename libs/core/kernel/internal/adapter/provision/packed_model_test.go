package provision

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func packModel(t *testing.T, data []byte) []byte {
	t.Helper()
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}

func TestAPackedModelIsStoredUnpackedOnly(t *testing.T) {
	packed := packModel(t, getEncoderBytes())
	server, requests := serveFiles(t, map[string][]byte{"/en-ru.tzf.gz": packed})
	provisioner := newTestProvisioner(t, false)
	provisioner.cfg.Client = server.Client()
	req := newModelRequirement(server.URL+"/en-ru.tzf.gz", packed)
	planned, state, err := provisioner.Resolve(req)
	if err != nil || state != plugin.DependencyStateMissing {
		t.Fatalf("before the download: %q, %v", state, err)
	}

	for range 2 {
		resolved, err := provisioner.Provision(t.Context(), req, nil)
		if err != nil {
			t.Fatal(err)
		}
		if resolved.PrimaryPath != planned.PrimaryPath || filepath.Base(resolved.PrimaryPath) != "en-ru.tzf" {
			t.Errorf("the model is %q, want the planned %q", resolved.PrimaryPath, planned.PrimaryPath)
		}
		if got := readModelFile(t, resolved.PrimaryPath); !bytes.Equal(got, getEncoderBytes()) {
			t.Errorf("the model holds %q, want it unpacked", got)
		}
	}

	if requests.Load() != 1 {
		t.Errorf("requests = %d, want one", requests.Load())
	}
	if stored := listStoredFiles(t, provisioner.cfg.Dir); slices.ContainsFunc(stored, func(path string) bool { return filepath.Ext(path) == ".gz" }) {
		t.Errorf("the folder keeps the packed file: %v", stored)
	}
}

func TestTheDownloadOfAPackedModelResumes(t *testing.T) {
	packed := packModel(t, getEncoderBytes())
	var ranges []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		http.ServeContent(w, r, "en-ru.tzf.gz", time.Time{}, bytes.NewReader(packed))
	}))
	defer server.Close()
	provisioner := newTestProvisioner(t, false)
	provisioner.cfg.Client = server.Client()
	req := newModelRequirement(server.URL+"/en-ru.tzf.gz", packed)
	dir, err := provisioner.getDir(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, tempPrefix+"left-over"), packed[:20], 0o600)); err != nil {
		t.Fatal(err)
	}

	resolved, err := provisioner.Provision(t.Context(), req, nil)

	if err != nil {
		t.Fatal(err)
	}
	if got := readModelFile(t, resolved.PrimaryPath); !bytes.Equal(got, getEncoderBytes()) {
		t.Errorf("the model holds %q, want it whole", got)
	}
	if !slices.Equal(ranges, []string{"bytes=20-"}) {
		t.Errorf("Range headers = %q, want bytes=20-", ranges)
	}
}

func TestAFailedUnpackingStoresNoModel(t *testing.T) {
	large := packModel(t, bytes.Repeat([]byte("a"), 5000))
	for name, served := range map[string][]byte{"not packed": []byte("plain bytes"), "above the size limit": large} {
		t.Run(name, func(t *testing.T) {
			server, _ := serveFiles(t, map[string][]byte{"/en.tzf.gz": served})
			provisioner := newTestProvisioner(t, false)
			provisioner.cfg.Client, provisioner.cfg.MaxBytes = server.Client(), 1000
			req := newModelRequirement(server.URL+"/en.tzf.gz", served)

			if _, err := provisioner.Provision(t.Context(), req, nil); err == nil {
				t.Fatal("a model that cannot be unpacked was provisioned")
			}

			if _, state, err := provisioner.Resolve(req); err != nil || state != plugin.DependencyStateMissing {
				t.Errorf("after the failure: %q, %v, want missing", state, err)
			}
			if stored := listStoredFiles(t, provisioner.cfg.Dir); slices.ContainsFunc(stored, func(path string) bool {
				return filepath.Ext(path) == ".gz" || strings.HasPrefix(filepath.Base(path), tempPrefix)
			}) {
				t.Errorf("the folder keeps the bad download: %v", stored)
			}
		})
	}
}

func TestADownloadedModelThatCannotBeWrittenUnpackedIsNotDownloadedAgain(t *testing.T) {
	packed := packModel(t, getEncoderBytes())
	var ranges []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		http.ServeContent(w, r, "en-ru.tzf.gz", time.Time{}, bytes.NewReader(packed))
	}))
	defer server.Close()
	provisioner := newTestProvisioner(t, false)
	provisioner.cfg.Client = server.Client()
	req := newModelRequirement(server.URL+"/en-ru.tzf.gz", packed)
	dir, err := provisioner.getDir(req)
	if err != nil {
		t.Fatal(err)
	}
	// A folder with a file in it cannot be replaced by the unpacked model.
	blocked := filepath.Join(dir, "en-ru.tzf")
	if err := errors.Join(os.MkdirAll(blocked, 0o755), os.WriteFile(filepath.Join(blocked, "file"), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	if _, err := provisioner.Provision(t.Context(), req, nil); err == nil {
		t.Fatal("the model was written over a folder")
	}
	if err := os.RemoveAll(blocked); err != nil {
		t.Fatal(err)
	}

	resolved, err := provisioner.Provision(t.Context(), req, nil)

	if err != nil {
		t.Fatal(err)
	}
	if got := readModelFile(t, resolved.PrimaryPath); !bytes.Equal(got, getEncoderBytes()) {
		t.Errorf("the model holds %q, want it whole", got)
	}
	if want := []string{"", fmt.Sprintf("bytes=%d-", len(packed))}; !slices.Equal(ranges, want) {
		t.Errorf("Range headers = %q, want %q", ranges, want)
	}
}
