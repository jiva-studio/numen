package cloud_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
)

// requestTimeout stands for the whole-call timeout of the client of short calls.
const requestTimeout = 200 * time.Millisecond

// getExportChunks returns the three messages of the export, each a field 1 of bytes: its tag, its length and its bytes.
func getExportChunks() [][]byte {
	return [][]byte{
		append([]byte{0x0a, 10}, `{"vaults":`...),
		append([]byte{0x0a, 2}, `[]`...),
		append([]byte{0x0a, 1}, `}`...),
	}
}

func TestExportAccount_ReadsAnExportLongerThanTheTimeoutOfAShortCall(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(syncv1connect.AccountServiceExportAccountProcedure, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/connect+proto")
		w.WriteHeader(http.StatusOK)
		flusher, isFlusher := w.(http.Flusher)
		if !isFlusher {
			flusher = nil
		}
		stream := &watchStreamWriter{w: w, flusher: flusher}
		for _, chunk := range getExportChunks() {
			if err := stream.send(chunk); err != nil {
				return
			}
			select {
			case <-time.After(requestTimeout):
			case <-r.Context().Done():
				return
			}
		}
		if err := stream.end(""); err != nil {
			return
		}
	})
	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)
	account := cloud.NewAccountAPI(cloud.Config{
		Address: served.URL, HTTP: &http.Client{Timeout: requestTimeout}, Stream: &http.Client{}, Token: func() string { return "tok" },
	})

	document, err := account.ExportAccount(t.Context())

	if err != nil {
		t.Fatalf("ExportAccount = %v, want the whole document", err)
	}
	if got := string(document); got != `{"vaults":[]}` {
		t.Errorf("document = %q, want the three chunks", got)
	}
}
