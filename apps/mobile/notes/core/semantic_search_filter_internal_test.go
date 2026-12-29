package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// searchPluginID is the plugin of semantic search in the tests of the settings filter.
const searchPluginID = "md.example.search"

// allSettings holds the settings of semantic search and of another plugin, whose server the phone does not show.
const allSettings = `{"md.example.compute":{"server":"https://compute.example.test"},"md.example.search":{"enabled":true}}`

// turnOnRequest is the request of the window that turns semantic search on.
const turnOnRequest = `{"settings":[{"keyPath":["md.example.search","enabled"],"value":"true"}]}`

func newSettingsAnswer(t *testing.T, message proto.Message) []byte {
	t.Helper()
	answer, err := protojson.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func serveSettingsCall(t *testing.T, core *coreBehindFilter, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	answer := httptest.NewRecorder()
	limitSettingsCalls(newPhoneSettingKeys(phonePlugins{sync: "md.example.sync", agent: "md.example.agent", search: searchPluginID}), filterToken, core).ServeHTTP(answer, request)
	return answer
}

func readSettingsJSON(t *testing.T, answer *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	read := &v1.WriteSettingsResponse{}
	if err := protojson.Unmarshal(answer.Body.Bytes(), read); err != nil {
		t.Fatalf("the settings answer %q: %v", answer.Body, err)
	}
	var owners map[string]json.RawMessage
	if err := json.Unmarshal([]byte(read.GetSettingsJson()), &owners); err != nil {
		t.Fatalf("the settings %q: %v", read.GetSettingsJson(), err)
	}
	return owners
}

func TestThePhoneTurnsSemanticSearchOnAndReadsBackOnlyItsSettings(t *testing.T) {
	core := &coreBehindFilter{t: t, contentType: "application/json", answer: newSettingsAnswer(t, &v1.WriteSettingsResponse{SettingsJson: allSettings})}
	request := newFilterRequest(t, numenv1connect.SettingsServiceWriteSettingsProcedure, "application/json", strings.NewReader(turnOnRequest), true)
	request.Header.Set("Accept-Encoding", "gzip")
	request.Header.Set("Connect-Accept-Encoding", "gzip")

	answer := serveSettingsCall(t, core, request)

	if answer.Code != http.StatusOK || core.calls != 1 {
		t.Fatalf("turning semantic search on answered %d %q after %d calls of the core", answer.Code, answer.Body, core.calls)
	}
	if string(core.body) != turnOnRequest || core.request.ContentLength != int64(len(turnOnRequest)) {
		t.Errorf("the core got %q of length %d, want %q", core.body, core.request.ContentLength, turnOnRequest)
	}
	for _, header := range []string{"Accept-Encoding", "Connect-Accept-Encoding"} {
		if got := core.request.Header.Get(header); got != "" {
			t.Errorf("the core was asked to compress the answer it narrows: %s %q", header, got)
		}
	}
	if owners := readSettingsJSON(t, answer); len(owners) != 1 || owners[searchPluginID] == nil {
		t.Errorf("the phone read back the settings %v, want those of semantic search alone", owners)
	}
	if got := answer.Header().Get("Content-Length"); got != strconv.Itoa(answer.Body.Len()) {
		t.Errorf("the answer of %d bytes says it has %s", answer.Body.Len(), got)
	}
}

func TestThePhoneWritesASettingsRequestOfTheLargestSizeAndRefusesALargerOne(t *testing.T) {
	const largest = 64 * 1024
	for _, size := range []int{largest, largest + 1} {
		core := &coreBehindFilter{t: t, contentType: "application/json", answer: newSettingsAnswer(t, &v1.WriteSettingsResponse{SettingsJson: allSettings})}
		body := padJSON(t, turnOnRequest, size)

		answer := serveSettingsCall(t, core, newFilterRequest(t, numenv1connect.SettingsServiceWriteSettingsProcedure, "application/json", strings.NewReader(string(body)), true))

		isWritten := answer.Code == http.StatusOK && core.calls == 1
		if isWritten != (size == largest) {
			t.Errorf("a request of %d bytes answered %d after %d calls of the core", size, answer.Code, core.calls)
		}
		if size > largest && (answer.Code != http.StatusRequestEntityTooLarge || core.calls != 0) {
			t.Errorf("a request of %d bytes answered %d after %d calls of the core, want %d and none", size, answer.Code, core.calls, http.StatusRequestEntityTooLarge)
		}
	}
}

func TestThePhoneWritesOnlyTheSwitchOfSemanticSearchAndTheListedSettings(t *testing.T) {
	for _, test := range []struct {
		path      []string
		isWritten bool
	}{
		{[]string{searchPluginID, "enabled"}, true},
		{[]string{searchPluginID, "source"}, true},
		{[]string{searchPluginID, "connections"}, true},
		{[]string{"app", "speech", "provider"}, true},
		{[]string{"app", "speech", "language"}, true},
		{[]string{"app", "speech"}, false},
		{[]string{"app", "appearance", "theme"}, false},
		{[]string{"md.example.sync", "downloadOnDemand"}, true},
		{[]string{"md.example.agent", "temperature"}, true},
		{[]string{"md.example.sync", "server"}, false},
		{[]string{"md.example.sync", "syncIntervalSeconds"}, false},
		{[]string{searchPluginID, "model"}, false},
		{[]string{"md.example.sync", "enabled"}, false},
		{[]string{searchPluginID, "enabled", "inner"}, false},
		{[]string{searchPluginID}, false},
	} {
		core := &coreBehindFilter{t: t, contentType: "application/json", answer: newSettingsAnswer(t, &v1.WriteSettingsResponse{SettingsJson: allSettings})}
		body := newSettingsAnswer(t, &v1.WriteSettingsRequest{Settings: []*v1.Setting{{KeyPath: test.path, Value: "true"}}})

		answer := serveSettingsCall(t, core, newFilterRequest(t, numenv1connect.SettingsServiceWriteSettingsProcedure, "application/json", strings.NewReader(string(body)), true))

		if isWritten := answer.Code == http.StatusOK && core.calls == 1; isWritten != test.isWritten {
			t.Errorf("writing %v answered %d after %d calls of the core, want written %t", test.path, answer.Code, core.calls, test.isWritten)
		}
		if !test.isWritten && (answer.Code != http.StatusForbidden || core.calls != 0) {
			t.Errorf("writing %v answered %d after %d calls of the core, want %d and none", test.path, answer.Code, core.calls, http.StatusForbidden)
		}
	}
}

func TestASettingsWriteThePhoneCannotReadReachesNoSetting(t *testing.T) {
	for _, test := range []struct {
		name string
		read func(t *testing.T) *http.Request
	}{
		{name: "a request that names no setting", read: func(t *testing.T) *http.Request {
			t.Helper()
			return newFilterRequest(t, numenv1connect.SettingsServiceWriteSettingsProcedure, "application/json", strings.NewReader(`{"settings":[]}`), true)
		}},
		{name: "a request whose connection drops", read: func(t *testing.T) *http.Request {
			t.Helper()
			return newFilterRequest(t, numenv1connect.SettingsServiceWriteSettingsProcedure, "application/json", failAfter(turnOnRequest), true)
		}},
		{name: "a binary request cut after its setting", read: func(t *testing.T) *http.Request {
			t.Helper()
			body := cutAfterMessage(t, &v1.WriteSettingsRequest{Settings: []*v1.Setting{{KeyPath: []string{searchPluginID, "enabled"}, Value: "true"}}})
			return newFilterRequest(t, numenv1connect.SettingsServiceWriteSettingsProcedure, "application/proto", strings.NewReader(string(body)), true)
		}},
	} {
		core := &coreBehindFilter{t: t, contentType: "application/json", answer: newSettingsAnswer(t, &v1.WriteSettingsResponse{SettingsJson: allSettings})}

		answer := serveSettingsCall(t, core, test.read(t))

		if answer.Code != http.StatusBadRequest || core.calls != 0 {
			t.Errorf("%s answered %d after %d calls of the core, want %d and none", test.name, answer.Code, core.calls, http.StatusBadRequest)
		}
	}
}

func TestASettingsCallWithoutTheTokenReachesTheCoreAsItIs(t *testing.T) {
	core := &coreBehindFilter{t: t, contentType: "application/json", answer: newSettingsAnswer(t, &v1.GetSettingsResponse{SettingsJson: allSettings})}

	answer := serveSettingsCall(t, core, newFilterRequest(t, numenv1connect.SettingsServiceGetSettingsProcedure, "application/json", strings.NewReader("{}"), false))

	if core.calls != 1 || answer.Body.String() != string(core.answer) {
		t.Errorf("a call without the token answered %q after %d calls of the core, want the answer of the core %q", answer.Body, core.calls, core.answer)
	}

	write := `{"settings":[{"keyPath":["md.example.sync","server"],"value":"\"http://sync.example.test\""}]}`
	core = &coreBehindFilter{t: t, status: http.StatusUnauthorized}
	serveSettingsCall(t, core, newFilterRequest(t, numenv1connect.SettingsServiceWriteSettingsProcedure, "application/json", strings.NewReader(write), false))
	if core.calls != 1 {
		t.Errorf("a write without the token reached the core %d times, want once for the core to refuse it", core.calls)
	}
}

func TestSettingsTheCoreAnswersInAShapeThePhoneCannotNarrowAreNotPassedOn(t *testing.T) {
	cutAnswer := cutAfterMessage(t, &v1.GetSettingsResponse{SettingsJson: allSettings})
	for _, test := range []struct {
		name      string
		procedure string
		core      *coreBehindFilter
	}{
		{"settings that are no JSON object", numenv1connect.SettingsServiceGetSettingsProcedure,
			&coreBehindFilter{contentType: "application/json", answer: []byte(`{"settingsJson":"sync.example.test"}`)}},
		{"written settings that are no JSON object", numenv1connect.SettingsServiceWriteSettingsProcedure,
			&coreBehindFilter{contentType: "application/json", answer: []byte(`{"settingsJson":"sync.example.test"}`)}},
		{"an answer with a field the phone does not know", numenv1connect.SettingsServiceGetSettingsProcedure,
			&coreBehindFilter{contentType: "application/json", answer: []byte(`{"settingsJson":"{}","server":"https://sync.example.test"}`)}},
		{"a binary answer cut after its settings", numenv1connect.SettingsServiceGetSettingsProcedure,
			&coreBehindFilter{contentType: "application/proto", answer: cutAnswer}},
		{"an answer with a broken media type", numenv1connect.SettingsServiceGetSettingsProcedure,
			&coreBehindFilter{contentType: "application/json; charset", answer: []byte(`{"settingsJson":"{}"}`)}},
		{"a page of text", numenv1connect.SettingsServiceGetSettingsProcedure,
			&coreBehindFilter{contentType: "text/html", answer: []byte(`<p>sync.example.test</p>`)}},
		{"settings sent as plain text", numenv1connect.SettingsServiceGetSettingsProcedure,
			&coreBehindFilter{contentType: "text/plain", answer: newSettingsAnswer(t, &v1.GetSettingsResponse{SettingsJson: allSettings})}},
		{"a page of text that refuses", numenv1connect.SettingsServiceGetSettingsProcedure,
			&coreBehindFilter{contentType: "text/html", status: http.StatusNotFound, answer: []byte(`<p>sync.example.test</p>`)}},
		{"a binary refusal", numenv1connect.SettingsServiceGetSettingsProcedure,
			&coreBehindFilter{contentType: "application/proto", status: http.StatusNotFound, answer: []byte(`sync.example.test`)}},
		{"a failure that is no JSON", numenv1connect.SettingsServiceGetSettingsProcedure,
			&coreBehindFilter{contentType: "application/json", status: http.StatusInternalServerError, answer: []byte(`sync.example.test`)}},
	} {
		test.core.t = t
		var request *http.Request
		if test.procedure == numenv1connect.SettingsServiceWriteSettingsProcedure {
			request = newFilterRequest(t, test.procedure, "application/json", strings.NewReader(turnOnRequest), true)
		} else {
			request = newFilterRequest(t, test.procedure, "application/json", strings.NewReader("{}"), true)
		}

		answer := serveSettingsCall(t, test.core, request)

		if answer.Code != http.StatusBadGateway || strings.Contains(answer.Body.String(), "sync.example.test") {
			t.Errorf("%s answered %d %q, want %d without what the core said", test.name, answer.Code, answer.Body, http.StatusBadGateway)
		}
	}
}

func TestSettingsResponseEscapesMarkupInJSON(t *testing.T) {
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	upstream := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"settingsJson":"notes < draft >"}`)); err != nil {
			t.Fatal(err)
		}
	})
	out := httptest.NewRecorder()
	serveNarrowed(out, req, upstream, &v1.GetSettingsResponse{}, func(*v1.GetSettingsResponse) error { return nil })

	if out.Code != http.StatusOK || out.Header().Get("Content-Type") != "application/json" ||
		out.Header().Get("X-Content-Type-Options") != "nosniff" || strings.Contains(out.Body.String(), "<") {
		t.Errorf("settings response = %d %v %q", out.Code, out.Header(), out.Body)
	}
}

func TestSettingsFilterPassesOnTheErrorStatusOfTheCore(t *testing.T) {
	refusal := `{"code":"not_found","message":"no such plugin"}`
	core := &coreBehindFilter{t: t, contentType: "application/json", status: http.StatusNotFound, answer: []byte(refusal)}

	answer := serveSettingsCall(t, core, newFilterRequest(t, numenv1connect.SettingsServiceGetSettingsProcedure, "application/json", strings.NewReader("{}"), true))

	if answer.Code != http.StatusNotFound || answer.Body.String() != refusal {
		t.Errorf("the refusal of the core reached the phone as %d %q, want %d %q", answer.Code, answer.Body, http.StatusNotFound, refusal)
	}
}

func TestTheBinarySettingsOfThePhoneAreNarrowedToSemanticSearch(t *testing.T) {
	full, err := proto.Marshal(&v1.GetSettingsResponse{
		SettingsJson: allSettings,
		Path:         "/data/numen.json",
		App:          []*v1.PluginSetting{{Key: "appearance.theme"}, {Key: "appearance.language"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	core := &coreBehindFilter{t: t, contentType: "application/proto", answer: full}

	answer := serveSettingsCall(t, core, newFilterRequest(t, numenv1connect.SettingsServiceGetSettingsProcedure, "application/proto", strings.NewReader(""), true))

	read := &v1.GetSettingsResponse{}
	if err := proto.Unmarshal(answer.Body.Bytes(), read); err != nil || answer.Header().Get("Content-Type") != "application/proto" {
		t.Fatalf("the binary settings answered %q as %q: %v", answer.Body, answer.Header().Get("Content-Type"), err)
	}
	if read.GetSettingsJson() != `{"md.example.search":{"enabled":true}}` || read.GetPath() != "" {
		t.Errorf("the phone read the settings %q at %q, want those of semantic search alone and no path", read.GetSettingsJson(), read.GetPath())
	}
	if app := read.GetApp(); len(app) != 1 || app[0].GetKey() != "appearance.language" {
		t.Errorf("the phone read the settings %v of the core, want the language alone", app)
	}
}

func TestThePhoneReadsTheDeclarationsOfTheSpeechSettingsOfTheApplication(t *testing.T) {
	core := &coreBehindFilter{t: t, contentType: "application/json", answer: newSettingsAnswer(t, &v1.GetSettingsResponse{
		SettingsJson: `{"app":{"speech":{"language":"ru"}}}`,
		App:          []*v1.PluginSetting{{Key: "appearance.theme"}, {Key: "speech.provider"}, {Key: "speech.language", ValueJson: `"ru"`}},
	})}

	answer := serveSettingsCall(t, core, newFilterRequest(t, numenv1connect.SettingsServiceGetSettingsProcedure, "application/json", strings.NewReader("{}"), true))

	read := &v1.GetSettingsResponse{}
	if err := protojson.Unmarshal(answer.Body.Bytes(), read); err != nil {
		t.Fatal(err)
	}
	if app := read.GetApp(); len(app) != 2 || app[0].GetKey() != "speech.provider" || app[1].GetValueJson() != `"ru"` || read.GetSettingsJson() != "{}" {
		t.Errorf("the phone read %v", read)
	}
}

func TestTheSearchPluginIsReadFromItsManifestAndStartsOff(t *testing.T) {
	if id, err := readPluginID([]byte(`{"id":"md.example.search","name":"Search"}`)); err != nil || id != searchPluginID {
		t.Errorf("the id of the manifest is %q, %v", id, err)
	}
	if _, err := readPluginID([]byte(`["md.example.search"]`)); err == nil {
		t.Error("a manifest that is no object named a plugin")
	}
	if got := string(setOffByDefault([]byte(`{"id":"md.example.search"}`))); got != `{"isOffByDefault":true,"id":"md.example.search"}` {
		t.Errorf("the manifest that starts off is %s", got)
	}
}
