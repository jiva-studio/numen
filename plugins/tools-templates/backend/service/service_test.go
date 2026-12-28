package service

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	pathpkg "path"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/ulid"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/usecase/newnote"
)

const meeting = "---\ntype: meeting\n---\n# {{ .title }}\n\nAttendees\n"

func getToday() time.Time { return time.Date(2026, 11, 14, 9, 5, 0, 0, time.UTC) }

type testWeb struct {
	*httptest.Server
	vault *testsupport.Vault
}

func newVault(files map[string]string) *testsupport.Vault { return &testsupport.Vault{Files: files} }

func newWeb(t *testing.T, vault *testsupport.Vault) *testWeb {
	t.Helper()
	source := new(clocktest.Fake)
	source.Set(getToday())
	handler, err := server.NewLinkedHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": "plugin-token"}, func(s *server.Server) error {
		return mount(s, vault, source, ulid.NewGenerator(rand.Reader), rand.Reader)
	})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return &testWeb{Server: web, vault: vault}
}

func post(t *testing.T, web *httptest.Server, path, body string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, web.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer plugin-token")
	res, err := web.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, data
}

func createNote(t *testing.T, web *testWeb, template, folder string) (int, []byte) {
	t.Helper()
	return createNoteWith(t, web, template, folder, nil)
}

func createNoteAs(t *testing.T, web *testWeb, template, folder, name string) (int, []byte) {
	t.Helper()
	return sendCreateNote(t, web, api.CreateNoteRequest{Template: template, Folder: folder, Name: name, Values: nil, Etag: newnote.ComputeEtag(web.vault.Files[template])})
}

func listFields(t *testing.T, web *testWeb, template string) (int, []byte) {
	t.Helper()
	body, err := json.Marshal(api.ListFieldsRequest{Template: template, Folder: "work"})
	if err != nil {
		t.Fatal(err)
	}
	return post(t, web.Server, "/"+api.Service+"/"+api.MethodListFields, string(body))
}

func createNoteWith(t *testing.T, web *testWeb, template, folder string, values map[string]string) (int, []byte) {
	t.Helper()
	name := strings.TrimSuffix(pathpkg.Base(template), ".md")
	return sendCreateNote(t, web, api.CreateNoteRequest{Template: template, Folder: folder, Name: name, Values: values, Etag: newnote.ComputeEtag(web.vault.Files[template])})
}

func sendCreateNote(t *testing.T, web *testWeb, request api.CreateNoteRequest) (int, []byte) {
	t.Helper()
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return post(t, web.Server, "/"+api.Service+"/"+api.MethodCreateNote, string(body))
}

func readFailure(t *testing.T, body []byte) server.APIError {
	t.Helper()
	var failure server.APIError
	if err := json.Unmarshal(body, &failure); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return failure
}

func TestCreateNoteReturnsThePathOfTheNewNote(t *testing.T) {
	vault := newVault(map[string]string{"Templates/Meeting.md": meeting})
	web := newWeb(t, vault)

	status, body := createNote(t, web, "Templates/Meeting.md", "work")

	var got api.CreateNoteResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if status != http.StatusOK || got.Path != "work/Meeting.md" || got.Warning != "" {
		t.Fatalf("CreateNote = %d %s", status, body)
	}
	if content, isThere := vault.Files["work/Meeting.md"]; !isThere || !strings.Contains(content, "# Meeting\n") {
		t.Errorf("the note is %q (%v)", content, isThere)
	}
}

const asking = "# {{ prompt \"Client\" \"Acme\" }} {{ select \"Kind\" \"call\" \"visit\" }}\n"

func TestListFieldsReturnsWhatTheTemplateAsks(t *testing.T) {
	vault := newVault(map[string]string{"Templates/Visit.md": asking, "Templates/Plain.md": meeting})
	web := newWeb(t, vault)

	status, body := listFields(t, web, "Templates/Visit.md")
	var got api.ListFieldsResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	want := []api.Field{
		{Kind: api.KindText, Label: "Client", Options: []string{}, Default: "Acme"},
		{Kind: api.KindSelect, Label: "Kind", Options: []string{"call", "visit"}, Default: "call"},
	}
	if status != http.StatusOK || !reflect.DeepEqual(got.Fields, want) || got.Name != "Visit" {
		t.Errorf("ListFields = %d %s", status, body)
	}
	vault.Files["work/Plain.md"] = "taken"
	if status, body := listFields(t, web, "Templates/Plain.md"); status != http.StatusOK || !strings.Contains(string(body), `"fields":[]`) || !strings.Contains(string(body), `"name":"Plain 2"`) {
		t.Errorf("ListFields of a plain template = %d %s", status, body)
	}
	if status, body := listFields(t, web, "Notes/x.md"); status != http.StatusPreconditionFailed {
		t.Errorf("ListFields of a note that is no template = %d %s", status, body)
	}
}

