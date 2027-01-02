// Package logwriter serves LogService to the plugins that call the host.
package logwriter

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/convert"
)

var errNoLogs = errors.New("the host keeps no log entries for plugins")

// Writer records a structured log entry reported by a plugin backend.
type Writer interface {
	Execute(entry logs.Entry) error
}

// Authority tells which plugin made a call.
type Authority interface {
	Authenticate(header string) (string, error)
}

// Mount serves LogService on mux. getWriter gives the writer the host lends, nil while it lends none.
func Mount(mux *http.ServeMux, auth Authority, getWriter func() Writer, gate connect.HandlerOption) {
	mux.Handle(numenv1connect.NewLogServiceHandler(&endpoint{auth: auth, getWriter: getWriter}, gate))
}

// endpoint answers the calls of LogService a plugin backend makes about itself. The plugin is
// the one the token names; a source in the request is ignored.
type endpoint struct {
	numenv1connect.UnimplementedLogServiceHandler

	auth      Authority
	getWriter func() Writer
}

func (e *endpoint) WriteLog(
	_ context.Context, req *connect.Request[v1.WriteLogRequest],
) (*connect.Response[v1.WriteLogResponse], error) {
	pluginID, err := e.auth.Authenticate(req.Header().Get("Authorization"))
	if err != nil {
		return nil, err
	}
	writer := e.getWriter()
	if writer == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errNoLogs)
	}
	entry := convert.ReadLogEntry(req.Msg)
	entry.Source = pluginID
	if err := writer.Execute(entry); err != nil {
		if errors.Is(err, logs.ErrEmptyMessage) {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&v1.WriteLogResponse{}), nil
}
