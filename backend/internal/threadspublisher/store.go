package threadspublisher

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore keeps Threads publications and the Threads token in PostgreSQL.
type PGStore struct {
	Pool *pgxpool.Pool
	// FreshFor is how recent a vacancy must be to get posted.
	FreshFor time.Duration
	// MaxAttempts is how many refused posts a vacancy gets before it is skipped.
	MaxAttempts int
}

// Only vacancies the site lists, from sources cleared for production, that are
// recent and not yet posted. A company posted in the last 12 hours goes to the
// back of the line so the feed is not one employer in a row.
const candidatesSQL = `
SELECT j.id::text, j.title, COALESCE(c.name, j.company_name_raw, ''),
       COALESCE(j.location_raw, ''), COALESCE(j.work_mode, ''), COALESCE(j.description, ''),
       j.salary_raw, j.salary_min::text, j.salary_max::text, j.salary_currency,
       j.salary_period, j.salary_visible
FROM jobhub.jobs j
JOIN jobhub.job_sources s ON s.source = j.source
LEFT JOIN jobhub.companies c ON c.id = j.company_id
LEFT JOIN jobhub.threads_publications tp ON tp.job_id = j.id
WHERE s.enabled
  AND s.production_permissions_confirmed
  AND s.provider <> 'demo'
  AND jobhub.job_is_listed(j)
  AND length(btrim(COALESCE(j.description, ''))) >= 150
  -- A post needs one clear vacancy: skip Telegram digests ("Горящие
  -- вакансии"), titles cut from the middle of a sentence and link lists.
  AND j.title ~ '^[A-ZА-ЯЁӘІҢҒҮҰҚӨҺ0-9]'
  AND j.title !~* 'ваканси[ий]'
  AND (length(j.description) - length(replace(j.description, 'http', ''))) / 4 < 2
  AND j.title !~ '^(ТОО|TOO|АО|ИП)\M' AND j.title !~ ':' AND j.title !~ '(,| ) ?г\.?$'
  AND length(j.title) >= 4 AND j.title ~ ' |[A-Za-z]{4,}'
  AND lower(btrim(j.title)) <> lower(btrim(COALESCE(c.name, j.company_name_raw, '')))
  AND (j.title !~ '^[A-Za-z.&-]+$' OR j.title ~* '(developer|designer|analyst|engineer|manager|tester|intern|recruiter|accountant|marketer|copywriter)')
  -- Threads readers are students and early-career people: no senior, lead
  -- or management roles and no posts that ask for 3+ years of experience.
  AND j.title !~* '(senior|сеньор|lead|лид|head|principal|staff|architect|архитектор|руковод|директор|director|начальник|главн|старш|manager of|cto|cfo|ceo)'
  AND j.description !~* '(опыт[^.;\n]{0,40}(от|не менее|более|свыше)\s*([3-9]|1[0-9])\s*(-|–|\+)?\s*(\d+\s*)?(лет|год)|([3-9]|1[0-9])\+?\s*(years|лет опыта))'
  AND COALESCE(j.published_at, j.first_seen_at) > now() - $1::interval
  AND NOT EXISTS (
      SELECT 1 FROM jobhub.users creator
      WHERE creator.id = j.created_by_user_id
        AND creator.normalized_email = 'demo-employer@jobhub.local'
  )
  AND (tp.job_id IS NULL
       OR (tp.status = 'failed' AND tp.attempts < $2 AND tp.updated_at < now() - interval '10 minutes'))
ORDER BY NOT (j.title ~* '(стаж|intern|junior|джун|младш|начинающ|ассистент|assistant|trainee|выпускник|студент)'
              OR j.description ~* '(без опыта|опыт не (обязателен|требуется|нужен)|тәжірибесіз|студент|выпускник|стажировк)'),
         NOT (j.title ~* '(разработ|developer|программист|аналитик|analyst|qa|тестиров|дизайн|design|data|devops|python|java|frontend|backend|fullstack|mobile|ios|android|1c|1с|sql|ml|ai|it|айти|product|продукт|smm|маркетолог|marketing)'),
         s.provider = 'tgweb',
         EXISTS (
           SELECT 1
           FROM jobhub.threads_publications recent
           JOIN jobhub.jobs rj ON rj.id = recent.job_id
           LEFT JOIN jobhub.companies rc ON rc.id = rj.company_id
           WHERE recent.status = 'sent'
             AND recent.sent_at > now() - interval '12 hours'
             AND lower(COALESCE(rc.name, rj.company_name_raw, '')) = lower(COALESCE(c.name, j.company_name_raw, ''))
         ),
         COALESCE(j.published_at, j.first_seen_at) DESC,
         j.id
LIMIT $3`