func TestCreateNoteWritesTheValues(t *testing.T) {
	vault := newVault(map[string]string{"Templates/Visit.md": asking})
	web := newWeb(t, vault)

	status, body := createNoteWith(t, web, "Templates/Visit.md", "work", map[string]string{"Client": "Globex", "Kind": "visit"})

	if content := vault.Files["work/Visit.md"]; status != http.StatusOK || !strings.Contains(content, "# Globex visit\n") {
		t.Errorf("CreateNote = %d %s, note %q", status, body, content)
	}
	vault.Files["Templates/Other.md"] = asking
	status, body = createNoteWith(t, web, "Templates/Other.md", "work", map[string]string{"Kind": "nap"})
	want := server.APIError{
		Code: server.CodeFailedPrecondition, Message: "error.notAnOption",
		Params: map[string]string{"value": "nap", "label": "Kind", "options": "call, visit"},
	}
	if failure := readFailure(t, body); status != http.StatusPreconditionFailed || !reflect.DeepEqual(failure, want) {
		t.Errorf("CreateNote with a bad option = %d %s", status, body)
	}
}

func TestMapTheErrorsOfTheUseCaseToTheirCodes(t *testing.T) {
	files := map[string]string{
		"Templates/Meeting.md": meeting, "Notes/Meeting.md": meeting, "taken/Meeting.md": "taken",
		"Templates/Broken.md": "# {{ .title }}\n{{ if }}\n", "Templates/@draft.md": "---\nname: {{ .title }}\n---\n", "Templates/Binary.md": "\xff\xfe\x00",
		"Templates/Big.md": strings.Repeat("x", newnote.MaxTemplateSize+1), "Templates/Endless.md": "{{ range 1000000000 }}x{{ end }}",
	}
	valid := api.CreateNoteRequest{Template: "Templates/Meeting.md", Folder: "work", Name: "Meeting"}
	useTemplate := func(path string) func(*api.CreateNoteRequest) {
		return func(request *api.CreateNoteRequest) { request.Template = path }
	}
	for _, c := range []struct {
		name    string
		readErr error
		change  func(*api.CreateNoteRequest)
		status  int
		code    server.ErrorCode
		message string
		params  map[string]string
	}{
		{"a path no mask names", nil, useTemplate("Notes/Meeting.md"), 412, server.CodeFailedPrecondition, "error.notATemplate", map[string]string{"path": "Notes/Meeting.md"}},
		{"a missing template", nil, useTemplate("Templates/Nothing.md"), 404, server.CodeNotFound, "error.noTemplate", map[string]string{"path": "Templates/Nothing.md"}},
		{"a template that is not text", nil, useTemplate("Templates/Binary.md"), 412, server.CodeFailedPrecondition, "error.templateNotText", nil},
		{"a template that is too large", nil, useTemplate("Templates/Big.md"), 412, server.CodeFailedPrecondition, "error.templateTooLarge", map[string]string{"size": "256"}},
		{"a template that writes too much", nil, useTemplate("Templates/Endless.md"), 412, server.CodeFailedPrecondition, "error.outputTooLarge", nil},
		{"a template that does not parse", nil, useTemplate("Templates/Broken.md"), 412, server.CodeFailedPrecondition, "error.invalidNote", map[string]string{
			"reason": "invalid template: template: Broken.md:2",
		}},
		{"frontmatter that is invalid after substitution", nil, func(request *api.CreateNoteRequest) {
			request.Template, request.Name = "Templates/@draft.md", "@draft"
		}, 412, server.CodeFailedPrecondition, "error.invalidNote", map[string]string{"reason": ""}},
		{"a template that changed", nil, func(request *api.CreateNoteRequest) { request.Etag = "listed" }, 412, server.CodeFailedPrecondition, "error.templateChanged", nil},
		{"a folder outside the vault", nil, func(request *api.CreateNoteRequest) { request.Folder = "../x" }, 412, server.CodeFailedPrecondition, "error.invalidFolder", map[string]string{"folder": "../x"}},
		{"a name no note can have", nil, func(request *api.CreateNoteRequest) { request.Name = "a/b" }, 400, server.CodeInvalidArgument, "error.nameNotAllowed", map[string]string{
			"name": "a/b", "allowed": "a-b",
		}},
		{"a name with nothing a file name can have", nil, func(request *api.CreateNoteRequest) { request.Name = "..." }, 400, server.CodeInvalidArgument, "error.invalidName", nil},
		{"a name that is taken", nil, func(request *api.CreateNoteRequest) { request.Folder = "taken" }, 409, server.CodeAlreadyExists, "error.nameTaken", map[string]string{"path": "taken/Meeting.md"}},
		{"no vault", host.ErrNoVault, useTemplate(valid.Template), 412, server.CodeFailedPrecondition, "error.noVault", nil},
		{"a denied host call", host.ErrPermissionDenied, useTemplate(valid.Template), 403, server.CodePermissionDenied, "read the template Templates/Meeting.md: ", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			vault := newVault(maps.Clone(files))
			vault.ReadErr = c.readErr
			request := valid
			c.change(&request)
			if request.Etag == "" {
				request.Etag = newnote.ComputeEtag(files[request.Template])
			}

			status, body := sendCreateNote(t, newWeb(t, vault), request)

			failure := readFailure(t, body)
			if status != c.status || failure.Code != c.code || !strings.HasPrefix(failure.Message, c.message) {
				t.Errorf("CreateNote = %d %s, want %d %s %q", status, body, c.status, c.code, c.message)
			}
			if !maps.EqualFunc(failure.Params, c.params, strings.HasPrefix) {
				t.Errorf("params = %q, want %q", failure.Params, c.params)
			}
			if len(vault.Files) != len(files) {
				t.Errorf("a note was made: %v", vault.Files)
			}
		})
	}
}

