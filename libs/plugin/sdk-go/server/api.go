package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

// ErrorCode names why an API method failed. The codes are the Connect codes in snake case, so a
// client reads the error of a method the same way whether the method is declared by a schema or not.
type ErrorCode string

const (
	CodeInvalidArgument    ErrorCode = "invalid_argument"
	CodeNotFound           ErrorCode = "not_found"
	CodeAlreadyExists      ErrorCode = "already_exists"
	CodePermissionDenied   ErrorCode = "permission_denied"
	CodeFailedPrecondition ErrorCode = "failed_precondition"
	CodeUnavailable        ErrorCode = "unavailable"
	CodeInternal           ErrorCode = "internal"
)

func (c ErrorCode) getStatus() int {
	switch c {
	case CodeInvalidArgument:
		return http.StatusBadRequest
	case CodeNotFound:
		return http.StatusNotFound
	case CodeAlreadyExists:
		return http.StatusConflict
	case CodePermissionDenied:
		return http.StatusForbidden
	case CodeFailedPrecondition:
		return http.StatusPreconditionFailed
	case CodeUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// APIError is the failure of an API method, as the client reads it. Message is the key of a sentence
// in the locale files of the plugin, whose placeholders Params fills, or a technical text: the client shows the
// text of Code for it, and the plugin logs it.
type APIError struct {
	Code    ErrorCode         `json:"code"`
	Message string            `json:"message"`
	Params  map[string]string `json:"params,omitempty"`
}

// NewAPIError creates the failure of a method with the code and the message the client reads.
func NewAPIError(code ErrorCode, message string) *APIError {
	return &APIError{Code: code, Message: message}
}

func (e *APIError) Error() string {
	return string(e.Code) + ": " + e.Message
}

func createAPIError(err error) *APIError {
	if failure, ok := errors.AsType[*APIError](err); ok {
		return failure
	}
	return NewAPIError(CodeInternal, err.Error())
}

// API serves the JSON methods of a plugin under one service name. The name is declared in the
// manifest `services`; the host forwards every request whose path starts with it to the plugin with
// the host token, and a method is mounted at POST /<service>/<method>.
type API struct {
	register func(pattern string, handler http.Handler)
	service  string
	err      error
}

// NewAPI creates the API of the service name on the server. An invalid service name is reported by
// Err and no method is mounted.
func (s *Server) NewAPI(service string) *API {
	a := &API{register: s.RegisterAuthenticated, service: service}
	if service == "" || strings.ContainsAny(service, "/ {}") {
		a.err = fmt.Errorf("server: invalid API service name %q", service)
	}
	return a
}

// Err returns the first failure to mount the service or one of its methods, or nil.
func (a *API) Err() error {
	return a.err
}

type headerKey struct{}

// GetHeader returns the headers of the request a method is answering, such as the Numen-Vault
// header that names the vault the call works. It returns nil outside a method.
func GetHeader(ctx context.Context) http.Header {
	if header, ok := ctx.Value(headerKey{}).(http.Header); ok {
		return header
	}
	return nil
}

func withHeader(ctx context.Context, header http.Header) context.Context {
	return context.WithValue(ctx, headerKey{}, header)
}

func (a *API) mount(method string, handler http.Handler) {
	if a.err != nil {
		return
	}
	if method == "" || strings.ContainsAny(method, "/ {}") {
		a.err = fmt.Errorf("server: invalid API method name %q", method)
		return
	}
	a.register(http.MethodPost+" /"+a.service+"/"+method, handler)
}

// Handle mounts a method that reads one request and answers one response, both JSON. Unknown
// request fields are ignored and an empty body is a zero request. A method failing with an
// APIError answers its code; any other error answers internal.
func Handle[Req, Res any](a *API, method string, fn func(ctx context.Context, req Req) (Res, error)) {
	a.mount(method, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if err := readRequest(r.Body, &req); err != nil {
			writeFailure(w, r, NewAPIError(CodeInvalidArgument, err.Error()))
			return
		}
		res, err := fn(withHeader(r.Context(), r.Header), req)
		if err != nil {
			writeFailure(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		logWriteError(json.NewEncoder(w).Encode(res))
	}))
}

// Stream mounts a method that reads one request and sends any number of responses as
// Server-Sent Events: each response is a `data:` event holding its JSON, a failure is a final
// `error` event holding an APIError, and a method returning nil ends with an `end` event.
func Stream[Req, Res any](a *API, method string, fn func(ctx context.Context, req Req, send func(Res) error) error) {
	a.mount(method, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if err := readRequest(r.Body, &req); err != nil {
			writeFailure(w, r, NewAPIError(CodeInvalidArgument, err.Error()))
			return
		}
		flusher := http.NewResponseController(w)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		logWriteError(flusher.Flush())

		send := func(res Res) error {
			return writeEvent(w, flusher, "", res)
		}
		if err := fn(withHeader(r.Context(), r.Header), req, send); err != nil {
			if r.Context().Err() == nil {
				logFailure(r, err)
				logWriteError(writeEvent(w, flusher, "error", createAPIError(err)))
			}
			return
		}
		logWriteError(writeEvent(w, flusher, "end", struct{}{}))
	}))
}

func readRequest(body io.Reader, req any) error {
	err := json.NewDecoder(body).Decode(req)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func logFailure(r *http.Request, err error) {
	slog.Warn("server: API method failed", "method", r.URL.Path, "error", err)
}

func writeFailure(w http.ResponseWriter, r *http.Request, err error) {
	logFailure(r, err)
	failure := createAPIError(err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(failure.Code.getStatus())
	logWriteError(json.NewEncoder(w).Encode(failure))
}

func logWriteError(err error) {
	if err != nil {
		slog.Debug("server: write response", "error", err)
	}
}

func writeEvent(w http.ResponseWriter, flusher *http.ResponseController, name string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if name != "" {
		if _, err := fmt.Fprintf(w, "event: %s\n", name); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return err
	}
	return flusher.Flush()
}
