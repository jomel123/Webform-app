package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type FormStatus string

const (
	FormStatusDraft     FormStatus = "draft"
	FormStatusPublished FormStatus = "published"
	FormStatusArchived  FormStatus = "archived"
)

type FieldType string

const (
	FieldTypeText        FieldType = "text"
	FieldTypeEmail       FieldType = "email"
	FieldTypeNumber      FieldType = "number"
	FieldTypeSelect      FieldType = "select"
	FieldTypeMultiSelect FieldType = "multi_select"
	FieldTypeRadio       FieldType = "radio"
	FieldTypeCheckbox    FieldType = "checkbox"
	FieldTypeDate        FieldType = "date"
)

type VisibilityCondition struct {
	FieldID  string `json:"field_id"`
	Operator string `json:"operator"` // equals, not_equals
	Value    string `json:"value"`
}

type ValidationRules struct {
	MinLength *int     `json:"min_length,omitempty"`
	MaxLength *int     `json:"max_length,omitempty"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	Pattern   *string  `json:"pattern,omitempty"`
}

type FieldDefinition struct {
	ID         string               `json:"id"`
	Type       FieldType            `json:"type"`
	Label      string               `json:"label"`
	Required   bool                 `json:"required"`
	HelpText   string               `json:"help_text,omitempty"`
	Options    []string             `json:"options,omitempty"`
	Validation *ValidationRules     `json:"validation,omitempty"`
	Visibility *VisibilityCondition `json:"visibility,omitempty"`
}

type FormDefinition struct {
	Fields []FieldDefinition `json:"fields"`
}

func (d FormDefinition) MarshalJSON() ([]byte, error) {
	if d.Fields == nil {
		d.Fields = []FieldDefinition{}
	}
	type alias FormDefinition
	return json.Marshal(alias(d))
}

type Form struct {
	ID                 uuid.UUID      `json:"id"`
	AccountID          uuid.UUID      `json:"account_id"`
	Name               string         `json:"name"`
	Status             FormStatus     `json:"status"`
	DraftDefinition    FormDefinition `json:"draft_definition"`
	PublishedVersionID *uuid.UUID     `json:"published_version_id,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
}

type FormVersion struct {
	ID            uuid.UUID      `json:"id"`
	FormID        uuid.UUID      `json:"form_id"`
	VersionNumber int            `json:"version_number"`
	Definition    FormDefinition `json:"definition"`
	PublishedAt   time.Time      `json:"published_at"`
}

