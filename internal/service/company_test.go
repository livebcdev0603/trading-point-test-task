package service

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/xm-companies/company-service/internal/domain"
	"github.com/xm-companies/company-service/internal/events"
)

type memStore struct {
	byID   map[uuid.UUID]*domain.Company
	byName map[string]uuid.UUID
}

func newMemStore() *memStore {
	return &memStore{
		byID:   make(map[uuid.UUID]*domain.Company),
		byName: make(map[string]uuid.UUID),
	}
}

func (m *memStore) Create(_ context.Context, c *domain.Company) error {
	if _, ok := m.byName[c.Name]; ok {
		return domain.ErrConflict
	}
	cp := *c
	m.byID[c.ID] = &cp
	m.byName[c.Name] = c.ID
	return nil
}

func (m *memStore) GetByID(_ context.Context, id uuid.UUID) (*domain.Company, error) {
	c, ok := m.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (m *memStore) Update(_ context.Context, c *domain.Company) error {
	existing, ok := m.byID[c.ID]
	if !ok {
		return domain.ErrNotFound
	}
	if existing.Name != c.Name {
		if _, conflict := m.byName[c.Name]; conflict {
			return domain.ErrConflict
		}
		delete(m.byName, existing.Name)
		m.byName[c.Name] = c.ID
	}
	cp := *c
	m.byID[c.ID] = &cp
	return nil
}

func (m *memStore) Delete(_ context.Context, id uuid.UUID) error {
	c, ok := m.byID[id]
	if !ok {
		return domain.ErrNotFound
	}
	delete(m.byName, c.Name)
	delete(m.byID, id)
	return nil
}

type recordingProducer struct {
	events []string
}

func (p *recordingProducer) Publish(_ context.Context, eventType string, _ *domain.Company) error {
	p.events = append(p.events, eventType)
	return nil
}

func (p *recordingProducer) Close() error { return nil }

func boolPtr(v bool) *bool { return &v }
func intPtr(v int) *int    { return &v }

func TestCreateAndGet(t *testing.T) {
	store := newMemStore()
	prod := &recordingProducer{}
	svc := NewCompanyService(store, prod, slog.New(slog.NewTextHandler(os.Stdout, nil)))

	created, err := svc.Create(context.Background(), domain.CreateCompanyInput{
		Name:              "Acme Corp",
		AmountOfEmployees: intPtr(42),
		Registered:        boolPtr(true),
		Type:              domain.TypeCorporations,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID == uuid.Nil {
		t.Fatal("expected id")
	}
	if len(prod.events) != 1 || prod.events[0] != events.EventCreated {
		t.Fatalf("unexpected events: %v", prod.events)
	}

	got, err := svc.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "Acme Corp" {
		t.Fatalf("name = %q", got.Name)
	}
}

func TestCreateValidation(t *testing.T) {
	svc := NewCompanyService(newMemStore(), events.NoopProducer{}, slog.Default())

	_, err := svc.Create(context.Background(), domain.CreateCompanyInput{
		Name:              "this-name-is-way-too-long",
		AmountOfEmployees: intPtr(1),
		Registered:        boolPtr(true),
		Type:              domain.TypeCorporations,
	})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestPatchAndDeleteEmitEvents(t *testing.T) {
	store := newMemStore()
	prod := &recordingProducer{}
	svc := NewCompanyService(store, prod, slog.Default())

	created, err := svc.Create(context.Background(), domain.CreateCompanyInput{
		Name:              "Beta",
		AmountOfEmployees: intPtr(10),
		Registered:        boolPtr(false),
		Type:              domain.TypeNonProfit,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	name := "Beta2"
	updated, err := svc.Patch(context.Background(), created.ID, domain.PatchCompanyInput{Name: &name})
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	if updated.Name != "Beta2" {
		t.Fatalf("name = %q", updated.Name)
	}

	if err := svc.Delete(context.Background(), created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if len(prod.events) != 3 {
		t.Fatalf("expected 3 events, got %v", prod.events)
	}
	if prod.events[1] != events.EventUpdated || prod.events[2] != events.EventDeleted {
		t.Fatalf("unexpected events: %v", prod.events)
	}
}

func TestUniqueName(t *testing.T) {
	svc := NewCompanyService(newMemStore(), events.NoopProducer{}, slog.Default())
	in := domain.CreateCompanyInput{
		Name:              "UniqueCo",
		AmountOfEmployees: intPtr(1),
		Registered:        boolPtr(true),
		Type:              domain.TypeCooperative,
	}
	if _, err := svc.Create(context.Background(), in); err != nil {
		t.Fatalf("create: %v", err)
	}
	_, err := svc.Create(context.Background(), in)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
}
