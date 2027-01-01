package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const beesPlugin = "md.numen.bees"

// runningServe is the other process: a serve that answers on its socket with the handler of the window, here a
// service of a plugin and the connection calls of the application.
type runningServe struct {
	numenv1connect.UnimplementedConnectionCallServiceHandler

	socket  string
	mu      sync.Mutex
	asked   []*v1.ConnectionCallServiceCallRequest
	answer  []string
	failure *v1.CallFailure
}

func startServe(t *testing.T, answer []string, failure *v1.CallFailure) *runningServe {
	t.Helper()
	serve := &runningServe{socket: getSocketPath(t), answer: answer, failure: failure}
	mux := http.NewServeMux()
	mux.HandleFunc("/md.numen.bees/CountHives", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Error(w, `{"hives":3,"asked":`+string(body)+`}`, http.StatusOK)
	})
	mux.HandleFunc("/md.numen.bees/OpenHive", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"code":"not_found","message":"no hive 9"}`, http.StatusNotFound)
	})
	mux.Handle(numenv1connect.NewConnectionCallServiceHandler(serve))
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "unix", serve.socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		if err := errors.Join(server.Close(), <-served); !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	})
	return serve
}

func (s *runningServe) Call(
	_ context.Context, request *connect.Request[v1.ConnectionCallServiceCallRequest],
	stream *connect.ServerStream[v1.ConnectionCallServiceCallResponse],
) error {
	s.mu.Lock()
	s.asked = append(s.asked, request.Msg)
	answer, failure := s.answer, s.failure
	s.mu.Unlock()
	if failure != nil {
		return stream.Send(&v1.ConnectionCallServiceCallResponse{Frame: &v1.ConnectionCallServiceCallResponse_Failure{Failure: failure}})
	}
	for _, word := range answer {
		if err := stream.Send(&v1.ConnectionCallServiceCallResponse{Frame: &v1.ConnectionCallServiceCallResponse_Data{Data: []byte(word)}}); err != nil {
			return err
		}
	}
	return stream.Send(&v1.ConnectionCallServiceCallResponse{Frame: &v1.ConnectionCallServiceCallResponse_Done{Done: nil}})
}

func (s *runningServe) listAskedCalls() []*v1.ConnectionCallServiceCallRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked
}

func (s *session) ask(serve *runningServe, out io.Writer, args ...string) error {
	return cli.Run(s.t.Context(), out, io.Discard, append(s.base, args...), func(where cli.Locations) cli.Session {
		stub := s.depsOver(where, s.parts(where))
		stub.Socket = serve.socket
		stub.FindPlugin = func(service string) (string, bool) { return beesPlugin, service == beesPlugin }
		stub.Chat = cli.Chat{
			Operation:    "bees.chat",
			EncodeText:   func(text string) ([]byte, error) { return []byte("question: " + text), nil },
			DecodeAnswer: func(frame []byte) (string, error) { return string(frame), nil },
		}
		return stub.session()
	})
}

func TestPluginCall_PrintsTheAnswerOfTheServiceOfThePlugin(t *testing.T) {
	s := newSession(t)
	serve := startServe(t, nil, nil)
	var out bytes.Buffer
	if err := s.ask(serve, &out, "plugin", "call", beesPlugin, beesPlugin, "CountHives", `{"meadow":"north"}`); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), `{"hives":3,"asked":{"meadow":"north"}}`+"\n"; got != want {
		t.Errorf("plugin call printed %q, want %q", got, want)
	}
}

func TestPluginCall_SendsAnEmptyRequestWithoutJSON(t *testing.T) {
	s := newSession(t)
	serve := startServe(t, nil, nil)
	var out bytes.Buffer
	if err := s.ask(serve, &out, "plugin", "call", beesPlugin, beesPlugin, "CountHives"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"asked":{}`) {
		t.Errorf("plugin call printed %q, want the answer to {}", out.String())
	}
}

func TestPluginCall_Refuses(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"a service another plugin serves", []string{beesPlugin + ".other", beesPlugin, "CountHives"}, "is served by md.numen.bees"},
		{"a service no plugin serves", []string{"md.numen.wasps", "md.numen.wasps", "CountNests"}, "no enabled plugin serves md.numen.wasps"},
		{"a request that is not JSON", []string{beesPlugin, beesPlugin, "CountHives", "{meadow"}, "not JSON"},
		{"what the service refuses", []string{beesPlugin, beesPlugin, "OpenHive", `{"hive":9}`}, "not_found: no hive 9"},
		{"a call without a method", []string{beesPlugin, beesPlugin}, "usage: numen plugin call"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newSession(t)
			serve := startServe(t, nil, nil)
			err := s.ask(serve, io.Discard, append([]string{"plugin", "call"}, c.args...)...)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("plugin call: %v; want an error with %q", err, c.want)
			}
		})
	}
}

