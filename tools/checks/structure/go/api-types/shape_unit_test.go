package apitypes

import (
	"go/token"
	"go/types"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func TestShapeBuilderCoversPrimitivesEnumsGenericsEmbeddedAndCustomMarshal(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"model/model.go": `package model

type Status string

const (
	StatusOpen   Status = "open"
	StatusClosed Status = "closed"
	StatusEmpty  Status = ""
	OtherConst          = "ignored"
)

type CustomJSON struct{ X int }
func (*CustomJSON) MarshalJSON() ([]byte, error) { return nil, nil }

type CustomText struct{ X int }
func (*CustomText) MarshalText() ([]byte, error) { return nil, nil }

type Recursive struct {
	Self *Recursive ` + "`json:\"self,omitempty\"`" + `
}

type Base struct {
	ID      string ` + "`json:\"id\"`" + `
	Overlap string ` + "`json:\"overlap\"`" + `
}

type Payload struct {
	Base
	Overlap    int               ` + "`json:\"overlap\"`" + `
	Skipped    string            ` + "`json:\"-\"`" + `
	unexported string
	Untagged   string
	RawBytes   []byte            ` + "`json:\"rawBytes\"`" + `
	Nums       [2]int            ` + "`json:\"nums\"`" + `
	Dict       map[string]bool   ` + "`json:\"dict\"`" + `
	AnyVal     any               ` + "`json:\"anyVal\"`" + `
	StrNum     int               ` + "`json:\"strNum,string\"`" + `
	StrBool    bool              ` + "`json:\"strBool,string\"`" + `
	OptZero    string            ` + "`json:\"optZero,omitzero\"`" + `
	PtrField   *string           ` + "`json:\"ptrField\"`" + `
	State      Status            ` + "`json:\"state\"`" + `
	CJ         CustomJSON        ` + "`json:\"cj\"`" + `
	CT         CustomText        ` + "`json:\"ct\"`" + `
	Rec        Recursive         ` + "`json:\"rec\"`" + `
	ComplexVal complex128        ` + "`json:\"complexVal\"`" + `
}

type Box[T any] struct {
	Value T ` + "`json:\"value\"`" + `
}
`,
	})
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	var modelPkg *packages.Package
	for _, p := range pkgs {
		if p.PkgPath == "fixture/model" {
			modelPkg = p
		}
	}
	if modelPkg == nil {
		t.Fatal("fixture/model not found")
	}

	b := shapeBuilder{bindings: map[*types.TypeParam]types.Type{}}
	payloadType := modelPkg.Types.Scope().Lookup("Payload").Type()
	got := b.getShape(payloadType, nil)
	if got.Kind != kindObject {
		t.Fatalf("Payload kind = %q, want object", got.Kind)
	}
	if _, hasSkipped := got.Fields["Skipped"]; hasSkipped {
		t.Error("Skipped field with json:\"-\" should be omitted")
	}
	if _, hasUnexported := got.Fields["unexported"]; hasUnexported {
		t.Error("unexported field should be omitted")
	}
	if got.Fields["id"].Shape.Kind != kindString {
		t.Errorf("embedded id field = %+v, want string", got.Fields["id"])
	}
	if got.Fields["overlap"].Shape.Kind != kindNumber {
		t.Errorf("outer overlap field should shadow embedded Base.Overlap, got %+v", got.Fields["overlap"])
	}
	if got.Fields["Untagged"].Shape.Kind != kindString {
		t.Errorf("Untagged field = %+v, want string", got.Fields["Untagged"])
	}
	if got.Fields["rawBytes"].Shape.Kind != kindString {
		t.Errorf("[]byte should be string, got %+v", got.Fields["rawBytes"])
	}
	if got.Fields["nums"].Shape.Kind != kindArray || got.Fields["nums"].Shape.Element.Kind != kindNumber {
		t.Errorf("nums = %+v, want array of number", got.Fields["nums"])
	}
	if got.Fields["dict"].Shape.Kind != kindRecord || got.Fields["dict"].Shape.Element.Kind != kindBoolean {
		t.Errorf("dict = %+v, want record of boolean", got.Fields["dict"])
	}
	if got.Fields["anyVal"].Shape.Kind != kindAny {
		t.Errorf("anyVal = %+v, want any", got.Fields["anyVal"])
	}
	if got.Fields["strNum"].Shape.Kind != kindString || got.Fields["strBool"].Shape.Kind != kindString {
		t.Errorf("string-tagged num/bool = %+v / %+v, want string", got.Fields["strNum"], got.Fields["strBool"])
	}
	if !got.Fields["optZero"].IsOptional || !got.Fields["ptrField"].IsOptional || got.Fields["Untagged"].IsOptional {
		t.Error("IsOptional mismatch on optZero / ptrField / Untagged")
	}
	if got.Fields["state"].Shape.Kind != kindString || !slices.Equal(got.Fields["state"].Shape.Values, []string{"closed", "open"}) {
		t.Errorf("state enum = %+v, want [closed open]", got.Fields["state"])
	}
	if got.Fields["cj"].Shape.Kind != kindAny {
		t.Errorf("CustomJSON = %+v, want any", got.Fields["cj"])
	}
	if got.Fields["ct"].Shape.Kind != kindString {
		t.Errorf("CustomText = %+v, want string", got.Fields["ct"])
	}
	if got.Fields["rec"].Shape.Fields["self"].Shape.Kind != kindAny {
		t.Errorf("Recursive.Self = %+v, want any (cycle broken)", got.Fields["rec"].Shape.Fields["self"])
	}
	if got.Fields["complexVal"].Shape.Kind != kindOther {
		t.Errorf("complex128 = %+v, want other", got.Fields["complexVal"])
	}

	// TypeParam bound vs unbound and deep stack guard.
	boxNamed, ok := modelPkg.Types.Scope().Lookup("Box").Type().(*types.Named)
	if !ok {
		t.Fatal("Box is not *types.Named")
	}
	tp := boxNamed.TypeParams().At(0)
	if unbound := b.getShape(tp, nil); unbound.Kind != kindOther {
		t.Errorf("unbound TypeParam = %+v, want other", unbound)
	}
	boundBuilder := shapeBuilder{bindings: map[*types.TypeParam]types.Type{tp: types.Typ[types.Int]}}
	if bound := boundBuilder.getShape(tp, nil); bound.Kind != kindNumber {
		t.Errorf("bound TypeParam = %+v, want number", bound)
	}
	deepStack := make([]types.Type, 65)
	if deep := boundBuilder.getShape(tp, deepStack); deep.Kind != kindOther {
		t.Errorf("deep TypeParam = %+v, want other", deep)
	}

	// listEnumValues on universe named type (Pkg() == nil).
	errNamed, ok := types.Universe.Lookup("error").Type().(*types.Named)
	if !ok {
		t.Fatal("error is not *types.Named")
	}
	if vals := listEnumValues(errNamed); vals != nil {
		t.Errorf("listEnumValues(error) = %v, want nil", vals)
	}

	// getPointedType on non-pointer returns unchanged.
	if pt := getPointedType(types.Typ[types.String]); pt != types.Typ[types.String] {
		t.Errorf("getPointedType(string) = %v", pt)
	}

	// hasMethod returns false for missing method.
	if hasMethod(types.NewNamed(types.NewTypeName(token.NoPos, modelPkg.Types, "NoM", nil), types.NewStruct(nil, nil), nil), "MarshalJSON") {
		t.Error("hasMethod(NoM, MarshalJSON) = true, want false")
	}
}
