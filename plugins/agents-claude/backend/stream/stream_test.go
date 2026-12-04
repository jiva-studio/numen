package stream

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// recorder is a sink that writes down each report as one line.
type recorder struct {
	reports []string
	refusal error
}

func (r *recorder) SendText(text string) error {
	r.reports = append(r.reports, "text "+text)
	return r.refusal
}

func (r *recorder) SendThought(text string) error {
	r.reports = append(r.reports, "thought "+text)
	return r.refusal
}

func (r *recorder) SendToolInput(id, tool, arguments string) error {
	r.reports = append(r.reports, "input "+id+" "+tool+" "+arguments)
	return r.refusal
}

func (r *recorder) SendToolCall(id, tool, arguments string) error {
	r.reports = append(r.reports, "call "+id+" "+tool+" "+arguments)
	return r.refusal
}

func (r *recorder) SendToolResult(id string, isFailed bool) error {
	state := "done"
	if isFailed {
		state = "failed"
	}
	r.reports = append(r.reports, "result "+id+" "+state)
	return r.refusal
}

func parseLines(t *testing.T, lines ...string) ([]string, string) {
	t.Helper()
	sink := &recorder{}
	reason, err := Parse(t.Context(), strings.NewReader(strings.Join(lines, "\n")+"\n"), sink, Options{ExpectsVault: true})
	if err != nil {
		t.Fatal(err)
	}
	return sink.reports, reason
}

const startEdit = `{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"toolu_01","name":"mcp__numen__note_edit"}}}`

const stopBlock = `{"type":"stream_event","event":{"type":"content_block_stop"}}`

func delta(partial string) string {
	return `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"input_json_delta","partial_json":` +
		quote(partial) + `}}}`
}

func quote(text string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(text) + `"`
}

func textDelta(text string) string {
	return `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":` + quote(text) + `}}}`
}

// A call is reported when it starts, with its arguments as far as they arrived after each piece, and once
// more with its whole arguments, by the name of the vault's tool without the prefix of its server.
func TestACallIsReportedAtItsStartAsItsArgumentsArriveAndWithItsWholeArguments(t *testing.T) {
	startSecond := `{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"toolu_02","name":"mcp__numen__note_read"}}}`
	reports, _ := parseLines(t,
		startEdit, delta(`{"path":"Beds.md",`), delta(`"text":"Raised"}`), stopBlock,
		stopBlock, delta(`{"ignored":true}`),
		startSecond, delta(`{"path":"Oak.md"}`), stopBlock,
	)

	want := []string{
		"call toolu_01 note_edit ",
		`input toolu_01 note_edit {"path":"Beds.md",`,
		`input toolu_01 note_edit {"path":"Beds.md","text":"Raised"}`,
		`call toolu_01 note_edit {"path":"Beds.md","text":"Raised"}`,
		"call toolu_02 note_read ",
		`input toolu_02 note_read {"path":"Oak.md"}`,
		`call toolu_02 note_read {"path":"Oak.md"}`,
	}
	if !slices.Equal(reports, want) {
		t.Errorf("reports = %q, want %q", reports, want)
	}
}

func thinkingDelta(text string) string {
	return `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":` + quote(text) + `}}}`
}

// The reasoning of the model is reported as it streams, and from the whole message where nothing streams.
func TestTheReasoningOfTheModelIsReportedAsThoughts(t *testing.T) {
	streamed, _ := parseLines(t, thinkingDelta("The beds need "), thinkingDelta(""), thinkingDelta("water."), textDelta("Water them."))
	whole, _ := parseLines(t,
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"The note says oak."},{"type":"text","text":"Oak beds."}]}}`)

	if want := []string{"thought The beds need ", "thought water.", "text Water them."}; !slices.Equal(streamed, want) {
		t.Errorf("streamed reports = %q, want %q", streamed, want)
	}
	if want := []string{"thought The note says oak.", "text Oak beds."}; !slices.Equal(whole, want) {
		t.Errorf("whole reports = %q, want %q", whole, want)
	}
}

func TestAToolOfAnotherServerIsNamedWithoutItsPrefix(t *testing.T) {
	reports, _ := parseLines(t,
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"c","name":"mcp__weather__forecast"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"c2","name":"mcp__broken"}}}`)

	if !slices.Equal(reports, []string{"call c forecast ", "call c2 mcp__broken "}) {
		t.Errorf("reports = %q", reports)
	}
}