func TestPluginCall_ReportsThatNoServeAnswers(t *testing.T) {
	s := newSession(t)
	serve := &runningServe{socket: getSocketPath(t)}
	err := s.ask(serve, io.Discard, "plugin", "call", beesPlugin, beesPlugin, "CountHives")
	if err == nil || !strings.Contains(err.Error(), "no numen serve answers on the socket") {
		t.Errorf("plugin call without a serve: %v", err)
	}
}

func TestChat_PrintsTheAnswerOfTheConnectionsOfTheApplication(t *testing.T) {
	s := newSession(t)
	serve := startServe(t, []string{"The bees ", "are ", "calm."}, nil)
	var out bytes.Buffer
	if err := s.ask(serve, &out, "chat", "How", "are", "the", "bees?"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "The bees are calm.\n" {
		t.Errorf("chat printed %q", out.String())
	}
	asked := serve.listAskedCalls()
	if len(asked) != 1 {
		t.Fatalf("the serve was asked %d times, want once", len(asked))
	}
	call := asked[0]
	if call.GetPluginId() != "app" || call.GetOperation() != "bees.chat" || string(call.GetPayload()) != "question: How are the bees?" {
		t.Errorf("chat asked %v", call)
	}
	if call.GetPreferredRow() != nil {
		t.Errorf("chat without a row asked the row %v", call.GetPreferredRow())
	}
}

func TestChat_AsksTheNamedConnectionAlone(t *testing.T) {
	s := newSession(t)
	serve := startServe(t, []string{"Calm."}, nil)
	if err := s.ask(serve, io.Discard, "chat", "--row", "meadow-model", "How are the bees?"); err != nil {
		t.Fatal(err)
	}
	row := serve.listAskedCalls()[0].GetPreferredRow()
	if row.GetConnectionId() != "meadow-model" || !row.GetIsExclusive() {
		t.Errorf("chat with a row asked %v", row)
	}
}

func TestChat_ReportsTheFailureOfEveryConnection(t *testing.T) {
	s := newSession(t)
	serve := startServe(t, nil, &v1.CallFailure{
		Error:    v1.ErrorCode_ERROR_CODE_UNAVAILABLE,
		Failures: []*v1.CallRowFailure{{ConnectionName: "Meadow model", Reason: "the server is down"}},
	})
	err := s.ask(serve, io.Discard, "chat", "How are the bees?")
	if err == nil || !strings.Contains(err.Error(), "Meadow model: the server is down") {
		t.Errorf("chat: %v; want the failure of the connection", err)
	}
}

func TestChat_RefusesNoText(t *testing.T) {
	s := newSession(t)
	serve := startServe(t, nil, nil)
	if err := s.ask(serve, io.Discard, "chat", "--row", "meadow-model"); err == nil || !strings.Contains(err.Error(), "usage: numen chat") {
		t.Errorf("chat without text: %v", err)
	}
}

func TestChatRejectsAnUnknownFlagBeforeSendingTheQuestion(t *testing.T) {
	s := newSession(t)
	serve := startServe(t, nil, nil)
	err := s.ask(serve, io.Discard, "chat", "--unknown", "How are the bees?")
	if err == nil || err.Error() != "usage: numen chat [--row <connection>] <text>" {
		t.Errorf("chat returned %v, want the usage", err)
	}
	if asked := serve.listAskedCalls(); len(asked) != 0 {
		t.Errorf("chat sent %d questions after a flag error", len(asked))
	}
}

func TestChatReturnsTheCodecError(t *testing.T) {
	serve := startServe(t, []string{"Calm."}, nil)
	deps := stubSession{
		Socket: serve.socket,
		Chat: cli.Chat{
			Operation:    "bees.chat",
			EncodeText:   func(string) ([]byte, error) { return nil, errRefused },
			DecodeAnswer: func([]byte) (string, error) { return "", errRefused },
		},
	}
	out, err := runWithDeps(deps, "chat", "How are the bees?")
	if !errors.Is(err, errRefused) || out != "" || len(serve.listAskedCalls()) != 0 {
		t.Errorf("chat with a failed encoder printed %q, error %v, sent %d questions", out, err, len(serve.listAskedCalls()))
	}
	deps.Chat.EncodeText = func(text string) ([]byte, error) { return []byte(text), nil }
	out, err = runWithDeps(deps, "chat", "How are the bees?")
	if !errors.Is(err, errRefused) || out != "" || len(serve.listAskedCalls()) != 1 {
		t.Errorf("chat with a failed decoder printed %q, error %v, sent %d questions", out, err, len(serve.listAskedCalls()))
	}
}

func TestChatReturnsTheConnectionError(t *testing.T) {
	s := newSession(t)
	serve := &runningServe{socket: getSocketPath(t)}
	var out bytes.Buffer
	err := s.ask(serve, &out, "chat", "How are the bees?")
	if err == nil || !strings.Contains(err.Error(), "no numen serve answers on the socket") || out.Len() != 0 {
		t.Errorf("chat printed %q, error %v", out.String(), err)
	}
}
