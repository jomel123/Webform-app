package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/jomel/webform/internal/domain"
	"github.com/jomel/webform/internal/repository"
)

type FormService struct {
	store repository.Store
	audit *AuditService
}

func NewFormService(store repository.Store, audit *AuditService) *FormService {
	return &FormService{store: store, audit: audit}
}

func (s *FormService) Create(ctx context.Context, accountID uuid.UUID, name string, def domain.FormDefinition, clientIP string) (*domain.Form, error) {
	def = domain.SanitizeDefinition(def)
	form, err := s.store.CreateForm(ctx, accountID, name, def)
	if err != nil {
		return nil, err
	}

	actorID := accountID
	s.audit.Record(ctx, domain.AuditLog{
		AccountID:  accountID,
		ActorID:    &actorID,
		Action:     domain.AuditActionCreate,
		Resource:   domain.AuditResourceForm,
		ResourceID: &form.ID,
		Metadata:   map[string]any{"name": name},
		IPAddress:  clientIP,
	})
	return form, nil
}

func (s *FormService) Get(ctx context.Context, formID, accountID uuid.UUID) (*domain.Form, error) {
	return s.store.GetForm(ctx, formID, accountID)
}

func (s *FormService) UpdateDraft(ctx context.Context, formID, accountID uuid.UUID, name string, def domain.FormDefinition, clientIP string) (*domain.Form, error) {
	def = domain.SanitizeDefinition(def)
	form, err := s.store.UpdateFormDraft(ctx, formID, accountID, name, def)
	if err != nil {
		return nil, err
	}

	actorID := accountID
	s.audit.Record(ctx, domain.AuditLog{
		AccountID:  accountID,
		ActorID:    &actorID,
		Action:     domain.AuditActionUpdate,
		Resource:   domain.AuditResourceForm,
		ResourceID: &form.ID,
		Metadata:   map[string]any{"name": name},
		IPAddress:  clientIP,
	})
	return form, nil
}

func (s *FormService) Publish(ctx context.Context, formID, accountID uuid.UUID, clientIP string) (*domain.FormVersion, error) {
	version, err := s.store.PublishForm(ctx, formID, accountID)
	if err != nil {
		return nil, err
	}

	actorID := accountID
	s.audit.Record(ctx, domain.AuditLog{
		AccountID:  accountID,
		ActorID:    &actorID,
		Action:     domain.AuditActionPublish,
		Resource:   domain.AuditResourceForm,
		ResourceID: &formID,
		Metadata: map[string]any{
			"version_id":     version.ID.String(),
			"version_number": version.VersionNumber,
		},
		IPAddress: clientIP,
	})
	return version, nil
}

func (s *FormService) GetPublished(ctx context.Context, formID uuid.UUID) (*domain.FormVersion, error) {
	version, _, err := s.store.GetPublishedForm(ctx, formID)
	return version, err
}

func (s *FormService) ListVersions(ctx context.Context, formID, accountID uuid.UUID) ([]domain.FormVersion, error) {
	return s.store.ListFormVersions(ctx, formID, accountID)
}
