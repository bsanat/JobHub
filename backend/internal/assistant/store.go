package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// almaty is the day boundary for limits: a new day starts at midnight in Kazakhstan.
var almaty = time.FixedZone("Asia/Almaty", 5*60*60)

func day(now time.Time) time.Time {
	y, m, d := now.In(almaty).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

type PGStore struct {
	pool       *pgxpool.Pool
	production bool
}

func NewStore(pool *pgxpool.Pool, production bool) *PGStore {
	return &PGStore{pool: pool, production: production}
}

func (p *PGStore) Take(ctx context.Context, userID string, perUser, perSite int, now time.Time) (int, error) {
	today := day(now)
	var used int
	if err := p.pool.QueryRow(ctx, `SELECT COALESCE(sum(requests), 0) FROM jobhub.assistant_usage WHERE day = $1`, today).Scan(&used); err != nil {
		return 0, err
	}
	if used >= perSite {
		return 0, ErrSiteLimit
	}
	var requests int
	err := p.pool.QueryRow(ctx, `INSERT INTO jobhub.assistant_usage (user_id, day, requests) VALUES ($1, $2, 1)
		ON CONFLICT (user_id, day) DO UPDATE SET requests = jobhub.assistant_usage.requests + 1
		WHERE jobhub.assistant_usage.requests < $3
		RETURNING requests`, userID, today, perUser).Scan(&requests)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrUserLimit
	}
	if err != nil {
		return 0, err
	}
	return perUser - requests, nil
}

func (p *PGStore) Release(ctx context.Context, userID string, now time.Time) error {
	_, err := p.pool.Exec(ctx, `UPDATE jobhub.assistant_usage SET requests = requests - 1 WHERE user_id = $1 AND day = $2 AND requests > 0`, userID, day(now))
	return err
}

// Remaining says how many requests the user has left today without using one.
func (p *PGStore) Remaining(ctx context.Context, userID string, perUser int, now time.Time) (int, error) {
	var requests int
	err := p.pool.QueryRow(ctx, `SELECT requests FROM jobhub.assistant_usage WHERE user_id = $1 AND day = $2`, userID, day(now)).Scan(&requests)
	if errors.Is(err, pgx.ErrNoRows) {
		return perUser, nil
	}
	if err != nil {
		return 0, err
	}
	return max(perUser-requests, 0), nil
}

// Jobs lists recent vacancies shown on the site, the pool the assistant picks
// matches from. In production it keeps only sources cleared for display.
func (p *PGStore) Jobs(ctx context.Context, limit int) ([]Job, error) {
	rows, err := p.pool.Query(ctx, `SELECT j.id::text, j.title, COALESCE(c.name, j.company_name_raw, ''), COALESCE(j.location_raw, ''),
			COALESCE(j.category, ''), COALESCE(j.salary_raw, ''), COALESCE(left(j.description, 600), '')
		FROM jobhub.jobs j JOIN jobhub.job_sources src ON src.source = j.source
		LEFT JOIN jobhub.companies c ON c.id = j.company_id
		WHERE src.enabled AND (NOT $2::boolean OR src.production_permissions_confirmed) AND jobhub.job_is_listed(j)
		ORDER BY j.first_seen_at DESC LIMIT $1`, limit, p.production)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Job
	for rows.Next() {
		var j Job
		if err := rows.Scan(&j.ID, &j.Title, &j.Company, &j.City, &j.Category, &j.Salary, &j.Description); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// HistoryItem is one past answer in the list; Result is filled only when one is opened.
type HistoryItem struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	Instruction string          `json:"instruction"`
	Title       string          `json:"title"`
	Score       *int            `json:"score,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	Result      json.RawMessage `json:"result,omitempty"`
}

const historyKeep = 30

// SaveHistory stores an answer and drops the person's oldest ones past historyKeep.
func (p *PGStore) SaveHistory(ctx context.Context, userID string, item HistoryItem) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO jobhub.assistant_history (user_id, kind, instruction, title, score, result) VALUES ($1, $2, $3, $4, $5, $6)`,
		userID, item.Kind, item.Instruction, item.Title, item.Score, item.Result); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM jobhub.assistant_history WHERE user_id = $1 AND id NOT IN (
		SELECT id FROM jobhub.assistant_history WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2)`, userID, historyKeep); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *PGStore) History(ctx context.Context, userID string) ([]HistoryItem, error) {
	rows, err := p.pool.Query(ctx, `SELECT id::text, kind, instruction, title, score, created_at FROM jobhub.assistant_history
		WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`, userID, historyKeep)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryItem{}
	for rows.Next() {
		var h HistoryItem
		if err := rows.Scan(&h.ID, &h.Kind, &h.Instruction, &h.Title, &h.Score, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// HistoryItem returns one of the person's own answers; ErrNotFound for anyone else's.
func (p *PGStore) HistoryItem(ctx context.Context, userID, id string) (HistoryItem, error) {
	var h HistoryItem
	err := p.pool.QueryRow(ctx, `SELECT id::text, kind, instruction, title, score, created_at, result FROM jobhub.assistant_history
		WHERE user_id = $1 AND id::text = $2`, userID, id).Scan(&h.ID, &h.Kind, &h.Instruction, &h.Title, &h.Score, &h.CreatedAt, &h.Result)
	if errors.Is(err, pgx.ErrNoRows) {
		return h, ErrNotFound
	}
	return h, err
}

func (p *PGStore) DeleteHistory(ctx context.Context, userID, id string) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM jobhub.assistant_history WHERE user_id = $1 AND id::text = $2`, userID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Vacancy reads the employer's own vacancy text. The caller checks ownership.
func (p *PGStore) Vacancy(ctx context.Context, jobID string) (Vacancy, error) {
	var v Vacancy
	err := p.pool.QueryRow(ctx, `SELECT title, COALESCE(location_raw, ''), COALESCE(salary_raw, ''), COALESCE(left(description, 6000), ''),
			COALESCE(left(responsibilities, 4000), ''), COALESCE(left(requirements, 4000), ''), COALESCE(left(nice_to_have, 2000), ''), skills,
			COALESCE(work_mode, ''), COALESCE(employment_type, ''), COALESCE(experience_level, '')
		FROM jobhub.jobs WHERE id = $1::uuid`, jobID).Scan(&v.Title, &v.City, &v.Salary, &v.Description, &v.Responsibilities, &v.Requirements,
		&v.NiceToHave, &v.Skills, &v.WorkMode, &v.EmploymentType, &v.ExperienceLevel)
	if errors.Is(err, pgx.ErrNoRows) {
		return Vacancy{}, ErrNotFound
	}
	return v, err
}
