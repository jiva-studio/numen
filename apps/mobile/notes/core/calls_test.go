package core_test

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/corecalls"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// getStatus asks with GET, which a served call turns away before it runs and a path the phone does not serve answers
// with 404.
func (p *phone) getStatus(t *testing.T, path string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:"+strconv.Itoa(p.port)+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.core.Token())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("asking %s: %v", path, err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
}

func TestThePhoneServesOnlyTheListedCallsOfTheCore(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	allowed, err := corecalls.ReadAllowed()
	if err != nil {
		t.Fatal(err)
	}

	protoregistry.GlobalFiles.RangeFilesByPackage(v1.File_numen_v1_note_proto.Package(), func(file protoreflect.FileDescriptor) bool {
		for i := range file.Services().Len() {
			service := file.Services().Get(i)
			for j := range service.Methods().Len() {
				name, call := string(service.FullName()), string(service.Methods().Get(j).Name())
				status := p.getStatus(t, "/"+name+"/"+call)
				if isServed := status != http.StatusNotFound; isServed != allowed[name][call] {
					t.Errorf("%s/%s answered %d, and the list allows it: %v", name, call, status, allowed[name][call])
				}
			}
		}
		return true
	})
}

func TestThePhoneServesNoPageAndNoPluginFile(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	for _, path := range []string{
		"/", "/index.html", "/assets/Shopping%20list.md", "/plugin/md.numen.themes.presets/manifest.json",
		"/plugin-pictures/md.numen.themes.presets/icon.png", "/numen.v1.NoteService", "/numen.v1.NoteService/", "//numen.v1.NoteService/ReadNote",
	} {
		if status := p.getStatus(t, path); status != http.StatusNotFound {
			t.Errorf("%s answered %d, want %d", path, status, http.StatusNotFound)
		}
	}
}

func TestThePhoneServesThePluginServicesItsWindowCalls(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	for _, service := range []string{
		p.core.GetServiceName("sync"), p.core.GetServiceName("account"), p.core.GetServiceName("compute"),
		p.core.GetServiceName("chatHistory"), "md.numen.tools.taxonomy",
	} {
		if status, answer := p.send(t, "/"+service+"/GetStatus", map[string]any{}, false); status != http.StatusUnauthorized {
			t.Errorf("%s without the token answered %d: %s, want %d", service, status, answer, http.StatusUnauthorized)
		}
	}
}
