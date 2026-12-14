// Package admin implements the moderation queue for JobHub-native vacancies and companies.
package admin

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("admin target not found")

type Job struct {
	ID                string    `json:"id"`
	Title             string    `json:"title"`
	CompanyID         string    `json:"company_id"`
	CompanyName       string    `json:"company_name"`
	CompanyStatus     string    `json:"company_status"`
	PublicationStatus string    `json:"publication_status"`
	ModerationStatus  string    `json:"moderation_status"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type Company struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	IsVerified bool   `json:"is_verified"`
	JobCount   int    `json:"job_count"`
}

type AuditEvent struct {
	ID            string    `json:"id"`
	AdminName     string    `json:"admin_name"`
	Action        string    `json:"action"`
	TargetType    string    `json:"target_type"`
	TargetID      string    `json:"target_id"`
	TargetLabel   string    `json:"target_label"`
	PreviousValue string    `json:"previous_value"`
	NewValue      string    `json:"new_value"`
	Reason        string    `json:"reason"`
	CreatedAt     time.Time `json:"created_at"`
}

type PostgresStore struct{ pool *pgxpool.Pool }

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

// ListModerationJobs returns JobHub-native vacancies; an empty status means all of them.
func (s *PostgresStore) ListModerationJobs(ctx context.Context, status string) ([]Job, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT j.id::text, j.title, c.id::text, c.name, c.status, j.publication_status, j.moderation_status, j.updated_at
		FROM jobhub.jobs j JOIN jobhub.companies c ON c.id = j.company_id
		WHERE j.source = 'jobhub' AND j.deleted_at IS NULL AND ($1 = '' OR j.moderation_status = $1)
		ORDER BY (j.moderation_status = 'pending') DESC, j.updated_at DESC
		LIMIT 200`, status)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Job, error) {
		var job Job
		err := row.Scan(&job.ID, &job.Title, &job.CompanyID, &job.CompanyName, &job.CompanyStatus, &job.PublicationStatus, &job.ModerationStatus, &job.UpdatedAt)
		return job, err
	})
}

func (s *PostgresStore) ListModerationCompanies(ctx context.Context) ([]Company, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id::text, c.name, c.status, c.is_verified,
			(SELECT count(*) FROM jobhub.jobs j WHERE j.company_id = c.id AND j.deleted_at IS NULL)::int
		FROM jobhub.companies c
		WHERE EXISTS (SELECT 1 FROM jobhub.company_memberships m WHERE m.company_id = c.id)
		ORDER BY (c.status <> 'active') DESC, c.name
		LIMIT 500`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Company, error) {
		var company Company
		err := row.Scan(&company.ID, &company.Name, &company.Status, &company.IsVerified, &company.JobCount)
		return company, err
	})
}

func (s *PostgresStore) SetJobModeration(ctx context.Context, adminID, jobID, status, reason string) error {
	return s.change(ctx, adminID, "job_moderation", "job", jobID, status, reason,
		`SELECT moderation_status FROM jobhub.jobs WHERE id = $1 AND source = 'jobhub' AND deleted_at IS NULL FOR UPDATE`,
		`UPDATE jobhub.jobs SET moderation_status = $2, updated_at = now() WHERE id = $1`)
}

func (s *PostgresStore) SetCompanyStatus(ctx context.Context, adminID, companyID, status, reason string) error {
	return s.change(ctx, adminID, "company_status", "company", companyID, status, reason,
		`SELECT status FROM jobhub.companies WHERE id = $1 FOR UPDATE`,
		`UPDATE jobhub.companies SET status = $2, updated_at = now() WHERE id = $1`)
}

// change updates one target and records the audit event in the same transaction.
func (s *PostgresStore) change(ctx context.Context, adminID, action, targetType, targetID, value, reason, selectSQL, updateSQL string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var previous string
	if err := tx.QueryRow(ctx, selectSQL, targetID).Scan(&previous); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, updateSQL, targetID, value); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO jobhub.admin_audit_events (admin_user_id, action, target_type, target_id, previous_value, new_value, reason)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))`, adminID, action, targetType, targetID, previous, value, reason); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) ListAuditEvents(ctx context.Context) ([]AuditEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id::text, u.full_name, e.action, e.target_type, e.target_id::text,
			COALESCE(j.title, c.name, ''), COALESCE(e.previous_value, ''), COALESCE(e.new_value, ''), COALESCE(e.reason, ''), e.created_at
		FROM jobhub.admin_audit_events e
		JOIN jobhub.users u ON u.id = e.admin_user_id
		LEFT JOIN jobhub.jobs j ON e.target_type = 'job' AND j.id = e.target_id
		LEFT JOIN jobhub.companies c ON e.target_type = 'company' AND c.id = e.target_id
		ORDER BY e.created_at DESC
		LIMIT 100`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AuditEvent, error) {
		var event AuditEvent
		err := row.Scan(&event.ID, &event.AdminName, &event.Action, &event.TargetType, &event.TargetID, &event.TargetLabel, &event.PreviousValue, &event.NewValue, &event.Reason, &event.CreatedAt)
		return event, err
	})
}
