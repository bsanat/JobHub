// Package tgbot is the JobHub Telegram bot: people register with /start,
// join the channel and group, pick categories and a city, and get new
// vacancies that match as soon as they are collected.
package tgbot

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("subscriber not found")

type Subscriber struct {
	ChatID         int64
	UserID         int64
	Username       string
	FirstName      string
	Language       string
	Categories     []string // "all" means every category
	Companies      []string // followed company ids
	CityID         string
	Status         string
	LastNotifiedAt time.Time
}

// Job is a listed vacancy as the bot shows it.
type Job struct {
	ID, Title, Company, CompanyID, Category, CityID, Salary string
	FirstSeenAt                                             time.Time
}

// Text is what categories are matched against.
func (j Job) Text() string { return j.Title + " " + j.Category + " " + j.Company }

type Store interface {
	Register(ctx context.Context, s Subscriber) (Subscriber, error)
	Get(ctx context.Context, chatID int64) (Subscriber, error)
	ToggleCategory(ctx context.Context, chatID int64, key string) (Subscriber, error)
	ClearCategories(ctx context.Context, chatID int64) (Subscriber, error)
	SetCity(ctx context.Context, chatID int64, cityID string) (Subscriber, error)
	Stop(ctx context.Context, chatID int64) (bool, error)
	Active(ctx context.Context) ([]Subscriber, error)
	NewJobs(ctx context.Context, after, until time.Time, limit int) ([]Job, error)
	MarkNotified(ctx context.Context, chatID int64, at time.Time) error
	ToggleCompany(ctx context.Context, chatID int64, companyID string) (Subscriber, error)
	FollowCompany(ctx context.Context, chatID int64, companyID string) (Subscriber, error)
	TopCompanies(ctx context.Context, limit int) ([]Company, error)
	CompanyNames(ctx context.Context, ids []string) ([]Company, error)
}

// Company is an employer with listed vacancies.
type Company struct {
	ID, Name string
	Jobs     int
}

type PGStore struct {
	pool       *pgxpool.Pool
	production bool
}

// NewStore keeps to sources confirmed for production when production is true.
func NewStore(pool *pgxpool.Pool, production bool) *PGStore {
	return &PGStore{pool: pool, production: production}
}

const columns = `chat_id, telegram_user_id, username, first_name, language, categories, companies::text[], city_id, status, last_notified_at`

func scan(row pgx.Row) (Subscriber, error) {
	var s Subscriber
	err := row.Scan(&s.ChatID, &s.UserID, &s.Username, &s.FirstName, &s.Language, &s.Categories, &s.Companies, &s.CityID, &s.Status, &s.LastNotifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Subscriber{}, ErrNotFound
	}
	return s, err
}

func clip(value string, limit int) string {
	r := []rune(value)
	if len(r) > limit {
		return string(r[:limit])
	}
	return value
}

func (p *PGStore) Register(ctx context.Context, s Subscriber) (Subscriber, error) {
	return scan(p.pool.QueryRow(ctx, `INSERT INTO jobhub.telegram_subscribers (chat_id, telegram_user_id, username, first_name, language)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (chat_id) DO UPDATE SET telegram_user_id = EXCLUDED.telegram_user_id, username = EXCLUDED.username,
			first_name = EXCLUDED.first_name, language = EXCLUDED.language,
			last_notified_at = CASE WHEN jobhub.telegram_subscribers.status = 'stopped' THEN now() ELSE jobhub.telegram_subscribers.last_notified_at END,
			status = 'active', updated_at = now()
		RETURNING `+columns, s.ChatID, s.UserID, clip(s.Username, 64), clip(s.FirstName, 128), s.Language))
}

func (p *PGStore) Get(ctx context.Context, chatID int64) (Subscriber, error) {
	return scan(p.pool.QueryRow(ctx, `SELECT `+columns+` FROM jobhub.telegram_subscribers WHERE chat_id = $1`, chatID))
}

func (p *PGStore) ToggleCategory(ctx context.Context, chatID int64, key string) (Subscriber, error) {
	return scan(p.pool.QueryRow(ctx, `UPDATE jobhub.telegram_subscribers SET updated_at = now(),
			categories = CASE WHEN $2 = ANY(categories) THEN array_remove(categories, $2) ELSE array_append(array_remove(categories, 'all'), $2) END
		WHERE chat_id = $1 RETURNING `+columns, chatID, key))
}

func (p *PGStore) ClearCategories(ctx context.Context, chatID int64) (Subscriber, error) {
	return scan(p.pool.QueryRow(ctx, `UPDATE jobhub.telegram_subscribers SET categories = '{all}', updated_at = now()
		WHERE chat_id = $1 RETURNING `+columns, chatID))
}

