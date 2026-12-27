package celquery

import (
	"testing"

	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/types"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func TestAnArgumentIsALiteralOfItsType(t *testing.T) {
	factory := ast.NewExprFactory()
	text := factory.NewLiteral(2, types.String("hi"))

	if _, ok := getArgument(factory.NewIdent(1, "x"), "a", searchquery.TypeString); ok {
		t.Error("getArgument of a name = true, want false")
	}
	if _, ok := getArgument(text, "a", searchquery.TypeInt); ok {
		t.Error("getArgument of a text for a number = true, want false")
	}
	if argument, ok := getArgument(text, "a", searchquery.TypeString); !ok || argument.String != "hi" {
		t.Errorf("getArgument of a text = %+v, %v, want hi", argument, ok)
	}
	if argument, ok := getArgument(factory.NewLiteral(3, types.Bool(true)), "flag", searchquery.TypeBool); !ok || !argument.Bool {
		t.Errorf("getArgument of true = %+v, %v, want true", argument, ok)
	}
}
