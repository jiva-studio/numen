package corecalls_test

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/corecalls"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

func listCoreCalls() []string {
	var calls []string
	protoregistry.GlobalFiles.RangeFilesByPackage(v1.File_numen_v1_note_proto.Package(), func(file protoreflect.FileDescriptor) bool {
		for i := range file.Services().Len() {
			service := file.Services().Get(i)
			for j := range service.Methods().Len() {
				calls = append(calls, string(service.FullName())+"/"+string(service.Methods().Get(j).Name()))
			}
		}
		return true
	})
	return calls
}

func TestEveryCallOfTheCoreHasOneDecision(t *testing.T) {
	text, err := os.ReadFile("calls.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Refused         map[string][]string `json:"refused"`
		RefusedServices []string            `json:"refusedServices"`
	}
	if err := json.Unmarshal(text, &file); err != nil {
		t.Fatal(err)
	}
	allowed, err := corecalls.ReadAllowed()
	if err != nil {
		t.Fatal(err)
	}
	decisions := map[string]int{}
	for service, calls := range allowed {
		for call := range calls {
			decisions[service+"/"+call]++
		}
	}
	for service, calls := range file.Refused {
		for _, call := range calls {
			decisions[service+"/"+call]++
		}
	}
	served := listCoreCalls()
	if len(served) == 0 {
		t.Fatal("the schema of the core has no calls")
	}

	for _, call := range served {
		service, _, _ := strings.Cut(call, "/")
		count := decisions[call]
		if slices.Contains(file.RefusedServices, service) {
			count++
		}
		if count != 1 {
			t.Errorf("calls.json holds %d decisions for %s, want it allowed or refused", count, call)
		}
	}
	for call := range decisions {
		if !slices.Contains(served, call) {
			t.Errorf("calls.json names %s, which the core does not have", call)
		}
	}
	for _, service := range file.RefusedServices {
		if !slices.ContainsFunc(served, func(call string) bool { return strings.HasPrefix(call, service+"/") }) {
			t.Errorf("calls.json refuses the service %s, which the core does not have", service)
		}
	}
}

func TestTheWindowCallsWhatIsAllowed(t *testing.T) {
	text, err := os.ReadFile("../../ui/src/shared/api/coreCalls.json")
	if err != nil {
		t.Fatal(err)
	}
	var called corecalls.CallSet
	if err := json.Unmarshal(text, &called); err != nil {
		t.Fatal(err)
	}

	allowed, err := corecalls.ReadAllowed()

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(called, allowed) {
		t.Errorf("coreCalls.json of the window holds %v, and calls.json allows %v", called, allowed)
	}
}
