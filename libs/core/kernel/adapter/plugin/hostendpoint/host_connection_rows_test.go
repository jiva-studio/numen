package hostendpoint

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
)

// meadowRows are the rows of llm.chat of md.numen.b: the connection Meadow with its model field.
type meadowRows struct {
	plugin string
	asked  []string
}

func (r *meadowRows) ListRows(pluginID, operation string) ([]modelcall.Row, error) {
	r.plugin = pluginID
	r.asked = append(r.asked, operation)
	if pluginID != "md.numen.b" || operation != "llm.chat" {
		return []modelcall.Row{}, nil
	}
	return []modelcall.Row{{
		ConnectionID: "c-meadow", ConnectionName: "Meadow", Options: map[string]string{},
		Fields: []modelcall.RowField{{Key: "model", Title: "Model", OptionsFrom: "llm.models", IsRequired: true}},
	}}, nil
}

func (r *meadowRows) ListRowOptions(
	_ context.Context, pluginID, operation, connectionID, field string, _ map[string]string,
) ([]modelcall.Option, error) {
	r.plugin = pluginID
	if operation != "llm.chat" || connectionID != "c-meadow" || field != "model" {
		return nil, connection.ErrNotFound
	}
	return []modelcall.Option{{Value: "wren-2", Title: "Wren 2", Group: "Birds"}}, nil
}

func newRowsClient(t *testing.T, rows RowLists, token string) numenv1connect.ConnectionCallServiceClient {
	t.Helper()
	fakeCallers := newCallers()
	fakeCallers.rowLists = rows
	client, _ := newConnectionClientFor(t, fakeCallers, token)
	return client
}

func TestListRowsWithoutAKnownTokenIsUnauthenticated(t *testing.T) {
	rows := &meadowRows{}
	client := newRowsClient(t, rows, "token-unknown")

	_, err := client.ListRows(t.Context(), connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{Operation: "llm.chat"}))

	if connect.CodeOf(err) != connect.CodeUnauthenticated || len(rows.asked) != 0 {
		t.Errorf("code = %v, asked = %v", connect.CodeOf(err), rows.asked)
	}
}

func TestAHostWithNoRowsListsNone(t *testing.T) {
	client := newRowsClient(t, nil, "token-b")

	response, err := client.ListRows(t.Context(), connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{Operation: "llm.chat"}))

	if err != nil || len(response.Msg.GetRows()) != 0 {
		t.Errorf("rows = %v, %v, want none", response, err)
	}
}
