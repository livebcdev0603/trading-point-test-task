package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/xm-companies/company-service/internal/domain"
	"github.com/xm-companies/company-service/internal/events"
)

type CompanyStore interface {
	Create(ctx context.Context, c *domain.Company) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Company, error)
	Update(ctx context.Context, c *domain.Company) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type CompanyService struct {
	store    CompanyStore
	producer events.Producer
	logger   *slog.Logger
}

func NewCompanyService(store CompanyStore, producer events.Producer, logger *slog.Logger) *CompanyService {
	return &CompanyService{store: store, producer: producer, logger: logger}
}

func (s *CompanyService) Create(ctx context.Context, in domain.CreateCompanyInput) (*domain.Company, error) {
	if err := validateCreate(in); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	company := &domain.Company{
		ID:                uuid.New(),
		Name:              strings.TrimSpace(in.Name),
		Description:       normalizeDescription(in.Description),
		AmountOfEmployees: *in.AmountOfEmployees,
		Registered:        *in.Registered,
		Type:              in.Type,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if err := s.store.Create(ctx, company); err != nil {
		return nil, err
	}

	if err := s.producer.Publish(ctx, events.EventCreated, company); err != nil {
		s.logger.Error("failed to publish create event", "error", err, "company_id", company.ID)
	}

	return company, nil
}

func (s *CompanyService) Get(ctx context.Context, id uuid.UUID) (*domain.Company, error) {
	return s.store.GetByID(ctx, id)
}

func (s *CompanyService) Patch(ctx context.Context, id uuid.UUID, in domain.PatchCompanyInput) (*domain.Company, error) {
	if err := validatePatch(in); err != nil {
		return nil, err
	}

	company, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if in.Name != nil {
		company.Name = strings.TrimSpace(*in.Name)
	}
	if in.Description != nil {
		company.Description = normalizeDescription(in.Description)
	}
	if in.AmountOfEmployees != nil {
		company.AmountOfEmployees = *in.AmountOfEmployees
	}
	if in.Registered != nil {
		company.Registered = *in.Registered
	}
	if in.Type != nil {
		company.Type = *in.Type
	}
	company.UpdatedAt = time.Now().UTC()

	if err := s.store.Update(ctx, company); err != nil {
		return nil, err
	}

	if err := s.producer.Publish(ctx, events.EventUpdated, company); err != nil {
		s.logger.Error("failed to publish update event", "error", err, "company_id", company.ID)
	}

	return company, nil
}

func (s *CompanyService) Delete(ctx context.Context, id uuid.UUID) error {
	company, err := s.store.GetByID(ctx, id)
	if err != nil {
		return err
	}

	if err := s.store.Delete(ctx, id); err != nil {
		return err
	}

	if err := s.producer.Publish(ctx, events.EventDeleted, company); err != nil {
		s.logger.Error("failed to publish delete event", "error", err, "company_id", id)
	}

	return nil
}

func validateCreate(in domain.CreateCompanyInput) error {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return fmt.Errorf("%w: name is required", domain.ErrValidation)
	}
	if utf8.RuneCountInString(name) > 15 {
		return fmt.Errorf("%w: name must be at most 15 characters", domain.ErrValidation)
	}
	if in.Description != nil && utf8.RuneCountInString(*in.Description) > 3000 {
		return fmt.Errorf("%w: description must be at most 3000 characters", domain.ErrValidation)
	}
	if in.AmountOfEmployees == nil {
		return fmt.Errorf("%w: amount_of_employees is required", domain.ErrValidation)
	}
	if *in.AmountOfEmployees < 0 {
		return fmt.Errorf("%w: amount_of_employees must be >= 0", domain.ErrValidation)
	}
	if in.Registered == nil {
		return fmt.Errorf("%w: registered is required", domain.ErrValidation)
	}
	if !in.Type.Valid() {
		return fmt.Errorf("%w: type must be one of Corporations, NonProfit, Cooperative, Sole Proprietorship", domain.ErrValidation)
	}
	return nil
}

func validatePatch(in domain.PatchCompanyInput) error {
	if in.Name == nil && in.Description == nil && in.AmountOfEmployees == nil && in.Registered == nil && in.Type == nil {
		return fmt.Errorf("%w: at least one field is required", domain.ErrValidation)
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return fmt.Errorf("%w: name cannot be empty", domain.ErrValidation)
		}
		if utf8.RuneCountInString(name) > 15 {
			return fmt.Errorf("%w: name must be at most 15 characters", domain.ErrValidation)
		}
	}
	if in.Description != nil && utf8.RuneCountInString(*in.Description) > 3000 {
		return fmt.Errorf("%w: description must be at most 3000 characters", domain.ErrValidation)
	}
	if in.AmountOfEmployees != nil && *in.AmountOfEmployees < 0 {
		return fmt.Errorf("%w: amount_of_employees must be >= 0", domain.ErrValidation)
	}
	if in.Type != nil && !in.Type.Valid() {
		return fmt.Errorf("%w: type must be one of Corporations, NonProfit, Cooperative, Sole Proprietorship", domain.ErrValidation)
	}
	return nil
}

func normalizeDescription(desc *string) *string {
	if desc == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*desc)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
