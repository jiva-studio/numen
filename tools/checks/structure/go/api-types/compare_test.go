package apitypes

import (
	"slices"
	"strings"
	"testing"
)

func newEnum(values ...string) shape { return shape{Kind: kindString, Values: values} }

func newList(kind string, element shape) shape { return shape{Kind: kind, Element: &element} }

func newObject(name string, isOptional bool) shape {
	return shape{Kind: kindObject, Fields: map[string]field{name: {IsOptional: isOptional, Shape: shape{Kind: kindString}}}}
}

func TestCompareShapes_ReportsEachDifference(t *testing.T) {
	text, number := shape{Kind: kindString}, shape{Kind: kindNumber}
	for _, one := range []struct {
		name      string
		goShape   shape
		tsShape   shape
		isRequest bool
		want      []string
	}{
		{name: "any in Go", goShape: shape{Kind: kindAny}, tsShape: number},
		{name: "any in TypeScript", goShape: number, tsShape: shape{Kind: kindAny}},
		{name: "the same kind", goShape: text, tsShape: text},
		{name: "two kinds", goShape: text, tsShape: number, want: []string{"x: Go has a string, TypeScript has a number"}},
		{name: "a list and an object", goShape: newList(kindArray, text), tsShape: newObject("path", false), want: []string{"x: Go has an array, TypeScript has an object"}},
		{
			name:    "a type without a JSON form on both sides",
			goShape: shape{Kind: kindOther, Text: "chan int"},
			tsShape: shape{Kind: kindOther, Text: "unknown"},
			want:    []string{"x: Go has chan int, TypeScript has unknown"},
		},
		{name: "the same values in another order", goShape: newEnum("a", "b"), tsShape: newEnum("b", "a", "")},
		{name: "other values", goShape: newEnum("a", "b"), tsShape: newEnum("b", "c"), want: []string{"x: value a is missing in TypeScript", "x: value c is not in Go"}},
		{name: "two single values", goShape: newEnum("a"), tsShape: newEnum("b"), want: []string{"x: value a is missing in TypeScript", "x: value b is not in Go"}},
		{name: "one value and a plain string", goShape: newEnum("a"), tsShape: text, want: []string{"x: Go has an enumeration (a), TypeScript has a plain string"}},
		{name: "a plain string and one value", goShape: text, tsShape: newEnum("a"), want: []string{"x: TypeScript has an enumeration (a), Go has a plain string"}},
		{name: "a plain string and values", goShape: text, tsShape: newEnum("z", "a"), want: []string{"x: TypeScript has an enumeration (a, z), Go has a plain string"}},
		{name: "the elements of a list", goShape: newList(kindArray, number), tsShape: newList(kindArray, text), want: []string{"x[]: Go has a number, TypeScript has a string"}},
		{name: "the values of a record", goShape: newList(kindRecord, number), tsShape: newList(kindRecord, text), want: []string{"x[]: Go has a number, TypeScript has a string"}},
		{name: "a list without an element in Go", goShape: shape{Kind: kindArray}, tsShape: newList(kindArray, text)},
		{name: "a list without an element in TypeScript", goShape: newList(kindArray, text), tsShape: shape{Kind: kindArray}},
		{name: "a field optional on both sides", goShape: newObject("note", true), tsShape: newObject("note", true)},
		{name: "a field optional in Go", goShape: newObject("note", true), tsShape: newObject("note", false), want: []string{"x.note: Go omits it when empty, TypeScript says it is always there"}},
		{name: "a field optional in TypeScript", goShape: newObject("note", false), tsShape: newObject("note", true), want: []string{"x.note: Go always sends it, TypeScript says it may be absent"}},
		{name: "a request field optional in Go", goShape: newObject("note", true), tsShape: newObject("note", false), isRequest: true},
		{name: "a request field optional in TypeScript", goShape: newObject("note", false), tsShape: newObject("note", true), isRequest: true},
	} {
		t.Run(one.name, func(t *testing.T) {
			var got []string
			compareShapes(&got, "x", one.goShape, one.tsShape, one.isRequest)
			if !slices.Equal(got, one.want) {
				t.Errorf("findings = %q, want %q", got, one.want)
			}
		})
	}
}

// A frontend with a call the type checker cannot read is not also reported as one that calls nothing.
func TestCompareAPIs_NamesThePlaceOfEachFinding(t *testing.T) {
	methods := []servedMethod{{service: "example.tools", name: "Save", request: shape{Kind: kindString}, response: shape{Kind: kindBoolean}}}
	served := map[string][]servedMethod{"attic": methods, "shelf": methods, "tools": methods}
	frontends := map[string]frontend{
		"attic": {},
		"shelf": {Failures: []tsFailure{{Place: "api.ts:1", Reason: "dynamic"}}},
		"tools": {Calls: []tsCall{
			{Method: "Save", Place: "api.ts:2", Request: shape{Kind: kindNumber}, Response: shape{Kind: kindNumber}},
			{Method: "Burn", Place: "api.ts:3"},
		}},
	}
	findings, count := compareAPIs(served, frontends)
	if count.methods != 3 || count.calls != 2 {
		t.Errorf("count = %+v, want 3 methods and 2 calls", count)
	}
	var got []string
	for _, one := range findings {
		got = append(got, one.place+": "+one.text)
	}
	want := []string{
		"plugins/attic: the backend serves 1 JSON method(s), and neither its frontend nor, for a plugin without one, the phone app calls any of them",
		"plugins/shelf/api.ts:1: the frontend calls a method whose name or types the type checker cannot read: dynamic",
		"plugins/tools/api.ts:2: Save request: Go has a string, TypeScript has a number",
		"plugins/tools/api.ts:2: Save response: Go has a boolean, TypeScript has a number",
		"plugins/tools/api.ts:3: the frontend calls Burn, which the backend does not serve",
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestPhoneCalls_ReachOnlyPluginsWithoutAFrontend(t *testing.T) {
	served := map[string][]servedMethod{
		"attic": {{name: "Read"}},
		"shelf": {{name: "Read"}},
		"meter": {{name: "Count"}},
	}
	frontends := map[string]frontend{"attic": {Files: 1}}
	phone := frontend{Calls: []tsCall{{Place: "src/calls.ts:1", Method: "Read"}, {Place: "src/calls.ts:2", Method: "Count"}}}
	addPhoneCalls(served, frontends, phone, "apps/phone/ui")
	if len(frontends["attic"].Calls) != 0 {
		t.Errorf("attic received phone calls despite having a frontend: %+v", frontends["attic"].Calls)
	}
	for plugin, method := range map[string]string{"shelf": "Read", "meter": "Count"} {
		calls := frontends[plugin].Calls
		if len(calls) != 1 || calls[0].Method != method {
			t.Errorf("%s calls = %+v, want only %s", plugin, calls, method)
		}
	}
}
