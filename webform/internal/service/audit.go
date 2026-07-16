package service

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/jomel/webform/internal/domain"
	"github.com/jomel/webform/internal/repository"
)

type AuditService struct {
	store repository.Store
	log   *slog.Logger
}

func NewAuditService(store repository.Store, log *slog.Logger) *AuditService {
	return &AuditService{store: store, log: log}
}

func (s *AuditService) Record(ctx context.Context, entry domain.AuditLog) {
	if err := s.store.CreateAuditLog(ctx, entry); err != nil {
		s.log.Warn("failed to write audit log",
			"action", entry.Action,
			"resource", entry.Resource,
			"error", err,
		)
	}
}

func (s *AuditService) List(ctx context.Context, accountID uuid.UUID, limit int) ([]domain.AuditLog, error) {
	return s.store.ListAuditLogs(ctx, accountID, limit)
}