func TestTheEndOfEachCallIsReportedWithWhetherItFailed(t *testing.T) {
	reports, _ := parseLines(t,
		`{"type":"user","message":{"content":[{"type":"text","tool_use_id":"ignored"},{"type":"tool_result","tool_use_id":123},{"type":"tool_result","tool_use_id":"c1","content":"ok"},{"type":"tool_result","tool_use_id":"c2","is_error":true}]}}`)

	if !slices.Equal(reports, []string{"result c1 done", "result c2 failed"}) {
		t.Errorf("reports = %q", reports)
	}
}

func TestAWholeMessageIsReportedWhenTheProgramStreamsNothing(t *testing.T) {
	reports, _ := parseLines(t,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Raised beds."},{"type":"tool_use","id":"c","name":"mcp__numen__note_read","input":{"path":"Beds.md"}}]}}`)

	want := []string{"text Raised beds.", `call c note_read {"path":"Beds.md"}`}
	if !slices.Equal(reports, want) {
		t.Errorf("reports = %q, want %q", reports, want)
	}
}

func TestTheWholeMessageOfAStreamedAnswerIsNotReportedAgain(t *testing.T) {
	reports, _ := parseLines(t, textDelta("hello"), textDelta(""),
		`{"type":"assistant","message":{"content":[{"type":"text","text":"hello"}]}}`)

	if !slices.Equal(reports, []string{"text hello"}) {
		t.Errorf("reports = %q", reports)
	}

	thoughtReports, _ := parseLines(t, thinkingDelta("hmm"),
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"hmm"}]}}`)
	if !slices.Equal(thoughtReports, []string{"thought hmm"}) {
		t.Errorf("thoughtReports = %q", thoughtReports)
	}

	callReports, _ := parseLines(t, startEdit,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"ignored"}]}}`)
	if !slices.Equal(callReports, []string{"call toolu_01 note_edit "}) {
		t.Errorf("callReports = %q", callReports)
	}
}

func TestTheVaultThatTheProgramCannotReachIsTheReasonOfTheRun(t *testing.T) {
	cases := map[string]string{
		`{"type":"system","subtype":"init","session_id":"s1","mcp_servers":[{"name":"numen","status":"failed"}]}`:                     "the agent could not reach this vault",
		`{"type":"system","subtype":"init","mcp_servers":[]}`:                                                                         "the agent was started without this vault",
		`{"type":"system","subtype":"init","mcp_servers":[{"name":"other","status":"failed"},{"name":"numen","status":"connected"}]}`: "",
		`{"type":"system","subtype":"init"}`:                                                                                          "",
		`{"type":"system","subtype":"init","mcp_server_errors":[{"name":"numen","message":"rejected"}]}`:                              "the agent was not given this vault: rejected",
	}
	for line, want := range cases {
		if _, reason := parseLines(t, line); reason != want {
			t.Errorf("%s: got %q want %q", line, reason, want)
		}
	}
}

func TestARunThatExpectsNoVaultHasNoReasonForAMissingOne(t *testing.T) {
	reason, err := Parse(t.Context(), strings.NewReader(`{"type":"system","subtype":"init","mcp_servers":[]}`+"\n"), &recorder{}, Options{})
	if err != nil || reason != "" {
		t.Fatalf("Parse = %q, %v, want no reason", reason, err)
	}
}

