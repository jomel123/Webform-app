package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/jomel/webform/internal/domain"
	"github.com/jomel/webform/internal/ratelimit"
	"github.com/jomel/webform/internal/repository"
)

type SubmissionService struct {
	store   repository.Store
	limiter *ratelimit.Limiter
	audit   *AuditService
}

func NewSubmissionService(store repository.Store, limiter *ratelimit.Limiter, audit *AuditService) *SubmissionService {
	return &SubmissionService{store: store, limiter: limiter, audit: audit}
}

func (s *SubmissionService) Submit(ctx context.Context, formID uuid.UUID, data map[string]any, clientIP, userAgent, idempotencyKey string) (*domain.Submission, error) {
	if !s.limiter.Allow(formID.String()) {
		return nil, domain.ErrRateLimited
	}

	version, accountID, err := s.store.GetPublishedForm(ctx, formID)
	if err != nil {
		return nil, err
	}

	if errs := domain.ValidateSubmission(version.Definition, data); len(errs) > 0 {
		return nil, errs
	}

	sub := domain.Submission{
		AccountID:      accountID,
		FormID:         formID,
		FormVersionID:  version.ID,
		Data:           data,
		ClientIP:       clientIP,
		UserAgent:      userAgent,
		IdempotencyKey: idempotencyKey,
	}

	created, err := s.store.CreateSubmission(ctx, sub)
	if err != nil {
		return nil, err
	}

	s.audit.Record(ctx, domain.AuditLog{
		AccountID:  accountID,
		Action:     domain.AuditActionSubmit,
		Resource:   domain.AuditResourceSubmission,
		ResourceID: &created.ID,
		Metadata: map[string]any{
			"form_id":         formID.String(),
			"form_version_id": version.ID.String(),
		},
		IPAddress: clientIP,
	})
	return created, nil
}

func (s *SubmissionService) List(ctx context.Context, filter domain.SubmissionFilter) (*domain.SubmissionPage, error) {
	return s.store.ListSubmissions(ctx, filter)
}
