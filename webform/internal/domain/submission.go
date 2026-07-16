package domain

import (
	"time"

	"github.com/google/uuid"
)

type Submission struct {
	ID             uuid.UUID      `json:"id"`
	AccountID      uuid.UUID      `json:"account_id"`
	FormID         uuid.UUID      `json:"form_id"`
	FormVersionID  uuid.UUID      `json:"form_version_id"`
	Data           map[string]any `json:"data"`
	ClientIP       string         `json:"client_ip,omitempty"`
	UserAgent      string         `json:"user_agent,omitempty"`
	IdempotencyKey string         `json:"idempotency_key,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
}

type SubmissionFilter struct {
	FormID    uuid.UUID
	AccountID uuid.UUID
	Page      int
	PageSize  int
	Field     string
	Value     string
}

type SubmissionPage struct {
	Submissions []Submission `json:"submissions"`
	Total       int          `json:"total"`
	Page        int          `json:"page"`
	PageSize    int          `json:"page_size"`
}
