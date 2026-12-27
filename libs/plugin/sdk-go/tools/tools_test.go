package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type greetIn struct {
	Name string `json:"name"`
}

type greetOut struct {
	Greeting string `json:"greeting"`
}

func newRegistry(t *testing.T) *Registry {
	t.Helper()
	registry := New()
	err := Add(registry, Spec{
		Name: "greet", Title: "Greet", Description: "Greets.", Effect: ReadOnly,
	}, func(_ context.Context, in greetIn) (greetOut, error) {
		if in.Name == "" {
			return greetOut{}, errors.New("recipient required")
		}
		return greetOut{Greeting: "hello " + in.Name}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func call(t *testing.T, registry *Registry, name, arguments string) *v1.CallToolResponse {
	t.Helper()
	res, err := registryHandler{registry: registry}.CallTool(t.Context(), connect.NewRequest(&v1.CallToolRequest{Name: name, Arguments: []byte(arguments)}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg
}

func TestListTools_ReturnsSchemasAndEffect(t *testing.T) {
	res, err := registryHandler{registry: newRegistry(t)}.ListTools(t.Context(), connect.NewRequest(&v1.ListToolsRequest{}))
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Msg.GetTools()) != 1 {
		t.Fatalf("%d tools listed", len(res.Msg.GetTools()))
	}
	tool := res.Msg.GetTools()[0]
	var input struct {
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(tool.GetInputSchema(), &input); err != nil || input.Properties["name"] == nil {
		t.Errorf("the input schema is %s (%v)", tool.GetInputSchema(), err)
	}
	if len(tool.GetOutputSchema()) == 0 {
		t.Error("the result is a struct and lists no schema")
	}
	if tool.GetEffect() != v1.ToolEffect_TOOL_EFFECT_READ_ONLY {
		t.Errorf("the tool came out as %v", tool)
	}
}

func TestACallRunsTheToolOnItsArgumentsAndAnswersStructured(t *testing.T) {
	answer := call(t, newRegistry(t), "greet", `{"name":"Sita"}`)

	if answer.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || answer.GetResult().GetIsError() {
		t.Fatalf("the call was answered %v", answer)
	}
	if string(answer.GetResult().GetStructured()) != `{"greeting":"hello Sita"}` {
		t.Errorf("the result was %s", answer.GetResult().GetStructured())
	}
}

func TestAToolThatReturnsAnErrorRanAndRefused(t *testing.T) {
	answer := call(t, newRegistry(t), "greet", `{"name":""}`)

	if !answer.GetResult().GetIsError() || answer.GetResult().GetText() != "greet: recipient required" {
		t.Errorf("the call was answered %v", answer)
	}
}

func TestCall_UnknownNameAndNonObjectArgsReturnErrorCode(t *testing.T) {
	registry := newRegistry(t)

	if got := call(t, registry, "other", `{}`).GetError(); got != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("an unknown tool was answered %v", got)
	}
	if got := call(t, registry, "greet", `[1]`).GetError(); got != v1.ErrorCode_ERROR_CODE_INVALID {
		t.Errorf("arguments that are no object were answered %v", got)
	}
	if got := call(t, registry, "greet", `1`).GetError(); got != v1.ErrorCode_ERROR_CODE_INVALID {
		t.Errorf("single-byte non-object arguments were answered %v", got)
	}
}

func TestCall_TextResultReturnsText(t *testing.T) {
	registry := New()
	if err := Add(registry, Spec{Name: "count", Effect: ReadOnly}, func(context.Context, int) (int, error) {
		return 3, nil
	}); err != nil {
		t.Fatal(err)
	}

	listing, err := registry.ListTools(t.Context())
	infos := listing.Tools
	if err != nil || len(infos) != 1 {
		t.Fatalf("ListTools = %v, %v", infos, err)
	}
	if string(infos[0].GetInputSchema()) != `{"type":"object"}` || len(infos[0].GetOutputSchema()) != 0 {
		t.Errorf("non-struct schemas: in=%s out=%s", infos[0].GetInputSchema(), infos[0].GetOutputSchema())
	}

	answer := call(t, registry, "count", "")

	if answer.GetResult().GetText() != "3" || len(answer.GetResult().GetStructured()) != 0 {
		t.Errorf("the call was answered %v", answer)
	}
}

func TestTwoToolsOfOneNameAreRefused(t *testing.T) {
	registry := newRegistry(t)
	if err := Add(registry, Spec{Name: "farewell", Effect: ReadWrite}, func(context.Context, greetIn) (*greetOut, error) {
		return &greetOut{Greeting: "bye"}, nil
	}); err != nil {
		t.Fatalf("second distinct tool rejected: %v", err)
	}

	err := Add(registry, Spec{Name: "greet", Effect: ReadOnly}, func(context.Context, greetIn) (greetOut, error) {
		return greetOut{}, nil
	})

	if !errors.Is(err, ErrDuplicate) {
		t.Errorf("the second tool was added with %v", err)
	}
}

func TestCall_ContextCarriesTokenMark(t *testing.T) {
	registry := New()
	type in struct{}
	type out struct {
		Mark string `json:"mark"`
	}
	if err := Add(registry, Spec{Name: "current", Effect: ReadOnly}, func(ctx context.Context, _ in) (out, error) {
		return out{Mark: GetCallContext(ctx)["org.example.sample/item"]}, nil
	}); err != nil {
		t.Fatal(err)
	}

	res, err := registryHandler{registry: registry}.CallTool(t.Context(), connect.NewRequest(&v1.CallToolRequest{
		Name: "current", Arguments: []byte(`{}`), Context: map[string]string{"org.example.sample/item": "k7"},
	}))

	if err != nil || !strings.Contains(string(res.Msg.GetResult().GetStructured()), "k7") {
		t.Errorf("got %v (%v)", res.Msg.GetResult(), err)
	}
}

func TestCall_ContextCarriesVault(t *testing.T) {
	registry := New()
	type in struct{}
	type out struct {
		Vault string `json:"vault"`
	}
	if err := Add(registry, Spec{Name: "current", Effect: ReadOnly}, func(ctx context.Context, _ in) (out, error) {
		return out{Vault: GetVault(ctx)}, nil
	}); err != nil {
		t.Fatal(err)
	}

	res, err := registryHandler{registry: registry}.CallTool(t.Context(), connect.NewRequest(&v1.CallToolRequest{
		Name: "current", Arguments: []byte(`{}`), VaultId: "v-garden",
	}))

	if err != nil || string(res.Msg.GetResult().GetStructured()) != `{"vault":"v-garden"}` {
		t.Errorf("got %v (%v)", res.Msg.GetResult(), err)
	}
}

func TestEachListingReadsTheDescriptionAgainAndAFailureListsTheFixedOne(t *testing.T) {
	registry := New()
	descriptions := []error{nil, errors.New("the host is gone")}
	asked := 0
	err := Add(registry, Spec{
		Name: "greet", Title: "Greet", Description: "Greets.", Effect: ReadOnly,
		GetDescription: func(context.Context) (string, error) {
			err := descriptions[asked]
			asked++
			return "Greets by name.", err
		},
	}, func(context.Context, greetIn) (greetOut, error) { return greetOut{}, nil })
	if err != nil {
		t.Fatal(err)
	}

	first, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if first.Tools[0].Description != "Greets by name." || second.Tools[0].Description != "Greets." || asked != 2 {
		t.Errorf("descriptions %q then %q after %d reads", first.Tools[0].Description, second.Tools[0].Description, asked)
	}
}

func TestAToolIsListedAndCalledOnlyWhileItIsOffered(t *testing.T) {
	registry := New()
	isOffered := false
	err := Add(registry, Spec{
		Name: "greet", Title: "Greet", Description: "Greets.", Effect: ReadOnly,
		IsOffered: func(context.Context) bool { return isOffered },
	}, func(_ context.Context, in greetIn) (greetOut, error) {
		return greetOut{Greeting: "hello " + in.Name}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	listing, err := registry.ListTools(t.Context())
	if err != nil || len(listing.Tools) != 0 {
		t.Errorf("a tool not offered is listed as %v (%v)", listing.Tools, err)
	}
	if got := call(t, registry, "greet", `{"name":"Sita"}`).GetError(); got != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("a call of a tool not offered was answered %v", got)
	}

	isOffered = true
	listing, err = registry.ListTools(t.Context())
	if err != nil || len(listing.Tools) != 1 || listing.Tools[0].GetName() != "greet" {
		t.Errorf("an offered tool is listed as %v (%v)", listing.Tools, err)
	}
	if answer := call(t, registry, "greet", `{"name":"Sita"}`); string(answer.GetResult().GetStructured()) != `{"greeting":"hello Sita"}` {
		t.Errorf("a call of an offered tool was answered %v", answer)
	}
}

func TestReadEffect_ReturnsNoneForAnUnspecifiedEffect(t *testing.T) {
	if got := readEffect(v1.ToolEffect_TOOL_EFFECT_UNSPECIFIED); got != 0 {
		t.Errorf("readEffect(unspecified) = %d, want 0", got)
	}
}

func TestNilAnswers_ReadAsEmpty(t *testing.T) {
	if readToolInfo(nil) != nil || readCallResponse(nil) != nil {
		t.Error("a nil message was read as a value")
	}
	var info *ToolInfo
	if info.GetName() != "" || info.GetInputSchema() != nil || info.GetOutputSchema() != nil {
		t.Error("a nil ToolInfo has a name or a schema")
	}
	var result *CallResult
	if result.GetText() != "" || result.GetStructured() != nil || result.GetIsError() {
		t.Error("a nil CallResult has a content")
	}
	var response *CallResponse
	if response.GetResult() != nil || response.GetError() != ErrorCodeUnspecified {
		t.Error("a nil CallResponse has a result or an error")
	}
}

func TestWriteResult_ReportsAValueThatCannotBeEncoded(t *testing.T) {
	if result := writeResult(make(chan int)); !result.GetIsError() || !strings.HasPrefix(result.GetText(), "the result cannot be encoded:") {
		t.Errorf("writeResult(chan) = %v", result)
	}
}

func getTool(t *testing.T, registry *Registry, name string) *ToolInfo {
	t.Helper()
	listing, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range listing.Tools {
		if info.GetName() == name {
			return info
		}
	}
	t.Fatalf("%s is not listed", name)
	return nil
}

func TestAdd_AcceptsAToolAfterACallAndAListing(t *testing.T) {
	registry := newRegistry(t)
	_ = call(t, registry, "greet", `{"name":"Ann"}`)
	getTool(t, registry, "greet")

	if err := Add(registry, Spec{Name: "after-call"}, func(context.Context, greetIn) (greetOut, error) {
		return greetOut{}, nil
	}); err != nil {
		t.Fatal(err)
	}

	getTool(t, registry, "after-call")
}

func TestAdd_RefusesATypeWithoutASchema(t *testing.T) {
	type unencodable struct {
		Ch chan int `json:"ch"`
	}
	registry := New()

	if err := Add(registry, Spec{Name: "bad-in"}, func(context.Context, unencodable) (greetOut, error) {
		return greetOut{}, nil
	}); err == nil || !strings.HasPrefix(err.Error(), "tool bad-in: arguments: ") {
		t.Errorf("a tool with such arguments was added with %v", err)
	}
	if err := Add(registry, Spec{Name: "bad-out"}, func(context.Context, greetIn) (unencodable, error) {
		return unencodable{}, nil
	}); err == nil || !strings.HasPrefix(err.Error(), "tool bad-out: result: ") {
		t.Errorf("a tool with such a result was added with %v", err)
	}
}

func TestAdd_ListsTheFieldsOfAPointer(t *testing.T) {
	registry := New()
	if err := Add(registry, Spec{Name: "ptr-struct"}, func(context.Context, *greetIn) (*greetOut, error) {
		return &greetOut{Greeting: "hi"}, nil
	}); err != nil {
		t.Fatal(err)
	}

	info := getTool(t, registry, "ptr-struct")

	if !strings.Contains(string(info.GetInputSchema()), `"name"`) || !strings.Contains(string(info.GetOutputSchema()), `"greeting"`) {
		t.Errorf("schemas: in=%s out=%s", info.GetInputSchema(), info.GetOutputSchema())
	}
}

func TestAdd_ListsASliceWithoutAnOutputSchema(t *testing.T) {
	registry := New()
	if err := Add(registry, Spec{Name: "slice-in"}, func(context.Context, []greetIn) ([]greetOut, error) {
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}

	info := getTool(t, registry, "slice-in")

	if string(info.GetInputSchema()) != `{"type":"object"}` || len(info.GetOutputSchema()) != 0 {
		t.Errorf("schemas: in=%s out=%s", info.GetInputSchema(), info.GetOutputSchema())
	}
}

func TestListTools_ReturnsTheErrorOfAnUnreachablePlugin(t *testing.T) {
	if _, err := NewClient(hostcall.Endpoint{BaseURL: "http://127.0.0.1:1"}).ListTools(t.Context()); err == nil {
		t.Error("an unreachable plugin listed its tools")
	}
}