func TestCreateNoteUsesTheNameGiven(t *testing.T) {
	vault := newVault(map[string]string{"Templates/Meeting.md": meeting})
	web := newWeb(t, vault)

	status, body := createNoteAs(t, web, "Templates/Meeting.md", "work", "Kickoff")

	if content, isThere := vault.Files["work/Kickoff.md"]; status != http.StatusOK || !isThere || !strings.Contains(content, "# Kickoff\n") {
		t.Errorf("CreateNote = %d %s, note %q", status, body, content)
	}
}

func TestTheHostConfiguresTheMasksOfTheTemplates(t *testing.T) {
	vault := newVault(map[string]string{"Templates/Meeting.md": meeting, "Models/Book.md": meeting})
	web := newWeb(t, vault)

	if status, body := createNote(t, web, "Models/Book.md", "work"); status != http.StatusPreconditionFailed {
		t.Errorf("before the setting: CreateNote = %d %s", status, body)
	}
	if status, body := post(t, web.Server, "/numen.v1.PluginLifecycleService/Configure", `{"values":{"templates":" /Models/** , **/*.tpl.md "}}`); status != http.StatusOK {
		t.Fatalf("Configure = %d %s", status, body)
	}

	if status, body := createNote(t, web, "Models/Book.md", "work"); status != http.StatusOK {
		t.Errorf("after the setting: CreateNote = %d %s", status, body)
	}
	if status, body := createNote(t, web, "Templates/Meeting.md", "work"); status != http.StatusPreconditionFailed {
		t.Errorf("the old masks: CreateNote = %d %s", status, body)
	}
}

func TestAnswerWithTheNoteWhenItCannotBeIndexed(t *testing.T) {
	vault := newVault(map[string]string{"Templates/Meeting.md": meeting})
	vault.ScanErr = errors.New("index is down")

	status, body := createNote(t, newWeb(t, vault), "Templates/Meeting.md", "work")

	var got api.CreateNoteResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if status != http.StatusOK || got.Path != "work/Meeting.md" || !strings.Contains(got.Warning, "not indexed") || !strings.Contains(got.Warning, "index is down") {
		t.Errorf("CreateNote = %d %s", status, body)
	}
}
