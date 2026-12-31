package apitypes

import (
	"go/token"
	"go/types"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func TestShapeBuilder_DescribesEveryFieldAsJSONWritesIt(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"model/model.go": writeGoSource(`package model

import "unsafe"

type Status string

const (
	StatusArchived Status = "read"
	StatusBorrowed Status = "lent"
	StatusEmpty    Status = ""
	Shelf                 = "ignored"
)

type Count int

const Zero Count = 0

type Book struct {
	Title string 'json:"title"'
}

type BookRef = *Book

type CustomJSON struct{ X int }

func (*CustomJSON) MarshalJSON() ([]byte, error) { return nil, nil }

type CustomText struct{ X int }

func (*CustomText) MarshalText() ([]byte, error) { return nil, nil }

type Recursive struct {
	Self *Recursive 'json:"self"'
}

type Base struct {
	ID       string 'json:"id"'
	Shadowed string 'json:"shadowed"'
}

type Linked struct {
	Link string 'json:"link"'
}

type Payload struct {
	Base
	*Linked
	Book       'json:"embeddedWithName"'
	Shadowed   int             'json:"shadowed"'
	Skipped    string          'json:"-"'
	unexported string
	Untagged   string          'yaml:"other"'
	Nested     Book
	Bytes      []byte          'json:"bytes"'
	Numbers    [2]int          'json:"numbers"'
	Books      []Book          'json:"books"'
	Record     map[string]bool 'json:"record"'
	Any        any             'json:"any"'
	NumberText int             'json:"numberText,omitempty,string"'
	BoolText   bool            'json:"boolText,string"'
	BookText   Book            'json:"bookText,string"'
	OmitZero   string          'json:"omitZero,omitzero"'
	Pointer    *string         'json:"pointer"'
	Status     Status          'json:"status"'
	Count      Count           'json:"count"'
	Alias      BookRef         'json:"alias"'
	JSON       CustomJSON      'json:"json"'
	Text       CustomText      'json:"text"'
	Recursive  Recursive       'json:"recursive"'
	Complex    complex128      'json:"complex"'
	Unsafe     unsafe.Pointer  'json:"unsafe"'
	Channel    chan int        'json:"channel"'
}
`),
	})
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	count, ok := pkgs[0].Types.Scope().Lookup("Count").Type().(*types.Named)
	if !ok {
		t.Fatal("Count is not a named type")
	}
	if values := listEnumValues(count); len(values) != 0 {
		t.Errorf("numeric constants give string values %q, want none", values)
	}
	text, number, boolean := shape{Kind: kindString}, shape{Kind: kindNumber}, shape{Kind: kindBoolean}
	book := newObject("title", false)
	want := map[string]field{
		"id":               {Shape: text},
		"link":             {Shape: text},
		"embeddedWithName": {Shape: book},
		"shadowed":         {Shape: number},
		"Untagged":         {Shape: text},
		"Nested":           {Shape: book},
		"bytes":            {Shape: text},
		"numbers":          {Shape: newList(kindArray, number)},
		"books":            {Shape: newList(kindArray, book)},
		"record":           {Shape: newList(kindRecord, boolean)},
		"any":              {Shape: shape{Kind: kindAny}},
		"numberText":       {IsOptional: true, Shape: text},
		"boolText":         {Shape: text},
		"bookText":         {Shape: book},
		"omitZero":         {IsOptional: true, Shape: text},
		"pointer":          {IsOptional: true, Shape: text},
		"status":           {Shape: newEnum("lent", "read")},
		"count":            {Shape: number},
		"alias":            {IsOptional: true, Shape: book},
		"json":             {Shape: shape{Kind: kindAny}},
		"text":             {Shape: text},
		"recursive":        {Shape: shape{Kind: kindObject, Fields: map[string]field{"self": {IsOptional: true, Shape: shape{Kind: kindAny}}}}},
		"complex":          {Shape: shape{Kind: kindOther, Text: "complex128"}},
		"unsafe":           {Shape: shape{Kind: kindOther, Text: "unsafe.Pointer"}},
		"channel":          {Shape: shape{Kind: kindOther, Text: "chan int"}},
	}
	got := shapeBuilder{}.getShape(pkgs[0].Types.Scope().Lookup("Payload").Type(), nil)
	if got.Kind != kindObject || len(got.Fields) != len(want) {
		t.Errorf("getShape(Payload) = a %s with the fields %q, want an object with the fields %q", got.Kind, getSortedKeys(got.Fields), getSortedKeys(want))
	}
	for name, one := range want {
		if !reflect.DeepEqual(got.Fields[name], one) {
			t.Errorf("the field %s = %+v, want %+v", name, got.Fields[name], one)
		}
	}
}

func TestShapeBuilder_FollowsABoundTypeParameterThroughAtMost64Types(t *testing.T) {
	parameter := types.NewTypeParam(types.NewTypeName(token.NoPos, nil, "T", nil), nil)
	bound := shapeBuilder{bindings: map[*types.TypeParam]types.Type{parameter: types.Typ[types.String]}}
	for _, one := range []struct {
		name    string
		builder shapeBuilder
		depth   int
		want    string
	}{
		{"an unbound parameter", shapeBuilder{}, 0, kindOther},
		{"a bound parameter", bound, 0, kindString},
		{"a bound parameter below 64 types", bound, 64, kindString},
		{"a bound parameter below 65 types", bound, 65, kindOther},
	} {
		if got := one.builder.getShape(parameter, make([]types.Type, one.depth)); got.Kind != one.want {
			t.Errorf("the shape of %s = %+v, want the kind %s", one.name, got, one.want)
		}
	}
}

func TestShapeBuilder_HandlesATypeOutsideAnyPackage(t *testing.T) {
	name := types.NewTypeName(token.NoPos, nil, "Label", nil)
	label := types.NewNamed(name, types.Typ[types.String], nil)
	if got := (shapeBuilder{}).getShape(label, nil); got.Kind != kindString || len(got.Values) != 0 {
		t.Errorf("shape = %+v, want a string without enum values", got)
	}
}

func TestJSONTag_IgnoresOtherTagNamespaces(t *testing.T) {
	name, options, isSkipped := readJSONTag(`yaml:"other,omitempty"`)
	if name != "" || options != nil || isSkipped {
		t.Errorf("tag = %q, %v, %v, want no JSON name or options and a visible field", name, options, isSkipped)
	}
}
