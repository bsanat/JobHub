// Package growth stores the features that bring visitors back and keep the
// feed clean: job alerts, complaints, vacancy statistics, external applies,
// promotion, company domain claims and source health.
package growth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid")
	ErrExpired  = errors.New("expired")
	ErrDomain   = errors.New("email domain does not match company website")
)

type Store struct {
	pool *pgxpool.Pool
	// production hides sources whose redistribution rights are unconfirmed, like the feed does.
	production bool
}

func NewStore(pool *pgxpool.Pool, production bool) *Store {
	return &Store{pool: pool, production: production}
}

// Token returns n random bytes as lowercase base32, safe for URLs and /start payloads.
func Token(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return strings.ToLower(strings.TrimRight(base32.StdEncoding.EncodeToString(b), "="))
}

func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// ---- Alerts ----

type Alert struct {
	ID               string     `json:"id"`
	Channel          string     `json:"channel"`
	Query            string     `json:"query"`
	CityID           string     `json:"city_id"`
	Language         string     `json:"language"`
	TelegramChatID   int64      `json:"-"`
	Email            string     `json:"-"`
	StartCode        string     `json:"-"`
	UnsubscribeToken string     `json:"-"`
	Status           string     `json:"status"`
	LastSentAt       *time.Time `json:"-"`
	CreatedAt        time.Time  `json:"-"`
}

type AlertInput struct{ Channel, Query, CityID, Language, Email string }

func (s *Store) CreateAlert(ctx context.Context, in AlertInput) (Alert, error) {
	a := Alert{Channel: in.Channel, Query: in.Query, CityID: in.CityID, Language: in.Language, Email: in.Email, StartCode: Token(10), UnsubscribeToken: Token(15), Status: "pending"}
	err := s.pool.QueryRow(ctx, `INSERT INTO jobhub.job_alerts (channel, query, city_id, language, email, start_code, unsubscribe_token)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7) RETURNING id::text, created_at`,
		a.Channel, a.Query, a.CityID, a.Language, a.Email, a.StartCode, a.UnsubscribeToken).Scan(&a.ID, &a.CreatedAt)
	return a, err
}

const alertColumns = `id::text, channel, query, city_id, language, COALESCE(telegram_chat_id, 0), COALESCE(email, ''), start_code, unsubscribe_token, status, last_sent_at, created_at`

