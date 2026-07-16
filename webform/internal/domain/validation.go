package domain

import (
	"fmt"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ValidateSubmission validates submitted data against a form definition.
// Server-side validation is always re-derived from the definition — never trust the client.
func ValidateSubmission(def FormDefinition, data map[string]any) ValidationErrors {
	var errs ValidationErrors

	for _, field := range def.Fields {
		if !isFieldVisible(field, data) {
			continue
		}

		raw, exists := data[field.ID]
		if field.Required && (!exists || isEmpty(raw)) {
			errs = append(errs, ValidationError{
				Field:   field.ID,
				Message: fmt.Sprintf("%s is required", field.Label),
			})
			continue
		}

		if !exists || isEmpty(raw) {
			continue
		}

		if fieldErrs := validateFieldValue(field, raw); len(fieldErrs) > 0 {
			errs = append(errs, fieldErrs...)
		}
	}

	// Reject unknown fields to prevent schema pollution
	allowed := make(map[string]struct{}, len(def.Fields))
	for _, f := range def.Fields {
		allowed[f.ID] = struct{}{}
	}
	for key := range data {
		if _, ok := allowed[key]; !ok {
			errs = append(errs, ValidationError{
				Field:   key,
				Message: "unknown field",
			})
		}
	}

	return errs
}

func isFieldVisible(field FieldDefinition, data map[string]any) bool {
	if field.Visibility == nil {
		return true
	}
	cond := field.Visibility
	raw, ok := data[cond.FieldID]
	if !ok {
		return false
	}
	val := fmt.Sprintf("%v", raw)
	switch cond.Operator {
	case "equals", "":
		return val == cond.Value
	case "not_equals":
		return val != cond.Value
	default:
		return false
	}
}

func isEmpty(v any) bool {
	if v == nil {
		return true
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val) == ""
	case []any:
		return len(val) == 0
	case []string:
		return len(val) == 0
	default:
		return false
	}
}

func validateFieldValue(field FieldDefinition, raw any) ValidationErrors {
	var errs ValidationErrors

	switch field.Type {
	case FieldTypeText:
		s, ok := asString(raw)
		if !ok {
			return []ValidationError{{Field: field.ID, Message: "must be a string"}}
		}
		errs = append(errs, validateStringRules(field, s)...)

	case FieldTypeEmail:
		s, ok := asString(raw)
		if !ok {
			return []ValidationError{{Field: field.ID, Message: "must be a string"}}
		}
		if _, err := mail.ParseAddress(s); err != nil {
			errs = append(errs, ValidationError{Field: field.ID, Message: "invalid email address"})
		}
		errs = append(errs, validateStringRules(field, s)...)

	case FieldTypeNumber:
		n, ok := asFloat(raw)
		if !ok {
			return []ValidationError{{Field: field.ID, Message: "must be a number"}}
		}
		if field.Validation != nil {
			if field.Validation.Min != nil && n < *field.Validation.Min {
				errs = append(errs, ValidationError{Field: field.ID, Message: fmt.Sprintf("must be at least %v", *field.Validation.Min)})
			}
			if field.Validation.Max != nil && n > *field.Validation.Max {
				errs = append(errs, ValidationError{Field: field.ID, Message: fmt.Sprintf("must be at most %v", *field.Validation.Max)})
			}
		}

	case FieldTypeDate:
		s, ok := asString(raw)
		if !ok {
			return []ValidationError{{Field: field.ID, Message: "must be a date string"}}
		}
		if _, err := time.Parse("2006-01-02", s); err != nil {
			errs = append(errs, ValidationError{Field: field.ID, Message: "invalid date format (expected YYYY-MM-DD)"})
		}

	case FieldTypeSelect, FieldTypeRadio:
		s, ok := asString(raw)
		if !ok {
			return []ValidationError{{Field: field.ID, Message: "must be a string"}}
		}
		if !containsOption(field.Options, s) {
			errs = append(errs, ValidationError{Field: field.ID, Message: "invalid option"})
		}

	case FieldTypeMultiSelect, FieldTypeCheckbox:
		items, ok := asStringSlice(raw)
		if !ok {
			return []ValidationError{{Field: field.ID, Message: "must be an array of strings"}}
		}
		for _, item := range items {
			if !containsOption(field.Options, item) {
				errs = append(errs, ValidationError{Field: field.ID, Message: fmt.Sprintf("invalid option: %s", item)})
			}
		}
	}

	return errs
}

func validateStringRules(field FieldDefinition, s string) ValidationErrors {
	var errs ValidationErrors
	if field.Validation == nil {
		return errs
	}
	v := field.Validation
	if v.MinLength != nil && len(s) < *v.MinLength {
		errs = append(errs, ValidationError{Field: field.ID, Message: fmt.Sprintf("must be at least %d characters", *v.MinLength)})
	}
	if v.MaxLength != nil && len(s) > *v.MaxLength {
		errs = append(errs, ValidationError{Field: field.ID, Message: fmt.Sprintf("must be at most %d characters", *v.MaxLength)})
	}
	if v.Pattern != nil {
		re, err := regexp.Compile(*v.Pattern)
		if err == nil && !re.MatchString(s) {
			errs = append(errs, ValidationError{Field: field.ID, Message: "does not match required pattern"})
		}
	}
	return errs
}

func asString(v any) (string, bool) {
	switch val := v.(type) {
	case string:
		return val, true
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64), true
	case int:
		return strconv.Itoa(val), true
	default:
		return "", false
	}
}

func asFloat(v any) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case int:
		return float64(val), true
	case string:
		f, err := strconv.ParseFloat(val, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func asStringSlice(v any) ([]string, bool) {
	switch val := v.(type) {
	case []any:
		out := make([]string, len(val))
		for i, item := range val {
			s, ok := asString(item)
			if !ok {
				return nil, false
			}
			out[i] = s
		}
		return out, true
	case []string:
		return val, true
	default:
		return nil, false
	}
}

func containsOption(options []string, value string) bool {
	for _, o := range options {
		if o == value {
			return true
		}
	}
	return false
}

// SanitizeDefinition strips dangerous content from user-defined labels/help text.
func SanitizeDefinition(def FormDefinition) FormDefinition {
	out := FormDefinition{Fields: make([]FieldDefinition, len(def.Fields))}
	for i, f := range def.Fields {
		out.Fields[i] = f
		out.Fields[i].Label = sanitizeText(f.Label)
		out.Fields[i].HelpText = sanitizeText(f.HelpText)
	}
	return out
}

func sanitizeText(s string) string {
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	s = strings.ReplaceAll(s, "'", "&#39;")
	return s
}
