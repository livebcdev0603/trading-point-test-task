package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xm-companies/company-service/internal/domain"
)

type CompanyRepository struct {
	pool *pgxpool.Pool
}

func NewCompanyRepository(pool *pgxpool.Pool) *CompanyRepository {
	return &CompanyRepository{pool: pool}
}

func NewPool(ctx context.Context, dsn string, maxOpen, maxIdle int, maxLifetime time.Duration) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	cfg.MaxConns = int32(maxOpen)
	cfg.MinConns = int32(maxIdle)
	cfg.MaxConnLifetime = maxLifetime

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return pool, nil
}

func (r *CompanyRepository) Create(ctx context.Context, c *domain.Company) error {
	const q = `
		INSERT INTO companies (id, name, description, amount_of_employees, registered, type, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.pool.Exec(ctx, q,
		c.ID, c.Name, c.Description, c.AmountOfEmployees, c.Registered, c.Type, c.CreatedAt, c.UpdatedAt,
	)
	if err != nil {
		return mapError(err)
	}
	return nil
}

func (r *CompanyRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Company, error) {
	const q = `
		SELECT id, name, description, amount_of_employees, registered, type, created_at, updated_at
		FROM companies WHERE id = $1
	`
	var c domain.Company
	var desc sql.NullString
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&c.ID, &c.Name, &desc, &c.AmountOfEmployees, &c.Registered, &c.Type, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get company: %w", err)
	}
	if desc.Valid {
		c.Description = &desc.String
	}
	c.CreatedAt = c.CreatedAt.UTC()
	c.UpdatedAt = c.UpdatedAt.UTC()
	return &c, nil
}

func (r *CompanyRepository) Update(ctx context.Context, c *domain.Company) error {
	const q = `
		UPDATE companies
		SET name = $2, description = $3, amount_of_employees = $4, registered = $5, type = $6, updated_at = $7
		WHERE id = $1
	`
	tag, err := r.pool.Exec(ctx, q,
		c.ID, c.Name, c.Description, c.AmountOfEmployees, c.Registered, c.Type, c.UpdatedAt,
	)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CompanyRepository) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM companies WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete company: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func mapError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrConflict
	}
	if strings.Contains(err.Error(), "duplicate key") {
		return domain.ErrConflict
	}
	return fmt.Errorf("db error: %w", err)
}
