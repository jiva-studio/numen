package celquery

import (
	"regexp"
	"slices"
	"strings"

	"cel.dev/cel-go/common"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

const (
	messageArguments       = "searchQuery.takesArguments"
	messageNoArgs          = "searchQuery.takesNothing"
	messageText            = "searchQuery.takesText"
	messageTextAndOptional = "searchQuery.takesTextAndOptionalText"
	messageNumber          = "searchQuery.takesNumber"
	messageTextList        = "searchQuery.takesTextList"
	messageOneCondition    = "searchQuery.takesCondition"
	messageValue           = "searchQuery.takesValue"
	messageOperator        = "searchQuery.operatorNotAllowed"
	messageOperands        = "searchQuery.operandsMismatch"
	messageWrongType       = "searchQuery.wrongType"
)

var (
	noMatchingOverload  = regexp.MustCompile(`found no matching overload for '([^']+)'`)
	undeclaredReference = regexp.MustCompile(`undeclared reference to '([^']+)'`)
)

func newCheckProblems(source queryText, errs []*common.Error, catalog searchquery.Catalog) []searchquery.Problem {
	problems := make([]searchquery.Problem, len(errs))
	for i, err := range errs {
		offset := source.findNameStart(source.getOffset(err.Location))
		message, params := getCheckMessage(err.Message, catalog)
		problems[i] = searchquery.Problem{Position: source.getPosition(offset), Message: message, Params: params}
	}
	return problems
}

func getCheckMessage(message string, catalog searchquery.Catalog) (string, map[string]string) {
	if match := undeclaredReference.FindStringSubmatch(message); match != nil {
		if isOperator(match[1]) {
			return messageOperator, map[string]string{paramOperator: getOperatorText(match[1])}
		}
		return messageUnknownName, map[string]string{paramName: match[1]}
	}
	match := noMatchingOverload.FindStringSubmatch(message)
	if match == nil {
		return messageWrongType, nil
	}
	if isOperator(match[1]) {
		return messageOperands, map[string]string{paramOperator: getOperatorText(match[1])}
	}
	f, ok := catalog.FindFunction(match[1])
	if !ok {
		return messageWrongType, nil
	}
	return getArgumentsMessage(f)
}

func getArgumentsMessage(f searchquery.Function) (string, map[string]string) {
	oneText := []searchquery.ValueType{searchquery.TypeString}
	params := map[string]string{"function": f.Name}
	switch {
	case len(f.Args) == 0:
		return messageNoArgs, params
	case len(f.Args) == 1 && len(f.OptionalArgs) == 0:
		return getArgumentMessage(f.Args[0]), params
	case slices.Equal(f.Args, oneText) && slices.Equal(f.OptionalArgs, oneText):
		return messageTextAndOptional, params
	}
	names := make([]string, 0, len(f.Args)+len(f.OptionalArgs))
	for _, arg := range slices.Concat(f.Args, f.OptionalArgs) {
		names = append(names, searchquery.GetTypeName(arg))
	}
	params["arguments"] = strings.Join(names, ", ")
	return messageArguments, params
}

func getOperatorText(name string) string {
	return strings.Trim(name, "_@")
}

func getArgumentMessage(t searchquery.ValueType) string {
	switch t {
	case searchquery.TypeString:
		return messageText
	case searchquery.TypeInt:
		return messageNumber
	case searchquery.TypeStringList:
		return messageTextList
	case searchquery.TypeBool, searchquery.TypeSearchResults:
		return messageOneCondition
	case searchquery.TypeTimestamp, searchquery.TypeDyn:
	}
	return messageValue
}
