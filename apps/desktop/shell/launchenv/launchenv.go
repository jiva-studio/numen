// Package launchenv adjusts the environment of the application to the system it runs on, at its
// start, from declared rules: each rule names conditions that must all hold and the environment
// variables it then sets. The built-in rules are rules.json; the person adds, replaces and turns
// off rules under launch.rules in numen.json.
package launchenv

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
)

//go:embed rules.json
var builtinRules []byte

var (
	errNoID          = errors.New("a rule has no id")
	errNoKind        = errors.New("a condition names no kind")
	errManyKinds     = errors.New("a condition names more than one kind")
	errInvalidName   = errors.New("not a name of an environment variable")
	errFileNoEquals  = errors.New("a file condition has no equals")
	errEqualsNoFile  = errors.New("equals belongs to a file condition")
	errInvalidDriver = errors.New("not a name of a kernel driver")
	errDuplicateRule = errors.New("a rule is listed twice")
)

var driverName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Rule sets the variables under Set when every condition under When holds.
type Rule struct {
	ID          string            `json:"id"`
	Description string            `json:"description,omitempty"`
	Enabled     *bool             `json:"enabled,omitempty"`
	When        []Condition       `json:"when,omitempty"`
	Set         map[string]string `json:"set,omitempty"`
}

// IsEnabled reports whether the rule is in force; a rule is unless it says otherwise.
func (r Rule) IsEnabled() bool { return r.Enabled == nil || *r.Enabled }

// Condition is one fact about the system. It names exactly one kind; Equals goes with File.
type Condition struct {
	OS             string  `json:"os,omitempty"`
	Env            string  `json:"env,omitempty"`
	File           string  `json:"file,omitempty"`
	Equals         *string `json:"equals,omitempty"`
	UserNamespaces *bool   `json:"userNamespaces,omitempty"`
	GPUDriver      string  `json:"gpuDriver,omitempty"`
}

// RuleResult is a rule whose conditions held: the variables it set, and the ones it left because the
// environment already had them.
type RuleResult struct {
	ID   string
	Set  []string
	Kept []string
}

// ReadBuiltinRules returns the rules the application carries.
func ReadBuiltinRules() ([]Rule, error) {
	return ParseRules(builtinRules)
}

// ParseRules reads a JSON list of rules and checks each.
func ParseRules(data []byte) ([]Rule, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var rules []Rule
	if err := decoder.Decode(&rules); err != nil {
		return nil, fmt.Errorf("read launch rules: %w", err)
	}
	seen := make(map[string]bool, len(rules))
	for _, rule := range rules {
		if err := checkRule(rule); err != nil {
			return nil, err
		}
		if seen[rule.ID] {
			return nil, fmt.Errorf("%w: %s", errDuplicateRule, rule.ID)
		}
		seen[rule.ID] = true
	}
	return rules, nil
}

func checkRule(rule Rule) error {
	if strings.TrimSpace(rule.ID) == "" {
		return errNoID
	}
	for _, condition := range rule.When {
		if err := checkCondition(condition); err != nil {
			return fmt.Errorf("rule %s: %w", rule.ID, err)
		}
	}
	for name := range rule.Set {
		if name == "" || strings.ContainsAny(name, "=\x00") {
			return fmt.Errorf("rule %s: %w: %q", rule.ID, errInvalidName, name)
		}
	}
	return nil
}

func checkCondition(condition Condition) error {
	var named []string
	for _, kind := range listConditionKinds() {
		if kind.isNamed(condition) {
			named = append(named, kind.name)
		}
	}
	switch {
	case len(named) == 0 && condition.Equals != nil:
		return errEqualsNoFile
	case len(named) == 0:
		return errNoKind
	case len(named) > 1:
		return fmt.Errorf("%w: %s", errManyKinds, strings.Join(named, ", "))
	case condition.File != "" && condition.Equals == nil:
		return errFileNoEquals
	case condition.File == "" && condition.Equals != nil:
		return errEqualsNoFile
	}
	return checkDriverName(condition.GPUDriver)
}

func checkDriverName(name string) error {
	if name != "" && !driverName.MatchString(name) {
		return fmt.Errorf("%w: %q", errInvalidDriver, name)
	}
	return nil
}

// MergeRules puts the person's rules over the built-in ones: a rule with the id of a built-in rule
// replaces it in its place, and any other is added after them.
func MergeRules(builtin, own []Rule) []Rule {
	merged := slices.Clone(builtin)
	for _, rule := range own {
		at := slices.IndexFunc(merged, func(one Rule) bool { return one.ID == rule.ID })
		if at < 0 {
			merged = append(merged, rule)
			continue
		}
		merged[at] = rule
	}
	return merged
}

// ApplyRules sets, in the order of the rules, the variables of every enabled rule whose conditions
// all hold. A variable the environment already has is left as it is.
func ApplyRules(rules []Rule, machine Machine) ([]RuleResult, error) {
	var applied []RuleResult
	for _, rule := range rules {
		if !rule.IsEnabled() || !areAllMet(rule.When, machine) {
			continue
		}
		one, err := setVariables(rule)
		if err != nil {
			return applied, err
		}
		applied = append(applied, one)
	}
	return applied, nil
}

func areAllMet(conditions []Condition, machine Machine) bool {
	for _, condition := range conditions {
		if !isMet(condition, machine) {
			return false
		}
	}
	return true
}

func isMet(condition Condition, machine Machine) bool {
	for _, kind := range listConditionKinds() {
		if kind.isNamed(condition) {
			return kind.isMet(condition, machine)
		}
	}
	return false
}

func setVariables(rule Rule) (RuleResult, error) {
	one := RuleResult{ID: rule.ID}
	for _, name := range slices.Sorted(maps.Keys(rule.Set)) {
		if _, has := os.LookupEnv(name); has {
			one.Kept = append(one.Kept, name)
			continue
		}
		if err := os.Setenv(name, rule.Set[name]); err != nil {
			return one, fmt.Errorf("rule %s: set %s: %w", rule.ID, name, err)
		}
		one.Set = append(one.Set, name)
	}
	return one, nil
}
