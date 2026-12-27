package core

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// fileTextPlugin is the plugin that makes the text of a file on the phone, in the tests of the file text filter.
const fileTextPlugin = "md.example.file-text"

func serveFileTextCall(t *testing.T, core *coreBehindFilter, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	answer := httptest.NewRecorder()
	limitFileTextCalls(filterToken, fileTextPlugin, core).ServeHTTP(answer, request)
	return answer
}

func TestTheTextOfAFileIsMadeByThePluginOfThePhone(t *testing.T) {
	for _, contentType := range []string{"application/json", "application/proto"} {
		asked := &v1.RunPluginCommandRequest{Command: command.CreateText, Path: "Scans/receipt.pdf"}
		var body []byte
		var err error
		if contentType == "application/proto" {
			body, err = proto.Marshal(asked)
		} else {
			body, err = protojson.Marshal(asked)
		}
		if err != nil {
			t.Fatal(err)
		}
		core := &coreBehindFilter{t: t}

		answer := serveFileTextCall(t, core, newFilterRequest(t, numenv1connect.CommandServiceRunPluginCommandProcedure, contentType, bytes.NewReader(body), true))

		if answer.Code != http.StatusOK || core.calls != 1 {
			t.Fatalf("making the text as %s answered %d after %d calls of the core", contentType, answer.Code, core.calls)
		}
		passed := &v1.RunPluginCommandRequest{}
		if contentType == "application/proto" {
			err = proto.Unmarshal(core.body, passed)
		} else {
			err = protojson.Unmarshal(core.body, passed)
		}
		if err != nil || passed.GetPluginId() != fileTextPlugin || passed.GetPath() != "Scans/receipt.pdf" {
			t.Errorf("the core got %q as %s, want the command for %s: %v", core.body, contentType, fileTextPlugin, err)
		}
		if core.request.ContentLength != int64(len(core.body)) {
			t.Errorf("the core got %d bytes of a request that says it has %d", len(core.body), core.request.ContentLength)
		}
	}
}

func TestAFileTextCommandThePhoneCannotReadIsNotRun(t *testing.T) {
	body := cutAfterMessage(t, &v1.RunPluginCommandRequest{Command: command.CreateText, Path: "Scans/receipt.pdf"})
	core := &coreBehindFilter{t: t}

	answer := serveFileTextCall(t, core, newFilterRequest(t, numenv1connect.CommandServiceRunPluginCommandProcedure, "application/proto", bytes.NewReader(body), true))

	if answer.Code != http.StatusBadRequest || core.calls != 0 {
		t.Errorf("a binary command cut after its path answered %d after %d calls of the core, want %d and none", answer.Code, core.calls, http.StatusBadRequest)
	}
}

func TestACommandWithoutTheTokenReachesTheCoreToBeRefused(t *testing.T) {
	core := &coreBehindFilter{t: t, status: http.StatusUnauthorized}

	answer := serveFileTextCall(t, core, newFilterRequest(t, numenv1connect.CommandServiceRunPluginCommandProcedure, "application/json", strings.NewReader(`{"command":"sync.now"}`), false))

	if answer.Code != http.StatusUnauthorized || core.calls != 1 {
		t.Errorf("a command without the token answered %d after %d calls of the core, want the refusal of the core", answer.Code, core.calls)
	}
}
