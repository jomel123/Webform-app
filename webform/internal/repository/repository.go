package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/jomel/webform/internal/domain"
)

// Store defines the data-access contract used by service and API layers.
type Store interface {
	WaitForDB(ctx context.Context, timeout time.Duration) error
	PoolStats() PoolStats

	GetAccountByID(ctx context.Context, id uuid.UUID) (*domain.Account, error)
	GetAccountByAPIKey(ctx context.Context, rawKey string) (*domain.Account, error)

	CreateForm(ctx context.Context, accountID uuid.UUID, name string, def domain.FormDefinition) (*domain.Form, error)
	GetForm(ctx context.Context, formID, accountID uuid.UUID) (*domain.Form, error)
	UpdateFormDraft(ctx context.Context, formID, accountID uuid.UUID, name string, def domain.FormDefinition) (*domain.Form, error)
	PublishForm(ctx context.Context, formID, accountID uuid.UUID) (*domain.FormVersion, error)
	GetPublishedForm(ctx context.Context, formID uuid.UUID) (*domain.FormVersion, uuid.UUID, error)
	GetFormVersion(ctx context.Context, versionID uuid.UUID) (*domain.FormVersion, error)
	ListFormVersions(ctx context.Context, formID, accountID uuid.UUID) ([]domain.FormVersion, error)

	CreateSubmission(ctx context.Context, sub domain.Submission) (*domain.Submission, error)
	ListSubmissions(ctx context.Context, filter domain.SubmissionFilter) (*domain.SubmissionPage, error)
	CountSubmissionsByVersion(ctx context.Context, versionID uuid.UUID) (int, error)

	CreateAuditLog(ctx context.Context, entry domain.AuditLog) error
	ListAuditLogs(ctx context.Context, accountID uuid.UUID, limit int) ([]domain.AuditLog, error)
}

// PoolStats exposes connection pool metrics for health checks.
type PoolStats struct {
	TotalConns int32
	IdleConns  int32
	Acquired   int32
}