// Preview lists the vacancies the next runs would post, without claiming them.
func (s *PGStore) Preview(ctx context.Context, limit int) ([]Vacancy, error) {
	rows, err := s.Pool.Query(ctx, candidatesSQL, s.fresh(), s.attempts(), limit)
	if err != nil {
		return nil, fmt.Errorf("list threads candidates: %w", err)
	}
	return scanVacancies(rows)
}

// Claim takes the next vacancy and marks it 'sending'. It returns nil when
// there is nothing to post.
func (s *PGStore) Claim(ctx context.Context) (*Vacancy, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('jobhub.threads_publications'))`); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, candidatesSQL, s.fresh(), s.attempts(), 1)
	if err != nil {
		return nil, fmt.Errorf("pick threads candidate: %w", err)
	}
	items, err := scanVacancies(rows)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `
INSERT INTO jobhub.threads_publications (job_id, status)
VALUES ($1::uuid, 'sending')
ON CONFLICT (job_id) DO UPDATE
SET status = 'sending', error_code = NULL, updated_at = now()
WHERE jobhub.threads_publications.status = 'failed'`, items[0].ID)
	if err != nil {
		return nil, fmt.Errorf("claim threads publication: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return nil, errors.New("threads publication was claimed elsewhere")
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &items[0], nil
}

func (s *PGStore) MarkSent(ctx context.Context, jobID, mediaID string) error {
	_, err := s.Pool.Exec(ctx, `
UPDATE jobhub.threads_publications
SET status = 'sent', threads_media_id = $2, error_code = NULL, sent_at = now(), updated_at = now()
WHERE job_id = $1::uuid`, jobID, mediaID)
	return err
}

// MarkFailed records a refused post so it can be tried again later.
func (s *PGStore) MarkFailed(ctx context.Context, jobID, code string) error {
	if len(code) > 200 {
		code = code[:200]
	}
	_, err := s.Pool.Exec(ctx, `
UPDATE jobhub.threads_publications
SET status = 'failed', error_code = $2, attempts = attempts + 1, updated_at = now()
WHERE job_id = $1::uuid`, jobID, code)
	return err
}

// Release gives a claim back without counting an attempt (the token was
// refused, so the vacancy itself is fine).
func (s *PGStore) Release(ctx context.Context, jobID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM jobhub.threads_publications WHERE job_id = $1::uuid AND status = 'sending'`, jobID)
	return err
}

// Token is the stored Threads token; ok is false when none is stored yet.
func (s *PGStore) Token(ctx context.Context) (token string, refreshedAt time.Time, ok bool, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT token, refreshed_at FROM jobhub.integration_tokens WHERE name = 'threads'`).Scan(&token, &refreshedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, false, nil
	}
	return token, refreshedAt, err == nil, err
}

func (s *PGStore) SaveToken(ctx context.Context, token string, expiresIn time.Duration) error {
	var expires *time.Time
	if expiresIn > 0 {
		at := time.Now().Add(expiresIn)
		expires = &at
	}
	_, err := s.Pool.Exec(ctx, `
INSERT INTO jobhub.integration_tokens (name, token, refreshed_at, expires_at)
VALUES ('threads', $1, now(), $2)
ON CONFLICT (name) DO UPDATE SET token = EXCLUDED.token, refreshed_at = now(), expires_at = EXCLUDED.expires_at`, token, expires)
	return err
}

func (s *PGStore) fresh() string {
	if s.FreshFor <= 0 {
		return "72 hours"
	}
	return fmt.Sprintf("%d seconds", int64(s.FreshFor.Seconds()))
}

func (s *PGStore) attempts() int {
	if s.MaxAttempts <= 0 {
		return 3
	}
	return s.MaxAttempts
}

func scanVacancies(rows pgx.Rows) ([]Vacancy, error) {
	defer rows.Close()
	items := []Vacancy{}
	for rows.Next() {
		var v Vacancy
		var raw, min, max, currency, period sql.NullString
		if err := rows.Scan(&v.ID, &v.Title, &v.Company, &v.Location, &v.WorkMode, &v.Description, &raw, &min, &max, &currency, &period, &v.SalaryVisible); err != nil {
			return nil, fmt.Errorf("scan threads candidate: %w", err)
		}
		v.SalaryRaw, v.SalaryMin, v.SalaryMax, v.SalaryCurrency, v.SalaryPeriod = raw.String, min.String, max.String, currency.String, period.String
		items = append(items, v)
	}
	return items, rows.Err()
}