func (p *PGStore) SetCity(ctx context.Context, chatID int64, cityID string) (Subscriber, error) {
	return scan(p.pool.QueryRow(ctx, `UPDATE jobhub.telegram_subscribers SET city_id = $2, updated_at = now()
		WHERE chat_id = $1 RETURNING `+columns, chatID, cityID))
}

func (p *PGStore) Stop(ctx context.Context, chatID int64) (bool, error) {
	tag, err := p.pool.Exec(ctx, `UPDATE jobhub.telegram_subscribers SET status = 'stopped', updated_at = now()
		WHERE chat_id = $1 AND status = 'active'`, chatID)
	return tag.RowsAffected() > 0, err
}

func (p *PGStore) Active(ctx context.Context) ([]Subscriber, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+columns+` FROM jobhub.telegram_subscribers WHERE status = 'active' ORDER BY chat_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subscriber
	for rows.Next() {
		s, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *PGStore) NewJobs(ctx context.Context, after, until time.Time, limit int) ([]Job, error) {
	rows, err := p.pool.Query(ctx, `SELECT j.id::text, j.title, COALESCE(c.name, j.company_name_raw, ''), COALESCE(j.company_id::text, ''), COALESCE(j.category, ''),
			COALESCE(j.canonical_city_id, ''), COALESCE(j.salary_raw, ''), j.first_seen_at
		FROM jobhub.jobs j JOIN jobhub.job_sources src ON src.source = j.source
		LEFT JOIN jobhub.companies c ON c.id = j.company_id
		WHERE src.enabled AND (NOT $4::boolean OR src.production_permissions_confirmed) AND jobhub.job_is_listed(j)
			AND j.first_seen_at > $1 AND j.first_seen_at <= $2
		ORDER BY j.first_seen_at DESC LIMIT $3`, after, until, limit, p.production)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Job
	for rows.Next() {
		var j Job
		if err := rows.Scan(&j.ID, &j.Title, &j.Company, &j.CompanyID, &j.Category, &j.CityID, &j.Salary, &j.FirstSeenAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (p *PGStore) MarkNotified(ctx context.Context, chatID int64, at time.Time) error {
	_, err := p.pool.Exec(ctx, `UPDATE jobhub.telegram_subscribers SET last_notified_at = $2 WHERE chat_id = $1`, chatID, at)
	return err
}

func (p *PGStore) ToggleCompany(ctx context.Context, chatID int64, companyID string) (Subscriber, error) {
	return scan(p.pool.QueryRow(ctx, `UPDATE jobhub.telegram_subscribers SET updated_at = now(),
			companies = CASE WHEN $2::uuid = ANY(companies) THEN array_remove(companies, $2::uuid) ELSE array_append(companies, $2::uuid) END
		WHERE chat_id = $1 AND EXISTS (SELECT 1 FROM jobhub.companies WHERE id = $2::uuid) RETURNING `+columns, chatID, companyID))
}

func (p *PGStore) FollowCompany(ctx context.Context, chatID int64, companyID string) (Subscriber, error) {
	return scan(p.pool.QueryRow(ctx, `UPDATE jobhub.telegram_subscribers SET updated_at = now(),
			companies = CASE WHEN $2::uuid = ANY(companies) THEN companies ELSE array_append(companies, $2::uuid) END
		WHERE chat_id = $1 AND EXISTS (SELECT 1 FROM jobhub.companies WHERE id = $2::uuid) RETURNING `+columns, chatID, companyID))
}

// TopCompanies lists the employers with the most listed vacancies.
func (p *PGStore) TopCompanies(ctx context.Context, limit int) ([]Company, error) {
	return p.companies(ctx, `SELECT c.id::text, c.name, count(*)::int
		FROM jobhub.jobs j JOIN jobhub.companies c ON c.id = j.company_id JOIN jobhub.job_sources src ON src.source = j.source
		WHERE src.enabled AND (NOT $2::boolean OR src.production_permissions_confirmed) AND jobhub.job_is_listed(j)
		GROUP BY c.id, c.name ORDER BY count(*) DESC, c.name LIMIT $1`, limit, p.production)
}

func (p *PGStore) CompanyNames(ctx context.Context, ids []string) ([]Company, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return p.companies(ctx, `SELECT id::text, name, 0 FROM jobhub.companies WHERE id = ANY($1::uuid[]) ORDER BY name`, ids)
}

func (p *PGStore) companies(ctx context.Context, query string, args ...any) ([]Company, error) {
	rows, err := p.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Company
	for rows.Next() {
		var c Company
		if err := rows.Scan(&c.ID, &c.Name, &c.Jobs); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
