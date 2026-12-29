package connection

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const (
	messageNameTooLong    = "connection.nameTooLong"
	messageNotAnOption    = "connection.notAnOption"
	messageNumberTooSmall = "connection.numberTooSmall"
	messageNumberTooLarge = "connection.numberTooLarge"
	messageNumberOffStep  = "connection.numberOffStep"

	paramField = "field"
)

func formatNumber(number float64) string { return strconv.FormatFloat(number, 'f', -1, 64) }

func newInvalidFieldError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidField, fmt.Sprintf(format, args...))
}

// GetAddress prefers the fixed value when declared, falling back to the string value in fields.
func GetAddress(declared manifest.ConnectionType, fields map[string]any) string {
	for _, field := range declared.Fields {
		if !field.IsAddress {
			continue
		}
		if field.FixedValue != nil {
			return *field.FixedValue
		}
		address, isText := fields[field.Key].(string)
		if !isText {
			return ""
		}
		return address
	}
	return ""
}

func GetSecretKeys(declared manifest.ConnectionType) []string {
	var keys []string
	for _, field := range declared.Fields {
		if field.Type == manifest.ConnectionFieldSecret {
			keys = append(keys, field.Key)
		}
	}
	return keys
}

// NormalizeFields validates and normalizes requested non-secret fields against the declared type.
func NormalizeFields(declared manifest.ConnectionType, requested map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for key, value := range requested {
		field, isDeclared := declared.GetField(key)
		switch {
		case !isDeclared:
			return nil, newInvalidFieldError("the type has no field %q", key)
		case field.Type == manifest.ConnectionFieldSecret:
			return nil, newInvalidFieldError("%q is a secret and is sent as a secret", key)
		case field.FixedValue != nil:
			return nil, newInvalidFieldError("%q has a fixed value", key)
		}
		cleaned, isSet, err := normalizeValue(field, value)
		if err != nil {
			return nil, err
		}
		if isSet {
			out[key] = cleaned
		}
	}
	return out, nil
}

func normalizeValue(field manifest.ConnectionField, value any) (cleaned any, isSet bool, err error) {
	if value == nil {
		return nil, false, nil
	}
	switch field.Type {
	case manifest.ConnectionFieldString, manifest.ConnectionFieldFile:
		text, isText := value.(string)
		if !isText {
			return nil, false, newInvalidFieldError("%q is a text", field.Key)
		}
		return text, text != "", nil
	case manifest.ConnectionFieldBoolean:
		flag, isBool := value.(bool)
		if !isBool {
			return nil, false, newInvalidFieldError("%q is true or false", field.Key)
		}
		return flag, true, nil
	case manifest.ConnectionFieldEnum:
		text, isText := value.(string)
		if !isText {
			return nil, false, newInvalidFieldError("%q is one of its options", field.Key)
		}
		if text == "" {
			return nil, false, nil
		}
		if _, found := field.Options.Find(text); !found {
			return nil, false, &InvalidFieldError{Message: messageNotAnOption, Params: map[string]string{paramField: field.Key}}
		}
		return text, true, nil
	case manifest.ConnectionFieldNumber:
		number, err := normalizeNumber(field, value)
		return number, err == nil, err
	}
	return nil, false, newInvalidFieldError("%q has the type %q, which a connection does not support", field.Key, field.Type)
}

// ReadFloat converts a numeric field value to float64.
func ReadFloat(value any) (float64, bool) {
	switch item := value.(type) {
	case float64:
		return item, true
	case float32:
		return float64(item), true
	case int:
		return float64(item), true
	case int32:
		return float64(item), true
	case int64:
		return float64(item), true
	}
	return 0, false
}

func normalizeNumber(field manifest.ConnectionField, value any) (float64, error) {
	number, isNumber := ReadFloat(value)
	if !isNumber {
		return 0, newInvalidFieldError("%q is a number", field.Key)
	}
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, newInvalidFieldError("%q is a finite number", field.Key)
	}
	if field.Min != nil && number < *field.Min {
		return 0, &InvalidFieldError{Message: messageNumberTooSmall, Params: map[string]string{
			paramField: field.Key, "min": formatNumber(*field.Min),
		}}
	}
	if field.Max != nil && number > *field.Max {
		return 0, &InvalidFieldError{Message: messageNumberTooLarge, Params: map[string]string{
			paramField: field.Key, "max": formatNumber(*field.Max),
		}}
	}
	if field.Step != nil && *field.Step > 0 {
		base := 0.0
		if field.Min != nil {
			base = *field.Min
		}
		steps := (number - base) / *field.Step
		if math.Abs(steps-math.Round(steps)) > 1e-9 {
			return 0, &InvalidFieldError{Message: messageNumberOffStep, Params: map[string]string{
				paramField: field.Key, "step": formatNumber(*field.Step), "start": formatNumber(base),
			}}
		}
	}
	return number, nil
}

func CheckSecretKeys(declared manifest.ConnectionType, requested map[string]string) error {
	keys := GetSecretKeys(declared)
	for key := range requested {
		if !slices.Contains(keys, key) {
			return newInvalidFieldError("the type has no secret field %q", key)
		}
	}
	return nil
}

// NormalizeName trims surrounding whitespace and enforces MaxNameLength when non-empty.
func NormalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name != "" && !IsValidName(name) {
		return "", &InvalidFieldError{Message: messageNameTooLong, Params: map[string]string{"max": strconv.Itoa(MaxNameLength)}}
	}
	return name, nil
}

// CheckRequiredFields verifies that every non-fixed required field and secret has a value.
func CheckRequiredFields(declared Type, fields map[string]any, secrets map[string]string) error {
	for _, field := range declared.Declaration.Fields {
		if !field.IsRequired || field.FixedValue != nil {
			continue
		}
		if field.Type == manifest.ConnectionFieldSecret {
			if secrets[field.Key] == "" {
				return newInvalidFieldError("%s is required", declared.describeField(field))
			}
			continue
		}
		if _, isSet := fields[field.Key]; !isSet {
			return newInvalidFieldError("%s is required", declared.describeField(field))
		}
	}
	return nil
}

func (t Type) describeField(field manifest.ConnectionField) string {
	if field.Title != "" {
		return fmt.Sprintf("%q", t.EnglishTexts.GetText(field.Title))
	}
	return fmt.Sprintf("%q", field.Key)
}
