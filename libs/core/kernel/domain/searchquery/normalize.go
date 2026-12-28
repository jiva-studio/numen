package searchquery

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// The messages of the problems Normalize and CheckQueryText find.
const (
	messageQueryBytes   = "searchQuery.queryTooLong"
	messageTextSize     = "searchQuery.textSize"
	messageConditions   = "searchQuery.tooManyConditions"
	messagePathPrefixes = "searchQuery.tooManyPathPrefixes"
	messageNoPositive   = "searchQuery.noPositiveCondition"
	messageKind         = "searchQuery.unknownKind"
)

// CheckQueryText returns a *ParseError when the text of a query is longer than the limit.
func CheckQueryText(text string, limits Limits) error {
	if len(text) <= limits.MaxQueryBytes {
		return nil
	}
	return &ParseError{Problems: []Problem{{Position: StartPosition(), Message: messageQueryBytes, Params: getCountParams(limits.MaxQueryBytes)}}}
}

// Normalize turns the tree a parser emitted into a Query: negations pushed to the leaves by De Morgan,
// nested groups of one operator flattened, and equal conditions given one index. A tree that breaks a rule
// of the language, a kind that is not among kinds included, returns a *ParseError with every problem. A date
// without an offset is read in zone.
func Normalize(raw RawNode, kinds []string, limits Limits, zone *time.Location) (Query, error) {
	n := normalizer{kinds: kinds, limits: limits, zone: zone}
	root := n.convert(raw, false)
	n.checkHasPositiveLeaf(root)
	q := Query{Root: root, Conditions: n.conditions, Sets: n.sets, Calls: n.calls, IsSearchResults: hasChunkLeaf(root)}
	q.Stages = n.convertStages(raw.Stages, GetDefaultRerankQuery(q))
	if len(n.problems) > 0 {
		return Query{}, &ParseError{Problems: n.problems}
	}
	return q, nil
}

type normalizer struct {
	kinds      []string
	limits     Limits
	zone       *time.Location
	sets       []SetCondition
	conditions []Condition
	calls      []Call
	prefixes   []string
	problems   []Problem
}

func (n *normalizer) addProblem(position Position, message string, params map[string]string) {
	n.problems = append(n.problems, Problem{Position: position, Message: message, Params: params})
}

func (n *normalizer) convert(raw RawNode, isNegated bool) Node {
	switch raw.Operator {
	case OperatorNot:
		if len(raw.Children) != 1 {
			return Node{Operator: OperatorAnd}
		}
		return n.convert(raw.Children[0], !isNegated)
	case OperatorAnd, OperatorOr:
		return n.convertGroup(raw, isNegated)
	case OperatorLeaf:
		return n.convertLeaf(raw.Leaf, isNegated)
	}
	return Node{Operator: OperatorAnd}
}

func (n *normalizer) convertGroup(raw RawNode, isNegated bool) Node {
	operator := raw.Operator
	if isNegated {
		operator = getOtherOperator(operator)
	}
	group := Node{Operator: operator}
	for _, child := range raw.Children {
		converted := n.convert(child, isNegated)
		if converted.Operator == operator {
			group.Children = append(group.Children, converted.Children...)
			continue
		}
		group.Children = append(group.Children, converted)
	}
	return group
}

func getOtherOperator(operator Operator) Operator {
	if operator == OperatorAnd {
		return OperatorOr
	}
	return OperatorAnd
}

func (n *normalizer) convertLeaf(raw RawLeaf, isNegated bool) Node {
	leaf := Leaf{
		Kind: raw.Kind, Kinds: raw.Kinds, Prefix: raw.Prefix, Attribute: raw.Attribute, Comparison: raw.Comparison,
		Position: raw.Position,
	}
	switch raw.Kind {
	case LeafMeaning, LeafWords:
		leaf.ConditionIndex = n.addCondition(raw, !isNegated)
	case LeafKindIn:
		n.checkKinds(raw)
	case LeafPathPrefix:
		n.addPrefix(raw)
	case LeafCompare:
		leaf.Operands = n.parseOperands(raw.Operands)
	case LeafSet:
		leaf.SetIndex = n.addSet(raw, !isNegated)
	case LeafFunction:
		leaf.CallIndex = n.addCall(raw.Call, !isNegated)
	}
	return Node{Operator: OperatorLeaf, Leaf: leaf, IsNegated: isNegated}
}

func (n *normalizer) addCondition(raw RawLeaf, isPositive bool) int {
	isMeaning := raw.Kind == LeafMeaning
	if strings.TrimSpace(raw.Text) == "" || len(raw.Text) > n.limits.MaxConditionBytes {
		name := FunctionWords
		if isMeaning {
			name = FunctionMeaning
		}
		n.addProblem(raw.Position, messageTextSize, map[string]string{
			"function": name, "count": strconv.Itoa(n.limits.MaxConditionBytes),
		})
		return 0
	}
	for i, c := range n.conditions {
		if c.IsMeaning == isMeaning && c.Text == raw.Text {
			n.conditions[i].IsPositive = c.IsPositive || isPositive
			return i
		}
	}
	if len(n.conditions) == n.limits.MaxConditions {
		n.addProblem(raw.Position, messageConditions, getCountParams(n.limits.MaxConditions))
		return 0
	}
	n.conditions = append(n.conditions, Condition{IsMeaning: isMeaning, Text: raw.Text, IsPositive: isPositive})
	return len(n.conditions) - 1
}

func (n *normalizer) checkKinds(raw RawLeaf) {
	for _, kind := range raw.Kinds {
		if !slices.Contains(n.kinds, kind) {
			n.addProblem(raw.Position, messageKind, map[string]string{"kinds": strings.Join(quoteAll(n.kinds), ", ")})
			return
		}
	}
}

func quoteAll(texts []string) []string {
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = strconv.Quote(text)
	}
	return out
}

func (n *normalizer) addPrefix(raw RawLeaf) {
	if slices.Contains(n.prefixes, raw.Prefix) {
		return
	}
	if len(n.prefixes) == n.limits.MaxPathPrefixes {
		n.addProblem(raw.Position, messagePathPrefixes, getCountParams(n.limits.MaxPathPrefixes))
		return
	}
	n.prefixes = append(n.prefixes, raw.Prefix)
}

func (n *normalizer) checkHasPositiveLeaf(root Node) {
	if len(n.problems) == 0 && !hasPositiveLeaf(root) {
		n.addProblem(StartPosition(), messageNoPositive, nil)
	}
}

func hasPositiveLeaf(node Node) bool {
	if node.Operator == OperatorLeaf {
		return !node.IsNegated
	}
	return slices.ContainsFunc(node.Children, hasPositiveLeaf)
}

func hasChunkLeaf(node Node) bool {
	if node.Operator == OperatorLeaf {
		return node.Leaf.IsChunkLevel()
	}
	return slices.ContainsFunc(node.Children, hasChunkLeaf)
}

func isDocumentOnly(node Node) bool {
	if node.Operator == OperatorLeaf {
		return !node.Leaf.IsChunkLevel()
	}
	for _, child := range node.Children {
		if !isDocumentOnly(child) {
			return false
		}
	}
	return true
}

func (n *normalizer) addCall(call Call, isPositive bool) int {
	for i, c := range n.calls {
		if c.isSame(call) {
			n.calls[i].IsPositive = c.IsPositive || isPositive
			return i
		}
	}
	call.IsPositive = isPositive
	n.calls = append(n.calls, call)
	return len(n.calls) - 1
}
