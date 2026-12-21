package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

// The host of every request on the socket: the socket names the server, so the host is not read.
const socketBase = "http://numen"

const pluginCallUsage = "usage: numen plugin call <plugin-id> <service> <method> [json]"

var errNotServing = errors.New("no numen serve answers on the socket")

type pluginCallCommand struct {
	session Session
}

func (pluginCallCommand) Name() string { return "plugin" }

func (pluginCallCommand) Synopsis() string {
	return "  numen plugin call <plugin-id> <service> <method> [json]\n" +
		"                                           ask a service of a plugin of the running serve and print the answer"
}

func (c pluginCallCommand) Run(ctx context.Context, term terminal, args []string) error {
	if len(args) < 4 || len(args) > 5 || args[0] != "call" {
		return errors.New(pluginCallUsage)
	}
	pluginID, service, method := args[1], args[2], args[3]
	body := "{}"
	if len(args) == 5 {
		body = args[4]
	}
	if !json.Valid([]byte(body)) {
		return fmt.Errorf("the request is not JSON: %s", body)
	}
	serving, found := c.session.FindServicePlugin(service)
	if !found {
		return fmt.Errorf("no enabled plugin serves %s", service)
	}
	if serving != pluginID {
		return fmt.Errorf("%s is served by %s, not %s", service, serving, pluginID)
	}
	answer, err := postJSON(ctx, c.session.GetSocket(), "/"+service+"/"+method, body)
	if err != nil {
		return err
	}
	r := newReporter(term.out)
	r.Print(strings.TrimSuffix(string(answer), "\n"), "\n")
	return r.Err()
}

func newSocketClient(socket string) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			conn, err := dialer.DialContext(ctx, "unix", socket)
			if err != nil {
				return nil, fmt.Errorf("%w: %s: %w", errNotServing, socket, err)
			}
			return conn, nil
		},
	}}
}

func postJSON(ctx context.Context, socket, path, body string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, socketBase+path, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	client := newSocketClient(socket)
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	answer, err := io.ReadAll(response.Body)
	err = errors.Join(err, response.Body.Close())
	if err != nil {
		return nil, fmt.Errorf("read the answer: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return nil, parseCallError(response.StatusCode, answer)
	}
	return answer, nil
}

func parseCallError(status int, answer []byte) error {
	// A Connect handler writes {"code": ..., "message": ...}; any other answer is kept as it came.
	var failed struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(answer, &failed) == nil && failed.Code != "" {
		return fmt.Errorf("%s: %s", failed.Code, failed.Message)
	}
	return fmt.Errorf("the serve answered %d: %s", status, strings.TrimSpace(string(bytes.ToValidUTF8(answer, nil))))
}