func scanAlert(row pgx.Row) (Alert, error) {
	var a Alert
	err := row.Scan(&a.ID, &a.Channel, &a.Query, &a.CityID, &a.Language, &a.TelegramChatID, &a.Email, &a.StartCode, &a.UnsubscribeToken, &a.Status, &a.LastSentAt, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// ActivateTelegram binds a pending Telegram alert to the chat that sent /start <code>.
// The first digest only covers vacancies found from now on.
func (s *Store) ActivateTelegram(ctx context.Context, code string, chatID int64) (Alert, error) {
	return scanAlert(s.pool.QueryRow(ctx, `UPDATE jobhub.job_alerts
		SET telegram_chat_id = $2, status = 'active', confirmed_at = now(), last_sent_at = now()
		WHERE start_code = $1 AND channel = 'telegram' AND status <> 'unsubscribed' AND created_at > now() - interval '7 days'
		RETURNING `+alertColumns, code, chatID))
}

// ConfirmEmail activates an email alert from the link in the confirmation letter.
func (s *Store) ConfirmEmail(ctx context.Context, code string) (Alert, error) {
	return scanAlert(s.pool.QueryRow(ctx, `UPDATE jobhub.job_alerts
		SET status = 'active', confirmed_at = COALESCE(confirmed_at, now()), last_sent_at = COALESCE(last_sent_at, now())
		WHERE start_code = $1 AND channel = 'email' AND status <> 'unsubscribed' AND created_at > now() - interval '7 days'
		RETURNING `+alertColumns, code))
}

func (s *Store) Unsubscribe(ctx context.Context, token string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE jobhub.job_alerts SET status = 'unsubscribed' WHERE unsubscribe_token = $1`, token)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// UnsubscribeChat stops every alert of a Telegram chat (/stop).
func (s *Store) UnsubscribeChat(ctx context.Context, chatID int64) (int64, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE jobhub.job_alerts SET status = 'unsubscribed' WHERE telegram_chat_id = $1 AND status = 'active'`, chatID)
	return tag.RowsAffected(), err
}

// DueAlerts lists active alerts whose last digest is older than minGap.
func (s *Store) DueAlerts(ctx context.Context, minGap time.Duration, limit int) ([]Alert, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+alertColumns+` FROM jobhub.job_alerts
		WHERE status = 'active' AND (last_sent_at IS NULL OR last_sent_at < now() - make_interval(secs => $1))
		ORDER BY last_sent_at NULLS FIRST LIMIT $2`, minGap.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alert
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type AlertJob struct {
	ID, Title, Company, CityID, Salary string
}

// NewJobsFor returns listed vacancies first seen after since that match the
// alert the same way the feed search does (title, company or skill).
func (s *Store) NewJobsFor(ctx context.Context, a Alert, since time.Time, limit int) ([]AlertJob, int, error) {
	where := `FROM jobhub.jobs j JOIN jobhub.job_sources src ON src.source = j.source
		WHERE src.enabled AND (NOT $5::boolean OR src.production_permissions_confirmed) AND jobhub.job_is_listed(j) AND j.first_seen_at > $1
		AND ($2 = '' OR j.title ILIKE '%' || $2 || '%' OR j.company_name_raw ILIKE '%' || $2 || '%' OR EXISTS (SELECT 1 FROM unnest(j.skills) sk WHERE sk ILIKE '%' || $2 || '%'))
		AND ($3 = '' OR j.canonical_city_id = $3)`
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) `+where+` AND $4::int >= 0`, since, a.Query, a.CityID, limit, s.production).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `SELECT j.id::text, j.title, COALESCE(j.company_name_raw, ''), COALESCE(j.canonical_city_id, ''), COALESCE(j.salary_raw, '') `+where+`
		ORDER BY j.first_seen_at DESC LIMIT $4`, since, a.Query, a.CityID, limit, s.production)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []AlertJob
	for rows.Next() {
		var j AlertJob
		if err := rows.Scan(&j.ID, &j.Title, &j.Company, &j.CityID, &j.Salary); err != nil {
			return nil, 0, err
		}
		out = append(out, j)
	}
	return out, total, rows.Err()
}

func (s *Store) MarkSent(ctx context.Context, id string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE jobhub.job_alerts SET last_sent_at = $2 WHERE id = $1::uuid`, id, at)
	return err
}

// ---- Complaints ----

