package cloud_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
)

// requestTimeout stands for the whole-call timeout of the client of short calls.
const requestTimeout = 200 * time.Millisecond

type slowExport struct {
	syncv1connect.UnimplementedAccountServiceHandler
}

func (slowExport) ExportAccount(ctx context.Context, _ *connect.Request[syncv1.ExportAccountRequest], stream *connect.ServerStream[syncv1.ExportAccountResponse]) error {
	for _, chunk := range []string{`{"vaults":`, `[]`, `}`} {
		if err := stream.Send(&syncv1.ExportAccountResponse{Data: []byte(chunk)}); err != nil {
			return err
		}
		select {
		case <-time.After(requestTimeout):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func TestExportAccount_ReadsAnExportLongerThanTheTimeoutOfAShortCall(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(syncv1connect.NewAccountServiceHandler(slowExport{}, connect.WithInterceptors(syncprotocol.NewVersionHandlerInterceptor(syncprotocol.Version))))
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
