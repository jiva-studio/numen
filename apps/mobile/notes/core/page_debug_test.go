//go:build numen_debug

package core_test

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
)

func TestSetPageOriginAllowsThatOriginInsteadOfThePage(t *testing.T) {
	const devPage = "http://localhost:5173"
	core := core.NewCore()
	core.SetPageOrigin(devPage)
	port, err := core.Start(t.TempDir())
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	t.Cleanup(func() {
		http.DefaultClient.CloseIdleConnections()
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
	})

	url := fmt.Sprintf("http://127.0.0.1:%d/numen.v1.NoteService/CreateNote", port)
	for _, origin := range []string{devPage, page} {
		for _, method := range []string{http.MethodOptions, http.MethodPost} {
			req, err := http.NewRequestWithContext(t.Context(), method, url, bytes.NewReader([]byte(`{"title":"Anemone"}`)))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Origin", origin)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
			if method == http.MethodOptions {
				req.Header.Set("Access-Control-Request-Method", http.MethodPost)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("%s from %s: %v", method, origin, err)
			}
			if err := res.Body.Close(); err != nil {
				t.Fatal(err)
			}
			if got := res.Header.Get("Access-Control-Allow-Origin"); got != devPage {
				t.Errorf("a %s from %s is allowed %q, want %q", method, origin, got, devPage)
			}
		}
	}
}
