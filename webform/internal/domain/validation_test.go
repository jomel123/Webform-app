package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateSubmission_RequiredFields(t *testing.T) {
	def := FormDefinition{
		Fields: []FieldDefinition{
			{ID: "email", Type: FieldTypeEmail, Label: "Email", Required: true},
			{ID: "name", Type: FieldTypeText, Label: "Name", Required: false},
		},
	}

	errs := ValidateSubmission(def, map[string]any{})
	require.Len(t, errs, 1)
	assert.Equal(t, "email", errs[0].Field)

	errs = ValidateSubmission(def, map[string]any{"email": "user@example.com"})
	assert.Empty(t, errs)
}

func TestValidateSubmission_EmailAndNumberRules(t *testing.T) {
	min := 18.0
	max := 120.0
	def := FormDefinition{
		Fields: []FieldDefinition{
			{ID: "email", Type: FieldTypeEmail, Label: "Email", Required: true},
			{ID: "age", Type: FieldTypeNumber, Label: "Age", Validation: &ValidationRules{Min: &min, Max: &max}},
		},
	}

	errs := ValidateSubmission(def, map[string]any{"email": "not-an-email", "age": 200})
	require.Len(t, errs, 2)

	errs = ValidateSubmission(def, map[string]any{"email": "user@example.com", "age": 30})
	assert.Empty(t, errs)
}

func TestValidateSubmission_ConditionalVisibility(t *testing.T) {
	def := FormDefinition{
		Fields: []FieldDefinition{
			{ID: "subscribe", Type: FieldTypeRadio, Label: "Subscribe", Options: []string{"yes", "no"}, Required: true},
			{
				ID: "company", Type: FieldTypeText, Label: "Company", Required: true,
				Visibility: &VisibilityCondition{FieldID: "subscribe", Operator: "equals", Value: "yes"},
			},
		},
	}

	// Company not required when subscribe=no
	errs := ValidateSubmission(def, map[string]any{"subscribe": "no"})
	assert.Empty(t, errs)

	// Company required when subscribe=yes
	errs = ValidateSubmission(def, map[string]any{"subscribe": "yes"})
	require.Len(t, errs, 1)
	assert.Equal(t, "company", errs[0].Field)
}

func TestValidateSubmission_SelectOptions(t *testing.T) {
	def := FormDefinition{
		Fields: []FieldDefinition{
			{ID: "plan", Type: FieldTypeSelect, Label: "Plan", Options: []string{"free", "pro"}, Required: true},
		},
	}

	errs := ValidateSubmission(def, map[string]any{"plan": "enterprise"})
	require.Len(t, errs, 1)

	errs = ValidateSubmission(def, map[string]any{"plan": "pro"})
	assert.Empty(t, errs)
}

func TestValidateSubmission_RejectsUnknownFields(t *testing.T) {
	def := FormDefinition{
		Fields: []FieldDefinition{
			{ID: "email", Type: FieldTypeEmail, Label: "Email", Required: true},
		},
	}

	errs := ValidateSubmission(def, map[string]any{"email": "a@b.com", "injected": "x"})
	require.Len(t, errs, 1)
	assert.Equal(t, "injected", errs[0].Field)
}

func TestSanitizeDefinition_EscapesHTML(t *testing.T) {
	def := FormDefinition{
		Fields: []FieldDefinition{
			{ID: "x", Type: FieldTypeText, Label: "<script>alert(1)</script>", HelpText: "<img onerror=alert(1)>"},
		},
	}
	sanitized := SanitizeDefinition(def)
	assert.NotContains(t, sanitized.Fields[0].Label, "<script>")
	assert.Contains(t, sanitized.Fields[0].Label, "&lt;")
}