func TestTheErrorOfTheResultIsSaidInPlainWords(t *testing.T) {
	cases := map[string]string{
		`{"type":"result","is_error":true,"subtype":"error_max_turns"}`:                            ReasonMaxTurns,
		`{"type":"result","is_error":true,"subtype":"error_context_length_exceeded"}`:              "the conversation is too long for the model",
		`{"type":"result","is_error":true,"subtype":"error_overloaded"}`:                           "the model is overloaded",
		`{"type":"result","is_error":true,"subtype":"error_something_new"}`:                        "something new",
		`{"type":"result","is_error":true,"subtype":"error_max_turns","result":"error_max_turns"}`: ReasonMaxTurns,
		`{"type":"result","is_error":true,"result":"overloaded, try later"}`:                       "overloaded, try later",
		`{"type":"result","is_error":true}`:                                                        "the agent stopped without finishing",
	}
	for line, want := range cases {
		if _, reason := parseLines(t, line); reason != want {
			t.Errorf("%s: got %q want %q", line, reason, want)
		}
	}
}

func TestTheFirstErrorIsTheReason(t *testing.T) {
	_, reason := parseLines(t,
		`{"type":"result","is_error":true,"subtype":"error_rate_limit"}`,
		`{"type":"result","is_error":true,"subtype":"error_overloaded"}`)
	if reason != "the rate limit was reached" {
		t.Fatalf("got %q", reason)
	}
}

func TestTheSessionOfTheProgramIsRecorded(t *testing.T) {
	var recorded []string
	record := func(session string) { recorded = append(recorded, session) }
	lines := `{"type":"system","subtype":"init","session_id":"sess-123"}` + "\n" + `{"type":"system","subtype":"init","session_id":""}` + "\n"

	if _, err := Parse(t.Context(), strings.NewReader(lines), &recorder{}, Options{Record: record}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(recorded, []string{"sess-123"}) {
		t.Fatalf("recorded %v, want the one session", recorded)
	}
}

type cancelingSink struct {
	recorder
	cancel context.CancelFunc
}

func (s *cancelingSink) SendText(text string) error {
	s.cancel()
	return s.recorder.SendText(text)
}

func TestACanceledRunIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if reason, err := Parse(ctx, strings.NewReader(textDelta("one")+"\n"), &recorder{}, Options{}); err != nil || reason != reasonCanceled {
		t.Errorf("Parse = %q, %v, want canceled", reason, err)
	}

	ctx2, cancel2 := context.WithCancel(t.Context())
	sink := &cancelingSink{recorder: recorder{refusal: os.ErrClosed}, cancel: cancel2}
	if reason, err := Parse(ctx2, strings.NewReader(textDelta("one")+"\n"+textDelta("two")+"\n"), sink, Options{}); !errors.Is(err, os.ErrClosed) || reason != reasonCanceled {
		t.Errorf("Parse with mid-stream cancel and refusal = %q, %v, want (%q, os.ErrClosed)", reason, err, reasonCanceled)
	}
}

// A sink that refuses a report is handed no other, and its error ends the parse; the error of the
// result is still the reason.
func TestARefusedReportEndsTheReports(t *testing.T) {
	sink := &recorder{refusal: os.ErrClosed}
	reason, err := Parse(t.Context(), strings.NewReader(strings.Join([]string{
		textDelta("one"), textDelta("two"), `{"type":"result","is_error":true,"subtype":"error_rate_limit"}`,
	}, "\n")+"\n"), sink, Options{})

	if !errors.Is(err, os.ErrClosed) || len(sink.reports) != 1 || reason != "the rate limit was reached" {
		t.Errorf("Parse = %q, %v after %q", reason, err, sink.reports)
	}
}

