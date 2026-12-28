package searchquery

import (
	"slices"
	"strings"
)

// The messages of the problems of document functions that Normalize finds.
const (
	messageEmptyKey     = "searchQuery.keyEmpty"
	messageEmptyHeading = "searchQuery.headingEmpty"
	messageSets         = "searchQuery.tooManySets"
	messageInvalidDate  = "searchQuery.invalidDate"
)

func (n *normalizer) parseOperands(operands []Value) []Value {
	parsed := make([]Value, len(operands))
	for i, operand := range operands {
		parsed[i] = operand
		parsed[i].Position = Position{}
		if operand.Kind != ValueDate {
			continue
		}
		instant, err := ParseDate(operand.Text, n.zone)
		if err != nil {
			n.addProblem(operand.Position, messageInvalidDate, nil)
			continue
		}
		parsed[i] = Value{Kind: ValueTime, Time: instant}
	}
	return parsed
}

func (n *normalizer) addSet(raw RawLeaf, isPositive bool) int {
	if _, isLink := FindLinkFunction(raw.Function); isLink {
		return n.appendSet(raw, SetCondition{Function: raw.Function, Target: raw.Target, LinkType: raw.LinkType}, isPositive)
	}
	switch {
	case raw.Function == FunctionHasHeading && strings.TrimSpace(raw.Text) == "":
		n.addProblem(raw.Position, messageEmptyHeading, nil)
		return 0
	case raw.Function != FunctionHasHeading && strings.TrimSpace(raw.Key) == "":
		n.addProblem(raw.Position, messageEmptyKey, map[string]string{"function": raw.Function})
		return 0
	}
	set := SetCondition{Function: raw.Function, Key: raw.Key, Text: raw.Text, Comparison: raw.Comparison, Operands: n.parseOperands(raw.Operands)}
	return n.appendSet(raw, set, isPositive)
}

func (n *normalizer) appendSet(raw RawLeaf, set SetCondition, isPositive bool) int {
	if index := slices.IndexFunc(n.sets, func(s SetCondition) bool { return isSameSet(s, set) }); index >= 0 {
		n.sets[index].IsPositive = n.sets[index].IsPositive || isPositive
		return index
	}
	if len(n.sets) == n.limits.MaxConditions {
		n.addProblem(raw.Position, messageSets, getCountParams(n.limits.MaxConditions))
		return 0
	}
	set.IsPositive, set.Position = isPositive, raw.Position
	n.sets = append(n.sets, set)
	return len(n.sets) - 1
}

func isSameSet(a, b SetCondition) bool {
	return a.Function == b.Function && a.Key == b.Key && a.Text == b.Text && a.Comparison == b.Comparison &&
		a.Target == b.Target && a.LinkType == b.LinkType && slices.EqualFunc(a.Operands, b.Operands, isSameValue)
}
