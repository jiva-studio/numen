package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"connectrpc.com/connect"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const chatUsage = "usage: numen chat [--row <connection>] <text>"

// Chat is the shape of the operation the chat command asks: its name, the payload of one question and the text
// of a data frame of the answer. The application gives it, because the core reads no operation contract.
type Chat struct {
	Operation    string
	EncodeText   func(text string) ([]byte, error)
	DecodeAnswer func(frame []byte) (string, error)
}

type chatCommand struct {
	session Session
}

func (chatCommand) Name() string { return "chat" }

func (chatCommand) Synopsis() string {
	return "  numen chat [--row <connection>] <text>   ask the running serve one question through the connections of the application"
}

func (c chatCommand) Run(ctx context.Context, term terminal, args []string) error {
	fs := flag.NewFlagSet("chat", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	row := fs.String("row", "", "the connection asked, and no other")
	if err := fs.Parse(args); err != nil || fs.NArg() == 0 {
		return errors.New(chatUsage)
	}
	shape := c.session.GetChat()
	payload, err := shape.EncodeText(strings.Join(fs.Args(), " "))
	if err != nil {
		return err
	}
	request := &v1.ConnectionCallServiceCallRequest{
		PluginId: settingsdomain.AppOwner, Operation: shape.Operation, Payload: payload, Priority: v1.Priority_PRIORITY_INTERACTIVE,
	}
	if *row != "" {
		request.PreferredRow = &v1.PreferredRow{ConnectionId: *row, IsExclusive: true}
	}
	client := newSocketClient(c.session.GetSocket())
	defer client.CloseIdleConnections()
	stream, err := numenv1connect.NewConnectionCallServiceClient(client, socketBase).Call(ctx, connect.NewRequest(request))
	if err != nil {
		return err
	}
	r := newReporter(term.out)
	err = writeAnswer(r, stream, shape.DecodeAnswer)
	return errors.Join(err, stream.Close(), r.Err())
}

func writeAnswer(r *reporter, stream *connect.ServerStreamForClient[v1.ConnectionCallServiceCallResponse], decode func([]byte) (string, error)) error {
	for stream.Receive() {
		switch frame := stream.Msg().GetFrame().(type) {
		case *v1.ConnectionCallServiceCallResponse_Data:
			text, err := decode(frame.Data)
			if err != nil {
				return err
			}
			r.Print(text)
		case *v1.ConnectionCallServiceCallResponse_Done:
			r.Print("\n")
			return nil
		case *v1.ConnectionCallServiceCallResponse_Failure:
			return formatCallFailure(frame.Failure)
		}
	}
	if err := stream.Err(); err != nil {
		return err
	}
	return errors.New("the answer ended before it was done")
}

func formatCallFailure(failure *v1.CallFailure) error {
	reasons := []string{strings.ToLower(strings.TrimPrefix(failure.GetError().String(), "ERROR_CODE_"))}
	if failure.GetDetail() != "" {
		reasons = append(reasons, failure.GetDetail())
	}
	for _, one := range failure.GetFailures() {
		reasons = append(reasons, fmt.Sprintf("%s: %s", one.GetConnectionName(), one.GetReason()))
	}
	return fmt.Errorf("the chat failed: %s", strings.Join(reasons, "; "))
}
