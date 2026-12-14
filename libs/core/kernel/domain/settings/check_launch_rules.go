package settings

import "fmt"

// checkLaunchRules checks the shape of a list of launch rules: each an object with an id no other
// rule has, and, where given, a description, enabled as true or false, the conditions under when as
// a list of objects and the variables under set as an object of strings. Which conditions there are
// is the application's to know.
func checkLaunchRules(value any) error {
	rules, isList := value.([]any)
	if !isList {
		return fmt.Errorf("%w: expected a list of rules", ErrWrongType)
	}
	seen := make(map[string]bool, len(rules))
	for _, one := range rules {
		rule, isObject := one.(map[string]any)
		if !isObject {
			return fmt.Errorf("%w: a rule expects an object", ErrWrongType)
		}
		id, isText := rule["id"].(string)
		switch {
		case !isText || id == "":
			return fmt.Errorf("%w: a rule expects an id", ErrWrongType)
		case seen[id]:
			return fmt.Errorf("%w: rule %q is listed twice", ErrInvalidListItem, id)
		}
		seen[id] = true
		if err := checkLaunchRuleFields(id, rule); err != nil {
			return err
		}
	}
	return nil
}

func checkLaunchRuleFields(id string, rule map[string]any) error {
	if description, has := rule["description"]; has {
		if _, isText := description.(string); !isText {
			return fmt.Errorf("%w: the description of rule %q expects a string", ErrWrongType, id)
		}
	}
	if enabled, has := rule["enabled"]; has {
		if _, isBool := enabled.(bool); !isBool {
			return fmt.Errorf("%w: enabled of rule %q expects true or false", ErrWrongType, id)
		}
	}
	if err := checkLaunchRuleWhen(id, rule["when"]); err != nil {
		return err
	}
	return checkLaunchRuleSet(id, rule["set"])
}

func checkLaunchRuleWhen(id string, when any) error {
	if when == nil {
		return nil
	}
	conditions, isList := when.([]any)
	if !isList {
		return fmt.Errorf("%w: when of rule %q expects a list of conditions", ErrWrongType, id)
	}
	for _, condition := range conditions {
		if _, isObject := condition.(map[string]any); !isObject {
			return fmt.Errorf("%w: a condition of rule %q expects an object", ErrWrongType, id)
		}
	}
	return nil
}

func checkLaunchRuleSet(id string, set any) error {
	if set == nil {
		return nil
	}
	variables, isObject := set.(map[string]any)
	if !isObject {
		return fmt.Errorf("%w: set of rule %q expects an object of variables", ErrWrongType, id)
	}
	for name, variable := range variables {
		if _, isText := variable.(string); !isText {
			return fmt.Errorf("%w: variable %s of rule %q expects a string", ErrWrongType, name, id)
		}
	}
	return nil
}