func TestLinesThatAreNotEventsAreSkipped(t *testing.T) {
	reports, reason := parseLines(t,
		`{"type":"result","is_error":true,bad`,
		`{"type":"result","is_error":true,"result":123}`,
		`{"type":"result","is_error":"bad","subtype":"error_max_turns"}`,
		`{"type":"user","message":{"content":[{"type":"tool_result"}],bad}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"c1"},"bad"]}}`,
		stopBlock,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"bad"}],bad}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"bad"},"bad"]}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"c","name":123}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"bad","partial_json":123}}}`,
		`{"type":"system","subtype":"hook_started","session_id":"s","mcp_servers":[]}`,
	)
	if len(reports) != 0 || reason != "" {
		t.Errorf("got %q and reason %q from lines that are not events", reports, reason)
	}
}

func TestUnmarshalErrorsDeltaTypesAndPrefixStripping(t *testing.T) {
	// Direct UnmarshalJSON error checks for event, streamEvent, streamDelta, and readFields.
	var ev event
	if err := json.Unmarshal([]byte(`{"type":123}`), &ev); err == nil {
		t.Error("expected error for non-string event.type")
	}
	if err := json.Unmarshal([]byte(`{"type":"system","session_id":123}`), &ev); err == nil {
		t.Error("expected error for non-string session_id")
	}
	if _, err := readFields([]byte("{bad")); err == nil {
		t.Error("expected error from readFields on invalid json")
	}

	var se streamEvent
	if err := json.Unmarshal([]byte(`{"type":123}`), &se); err == nil {
		t.Error("expected error for non-string streamEvent.type")
	}
	if err := json.Unmarshal([]byte(`{"type":"content_block_start","content_block":123}`), &se); err == nil {
		t.Error("expected error for invalid content_block")
	}

	var sd streamDelta
	if err := json.Unmarshal([]byte(`{"type":123}`), &sd); err == nil {
		t.Error("expected error for non-string streamDelta.type")
	}
	if err := json.Unmarshal([]byte(`{"type":"input_json_delta","partial_json":123}`), &sd); err == nil {
		t.Error("expected error for non-string partial_json")
	}

	// Sequential tool calls reset arguments and callID; unknown delta type emits nothing.
	reports, reason := parseLines(t,
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"c1","name":"mcp__numen__a__b"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"input_json_delta","partial_json":"{\"k\":1}"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"other_delta","text":"t","thinking":"th","partial_json":"ignored"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_stop"}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"c2","name":"mcp__other__x__y"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"input_json_delta","partial_json":"{\"m\":2}"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"c3","name":"plain"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_stop"}}`,
	)
	if reason != "" {
		t.Fatalf("unexpected reason %q", reason)
	}
	want := []string{
		"call c1 a__b ",
		`input c1 a__b {"k":1}`,
		`call c1 a__b {"k":1}`,
		"call c2 x__y ",
		`input c2 x__y {"m":2}`,
		"call c3 plain ",
		"call c3 plain ",
	}
	if !slices.Equal(reports, want) {
		t.Errorf("reports = %#v, want %#v", reports, want)
	}

	if got := stripServerPrefix("mcp__numen__a__b"); got != "a__b" {
		t.Errorf("stripServerPrefix(numen) = %q, want a__b", got)
	}
	if got := stripServerPrefix("mcp__other__a__b"); got != "a__b" {
		t.Errorf("stripServerPrefix(other) = %q, want a__b", got)
	}
	if got := stripServerPrefix("mcp__onlytwo"); got != "mcp__onlytwo" {
		t.Errorf("stripServerPrefix(onlytwo) = %q", got)
	}
}

// endlessLine is an output that writes one line without its end, until budget bytes have been read from it.
type endlessLine struct {
	budget int
	served int
}

var errReadPastBudget = errors.New("the reader read the whole overlong line")

func (r *endlessLine) Read(p []byte) (int, error) {
	if r.served >= r.budget {
		return 0, errReadPastBudget
	}
	n := min(len(p), r.budget-r.served)
	for i := range n {
		p[i] = 'x'
	}
	r.served += n
	return n, nil
}

func TestParseStopsReadingAnOverlongLine(t *testing.T) {
	output := &endlessLine{budget: 128 << 20}

	_, err := Parse(t.Context(), output, &recorder{}, Options{})

	if errors.Is(err, errReadPastBudget) || output.served >= output.budget {
		t.Fatalf("Parse read all %d bytes of one line, want it to stop at a limit", output.served)
	}
}