func (s *Store) CreateReport(ctx context.Context, jobID, reason, comment, reporter string) error {
	tag, err := s.pool.Exec(ctx, `INSERT INTO jobhub.job_reports (job_id, reason, comment, reporter_hash)
		SELECT j.id, $2, $3, $4 FROM jobhub.jobs j WHERE j.id = $1::uuid AND jobhub.job_is_public(j)
		ON CONFLICT (job_id, reporter_hash) DO NOTHING`, jobID, reason, comment, hash(reporter))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		_ = s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM jobhub.jobs WHERE id = $1::uuid)`, jobID).Scan(&exists)
		if !exists {
			return ErrNotFound
		}
	}
	return nil
}

type ReportGroup struct {
	JobID    string    `json:"job_id"`
	Title    string    `json:"title"`
	Company  string    `json:"company"`
	Source   string    `json:"source"`
	Count    int       `json:"count"`
	Reasons  []string  `json:"reasons"`
	Comments []string  `json:"comments"`
	Hidden   bool      `json:"hidden"`
	LastAt   time.Time `json:"last_at"`
}

func (s *Store) ListOpenReports(ctx context.Context) ([]ReportGroup, error) {
	rows, err := s.pool.Query(ctx, `SELECT j.id::text, j.title, COALESCE(j.company_name_raw, ''), j.source, count(*)::int,
			array_agg(DISTINCT r.reason), array_remove(array_agg(NULLIF(r.comment, '')), NULL), count(*) >= 3, max(r.created_at)
		FROM jobhub.job_reports r JOIN jobhub.jobs j ON j.id = r.job_id
		WHERE r.resolved_at IS NULL
		GROUP BY j.id ORDER BY count(*) DESC, max(r.created_at) DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReportGroup
	for rows.Next() {
		var g ReportGroup
		if err := rows.Scan(&g.JobID, &g.Title, &g.Company, &g.Source, &g.Count, &g.Reasons, &g.Comments, &g.Hidden, &g.LastAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ResolveReports closes every open complaint on a job and logs the decision.
func (s *Store) ResolveReports(ctx context.Context, adminID, jobID, resolution string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE jobhub.job_reports SET resolved_at = now(), resolution = $2 WHERE job_id = $1::uuid AND resolved_at IS NULL`, jobID, resolution)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `INSERT INTO jobhub.admin_audit_events (admin_user_id, action, target_type, target_id, previous_value, new_value)
		VALUES ($1, 'job_report', 'job', $2, 'reported', $3)`, adminID, jobID, resolution); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---- Statistics and external applies ----

func (s *Store) RecordEvent(ctx context.Context, jobID, kind string) error {
	tag, err := s.pool.Exec(ctx, `INSERT INTO jobhub.job_event_counts (job_id, kind, count)
		SELECT id, $2, 1 FROM jobhub.jobs WHERE id = $1::uuid
		ON CONFLICT (job_id, kind, day) DO UPDATE SET count = jobhub.job_event_counts.count + 1`, jobID, kind)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

type JobStat struct {
	JobID       string `json:"job_id"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Views       int    `json:"views"`
	Saves       int    `json:"saves"`
	ApplyClicks int    `json:"apply_clicks"`
	Applies     int    `json:"applications"`
}

// CompanyStats sums the last 30 days of counters for a company's own vacancies.
func (s *Store) CompanyStats(ctx context.Context, companyID string) ([]JobStat, error) {
	rows, err := s.pool.Query(ctx, `SELECT j.id::text, j.title, j.publication_status,
			COALESCE(sum(e.count) FILTER (WHERE e.kind = 'view'), 0)::int,
			COALESCE(sum(e.count) FILTER (WHERE e.kind = 'save'), 0)::int,
			COALESCE(sum(e.count) FILTER (WHERE e.kind = 'apply_click'), 0)::int,
			(SELECT count(*) FROM jobhub.applications a WHERE a.job_id = j.id)::int
		FROM jobhub.jobs j
		LEFT JOIN jobhub.job_event_counts e ON e.job_id = j.id AND e.day > current_date - 30
		WHERE j.company_id = $1::uuid AND j.source = 'jobhub'
		GROUP BY j.id ORDER BY j.created_at DESC`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JobStat
	for rows.Next() {
		var st JobStat
		if err := rows.Scan(&st.JobID, &st.Title, &st.Status, &st.Views, &st.Saves, &st.ApplyClicks, &st.Applies); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) RecordExternalApply(ctx context.Context, userID, jobID string) error {
	tag, err := s.pool.Exec(ctx, `INSERT INTO jobhub.external_applies (user_id, job_id)
		SELECT $1::uuid, id FROM jobhub.jobs WHERE id = $2::uuid AND source <> 'jobhub'
		ON CONFLICT DO NOTHING`, userID, jobID)
	if err == nil && tag.RowsAffected() == 0 {
		var exists bool
		_ = s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM jobhub.external_applies WHERE user_id = $1::uuid AND job_id = $2::uuid)`, userID, jobID).Scan(&exists)
		if !exists {
			return ErrNotFound
		}
	}
	return err
}

type ExternalApply struct {
	JobID     string    `json:"job_id"`
	Title     string    `json:"title"`
	Company   string    `json:"company"`
	Source    string    `json:"source"`
	URL       string    `json:"url"`
	Open      bool      `json:"open"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) ListExternalApplies(ctx context.Context, userID string) ([]ExternalApply, error) {
	rows, err := s.pool.Query(ctx, `SELECT j.id::text, j.title, COALESCE(j.company_name_raw, ''), j.source, COALESCE(j.apply_url, j.source_url, ''), jobhub.job_is_public(j), x.created_at
		FROM jobhub.external_applies x JOIN jobhub.jobs j ON j.id = x.job_id
		WHERE x.user_id = $1::uuid ORDER BY x.created_at DESC LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExternalApply
	for rows.Next() {
		var x ExternalApply
		if err := rows.Scan(&x.JobID, &x.Title, &x.Company, &x.Source, &x.URL, &x.Open, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ---- Promotion ----

// SetPromotion places a vacancy at the top of the feed for days (0 removes it).
func (s *Store) SetPromotion(ctx context.Context, adminID, jobID string, days int) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE jobhub.jobs SET promoted_until = CASE WHEN $2::int > 0 THEN now() + make_interval(days => $2::int) END WHERE id = $1::uuid`, jobID, days)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `INSERT INTO jobhub.admin_audit_events (admin_user_id, action, target_type, target_id, new_value)
		VALUES ($1, 'job_promotion', 'job', $2, $3)`, adminID, jobID, fmt.Sprintf("%d days", days)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---- Company domain claims ----

// EmailMatchesWebsite reports whether email is on the website's domain or a subdomain of it.
func EmailMatchesWebsite(email, website string) bool {
	at := strings.LastIndex(email, "@")
	host := strings.ToLower(website)
	for _, p := range []string{"https://", "http://"} {
		host = strings.TrimPrefix(host, p)
	}
	host = strings.TrimPrefix(strings.SplitN(strings.SplitN(host, "/", 2)[0], ":", 2)[0], "www.")
	if at < 1 || host == "" || !strings.Contains(host, ".") {
		return false
	}
	domain := strings.ToLower(email[at+1:])
	// Only the site's own domain or its subdomains: a bare zone like "co.kz" never matches.
	return domain == host || strings.HasSuffix(domain, "."+host)
}

// StartClaim checks the address against the company website and stores a
// hashed 6-digit code. It returns the code for the mailer.
func (s *Store) StartClaim(ctx context.Context, userID, companyID, email string) (string, error) {
	var website string
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(website_url, '') FROM jobhub.companies WHERE id = $1::uuid`, companyID).Scan(&website); err != nil {
		return "", ErrNotFound
	}
	if !EmailMatchesWebsite(email, website) {
		return "", ErrDomain
	}
	var recent int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM jobhub.company_domain_claims WHERE user_id = $1::uuid AND created_at > now() - interval '1 hour'`, userID).Scan(&recent); err != nil {
		return "", err
	}
	if recent >= 5 {
		return "", ErrInvalid
	}
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", (uint32(b[0])<<24|uint32(b[1])<<16|uint32(b[2])<<8|uint32(b[3]))%1000000)
	_, err := s.pool.Exec(ctx, `INSERT INTO jobhub.company_domain_claims (company_id, user_id, email, code_hash, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, now() + interval '30 minutes')`, companyID, userID, email, hash(userID+":"+code))
	return code, err
}

// VerifyClaim marks the company verified when the latest code matches.
func (s *Store) VerifyClaim(ctx context.Context, userID, companyID, code string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var id, codeHash string
	var attempts int
	var expires time.Time
	err = tx.QueryRow(ctx, `SELECT id::text, code_hash, attempts, expires_at FROM jobhub.company_domain_claims
		WHERE user_id = $1::uuid AND company_id = $2::uuid AND verified_at IS NULL ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, userID, companyID).Scan(&id, &codeHash, &attempts, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if time.Now().After(expires) || attempts >= 5 {
		return ErrExpired
	}
	if hash(userID+":"+code) != codeHash {
		if _, err := tx.Exec(ctx, `UPDATE jobhub.company_domain_claims SET attempts = attempts + 1 WHERE id = $1::uuid`, id); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		return ErrInvalid
	}
	if _, err := tx.Exec(ctx, `UPDATE jobhub.company_domain_claims SET verified_at = now() WHERE id = $1::uuid`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE jobhub.companies SET is_verified = true, updated_at = now() WHERE id = $1::uuid`, companyID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---- Source health ----

type SourceHealth struct {
	Source        string     `json:"source"`
	Name          string     `json:"name"`
	Enabled       bool       `json:"enabled"`
	ListedJobs    int        `json:"listed_jobs"`
	LastRunAt     *time.Time `json:"last_run_at"`
	LastStatus    string     `json:"last_status"`
	LastError     string     `json:"last_error"`
	LastFetched   int        `json:"last_fetched"`
	LastInserted  int        `json:"last_inserted"`
	FailingStreak int        `json:"failing_streak"`
}

// Healthy is false after three bad runs in a row (failed or nothing fetched).
func (h SourceHealth) Healthy() bool { return h.FailingStreak < 3 }

func (s *Store) SourceHealth(ctx context.Context) ([]SourceHealth, error) {
	rows, err := s.pool.Query(ctx, `
		WITH ranked AS (
			SELECT r.*, row_number() OVER (PARTITION BY r.source ORDER BY r.started_at DESC) AS n,
			       (r.status = 'failed' OR (r.status = 'succeeded' AND r.fetched_count = 0)) AS bad
			FROM jobhub.ingestion_runs r WHERE r.status <> 'running'
		), streak AS (
			SELECT source, COALESCE(min(n) FILTER (WHERE NOT bad), max(n) + 1) - 1 AS failing
			FROM ranked WHERE n <= 10 GROUP BY source
		)
		SELECT s.source, s.display_name, s.enabled,
			(SELECT count(*) FROM jobhub.jobs j WHERE j.source = s.source AND jobhub.job_is_listed(j))::int,
			l.finished_at, COALESCE(l.status, ''), COALESCE(l.error_code, ''), COALESCE(l.fetched_count, 0), COALESCE(l.inserted_count, 0),
			COALESCE(st.failing, 0)::int
		FROM jobhub.job_sources s
		LEFT JOIN ranked l ON l.source = s.source AND l.n = 1
		LEFT JOIN streak st ON st.source = s.source
		ORDER BY COALESCE(st.failing, 0) DESC, s.source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SourceHealth
	for rows.Next() {
		var h SourceHealth
		if err := rows.Scan(&h.Source, &h.Name, &h.Enabled, &h.ListedJobs, &h.LastRunAt, &h.LastStatus, &h.LastError, &h.LastFetched, &h.LastInserted, &h.FailingStreak); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ---- Sitemap ----

type SitemapJob struct {
	ID        string
	UpdatedAt time.Time
}

func (s *Store) SitemapJobs(ctx context.Context, limit int) ([]SitemapJob, error) {
	rows, err := s.pool.Query(ctx, `SELECT j.id::text, j.updated_at FROM jobhub.jobs j JOIN jobhub.job_sources src ON src.source = j.source
		WHERE src.enabled AND (NOT $2::boolean OR src.production_permissions_confirmed) AND jobhub.job_is_listed(j) ORDER BY j.first_seen_at DESC LIMIT $1`, limit, s.production)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SitemapJob
	for rows.Next() {
		var j SitemapJob
		if err := rows.Scan(&j.ID, &j.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
