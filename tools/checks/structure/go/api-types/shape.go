package apitypes

import (
	"go/constant"
	"go/types"
	"reflect"
	"slices"
	"strings"
)

// shapeBuilder describes Go types as encoding/json writes and reads them.
type shapeBuilder struct {
	bindings map[*types.TypeParam]types.Type
}

func hasMethod(t types.Type, name string) bool {
	object, _, _ := types.LookupFieldOrMethod(types.NewPointer(t), true, nil, name)
	_, ok := object.(*types.Func)
	return ok
}

func listEnumValues(named *types.Named) []string {
	pkg := named.Obj().Pkg()
	if pkg == nil {
		return nil
	}
	var values []string
	for _, name := range pkg.Scope().Names() {
		value, ok := pkg.Scope().Lookup(name).(*types.Const)
		if !ok || !types.Identical(value.Type(), named) || value.Val().Kind() != constant.String {
			continue
		}
		if text := constant.StringVal(value.Val()); text != "" {
			values = append(values, text)
		}
	}
	slices.Sort(values)
	return slices.Compact(values)
}

func (b shapeBuilder) getShape(t types.Type, stack []types.Type) shape {
	t = types.Unalias(t)
	switch one := t.(type) {
	case *types.TypeParam:
		bound, ok := b.bindings[one]
		if !ok || len(stack) > 64 {
			return shape{Kind: kindOther, Text: one.String()}
		}
		return b.getShape(bound, append(stack, one))
	case *types.Pointer:
		return b.getShape(one.Elem(), stack)
	case *types.Named:
		if named, ok := getNamedShape(one, stack); ok {
			return named
		}
		stack = append(stack, one)
	}
	return b.getUnderlyingShape(t, stack)
}

func getNamedShape(one *types.Named, stack []types.Type) (shape, bool) {
	if slices.ContainsFunc(stack, func(seen types.Type) bool { return types.Identical(seen, one) }) || hasMethod(one, "MarshalJSON") {
		return shape{Kind: kindAny}, true
	}
	if hasMethod(one, "MarshalText") {
		return shape{Kind: kindString}, true
	}
	if basic, ok := one.Underlying().(*types.Basic); ok && basic.Info()&types.IsString != 0 {
		return shape{Kind: kindString, Values: listEnumValues(one)}, true
	}
	return shape{}, false
}

func (b shapeBuilder) getUnderlyingShape(t types.Type, stack []types.Type) shape {
	switch one := t.Underlying().(type) {
	case *types.Basic:
		return getBasicShape(one)
	case *types.Slice:
		return b.getListShape(one.Elem(), stack)
	case *types.Array:
		return b.getListShape(one.Elem(), stack)
	case *types.Map:
		element := b.getShape(one.Elem(), stack)
		return shape{Kind: kindRecord, Element: &element}
	case *types.Interface:
		return shape{Kind: kindAny}
	case *types.Struct:
		return shape{Kind: kindObject, Fields: b.getFields(one, stack)}
	}
	return shape{Kind: kindOther, Text: t.String()}
}

func getBasicShape(basic *types.Basic) shape {
	info := basic.Info()
	switch {
	case info&types.IsString != 0:
		return shape{Kind: kindString}
	case info&types.IsBoolean != 0:
		return shape{Kind: kindBoolean}
	case info&types.IsNumeric != 0 && info&types.IsComplex == 0:
		return shape{Kind: kindNumber}
	}
	return shape{Kind: kindOther, Text: basic.String()}
}

func (b shapeBuilder) getListShape(element types.Type, stack []types.Type) shape {
	if basic, ok := types.Unalias(element).(*types.Basic); ok && basic.Kind() == types.Byte {
		// encoding/json sends []byte as base64 text.
		return shape{Kind: kindString}
	}
	inner := b.getShape(element, stack)
	return shape{Kind: kindArray, Element: &inner}
}

func readJSONTag(tag string) (name string, options []string, isSkipped bool) {
	value, ok := reflect.StructTag(tag).Lookup("json")
	if !ok {
		return "", nil, false
	}
	if value == "-" {
		return "", nil, true
	}
	name, rest, _ := strings.Cut(value, ",")
	return name, strings.Split(rest, ","), false
}

func (b shapeBuilder) getFields(st *types.Struct, stack []types.Type) map[string]field {
	fields := map[string]field{}
	var embedded []*types.Struct
	for i := range st.NumFields() {
		one := st.Field(i)
		name, options, isSkipped := readJSONTag(st.Tag(i))
		if isSkipped {
			continue
		}
		if one.Embedded() && name == "" {
			if inner, ok := types.Unalias(getPointedType(one.Type())).Underlying().(*types.Struct); ok {
				embedded = append(embedded, inner)
				continue
			}
		}
		if !one.Exported() {
			continue
		}
		if name == "" {
			name = one.Name()
		}
		fields[name] = b.getField(one, options, stack)
	}
	for _, inner := range embedded {
		b.addEmbeddedFields(fields, inner, stack)
	}
	return fields
}

func (b shapeBuilder) getField(one *types.Var, options []string, stack []types.Type) field {
	_, isPointer := types.Unalias(one.Type()).(*types.Pointer)
	value := b.getShape(one.Type(), stack)
	if slices.Contains(options, "string") && (value.Kind == kindNumber || value.Kind == kindBoolean) {
		value = shape{Kind: kindString}
	}
	return field{
		IsOptional: isPointer || slices.Contains(options, "omitempty") || slices.Contains(options, "omitzero"),
		Shape:      value,
	}
}

func (b shapeBuilder) addEmbeddedFields(fields map[string]field, inner *types.Struct, stack []types.Type) {
	for name, one := range b.getFields(inner, stack) {
		if _, ok := fields[name]; !ok {
			fields[name] = one
		}
	}
}

func getPointedType(t types.Type) types.Type {
	if pointer, ok := types.Unalias(t).(*types.Pointer); ok {
		return pointer.Elem()
	}
	return t
}
