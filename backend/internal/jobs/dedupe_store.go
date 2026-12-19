package jobs

import (
	"context"
	"fmt"
	"time"

	"jobhub-ai/backend/internal/dedupe"
)

// DedupeStats reports one reconciliation pass over all public postings.
type DedupeStats struct {
	Compared   int `json:"compared"`
	Duplicates int `json:"duplicates"`
	Added      int `json:"added"`
	Removed    int `json:"removed"`
}

// ReconcileDuplicates recomputes which public postings are copies of another
// one and replaces jobhub.job_duplicates in one transaction.
func (s *PostgresStore) ReconcileDuplicates(ctx context.Context) (DedupeStats, error) {
	var stats DedupeStats
	rows, err := s.pool.Query(ctx, `
		SELECT j.id::text, j.source, COALESCE(r.source_title, j.title), COALESCE(c.name, j.company_name_raw, ''), COALESCE(j.canonical_city_id, ''),
		       LEFT(COALESCE(CASE WHEN r.job_id IS NULL THEN j.description ELSE r.source_description END, ''), 2000), j.description_kind = 'full',
		       COALESCE(j.published_at, j.external_published_at, j.first_seen_at)
		FROM jobhub.jobs j LEFT JOIN jobhub.companies c ON c.id = j.company_id
		-- Compare the texts as published: an AI-edited copy no longer looks like its twin.
		LEFT JOIN jobhub.job_rewrites r ON r.job_id = j.id AND r.status = 'done'
		WHERE jobhub.job_is_public(j)`)
	if err != nil {
		return stats, fmt.Errorf("load postings: %w", err)
	}
	postings := []dedupe.Posting{}
	for rows.Next() {
		var p dedupe.Posting
		var seen time.Time
		if err := rows.Scan(&p.ID, &p.Source, &p.Title, &p.Company, &p.CityID, &p.Description, &p.FullDescription, &seen); err != nil {
			rows.Close()
			return stats, fmt.Errorf("scan posting: %w", err)
		}
		p.SeenAt = seen
		postings = append(postings, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return stats, fmt.Errorf("load postings: %w", err)
	}
	stats.Compared = len(postings)
	matches := dedupe.Find(postings)
	stats.Duplicates = len(matches)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return stats, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('jobhub:dedupe', 0))`); err != nil {
		return stats, err
	}
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE dedupe_next (job_id uuid PRIMARY KEY, canonical_job_id uuid NOT NULL, score real NOT NULL, reason text NOT NULL) ON COMMIT DROP`); err != nil {
		return stats, err
	}
	for _, m := range matches {
		if _, err := tx.Exec(ctx, `INSERT INTO dedupe_next VALUES ($1::uuid, $2::uuid, $3, $4)`, m.JobID, m.CanonicalID, m.Score, m.Reason); err != nil {
			return stats, fmt.Errorf("stage duplicate: %w", err)
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM jobhub.job_duplicates d WHERE NOT EXISTS (SELECT 1 FROM dedupe_next n WHERE n.job_id = d.job_id AND n.canonical_job_id = d.canonical_job_id)`)
	if err != nil {
		return stats, err
	}
	stats.Removed = int(tag.RowsAffected())
	tag, err = tx.Exec(ctx, `INSERT INTO jobhub.job_duplicates (job_id, canonical_job_id, score, reason)
		SELECT job_id, canonical_job_id, score, reason FROM dedupe_next
		ON CONFLICT (job_id) DO NOTHING`)
	if err != nil {
		return stats, err
	}
	stats.Added = int(tag.RowsAffected())
	return stats, tx.Commit(ctx)
}

// AlternateSource is another place where the same vacancy is published.
type AlternateSource struct {
	SourceName string `json:"source_name"`
	URL        string `json:"url"`
}

// CanonicalAndAlternates returns, for any copy of a vacancy, the posting the
// feed keeps and links to every other public copy (for attribution).
func (s *PostgresStore) CanonicalAndAlternates(ctx context.Context, jobID string) (string, []AlternateSource, error) {
	canonical := jobID
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE((SELECT canonical_job_id::text FROM jobhub.job_duplicates WHERE job_id = $1::uuid), $1::text)`, jobID).Scan(&canonical); err != nil {
		return jobID, nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT s.display_name, COALESCE(j.source_url, '')
		FROM jobhub.jobs j JOIN jobhub.job_sources s ON s.source = j.source
		WHERE j.id <> $2::uuid AND s.enabled AND jobhub.job_is_public(j) AND COALESCE(j.source_url, '') <> ''
		  AND (j.id = $1::uuid OR j.id IN (SELECT job_id FROM jobhub.job_duplicates WHERE canonical_job_id = $1::uuid))
		ORDER BY s.display_name LIMIT 10`, canonical, jobID)
	if err != nil {
		return canonical, nil, err
	}
	defer rows.Close()
	out := []AlternateSource{}
	for rows.Next() {
		var a AlternateSource
		if err := rows.Scan(&a.SourceName, &a.URL); err != nil {
			return canonical, nil, err
		}
		out = append(out, a)
	}
	return canonical, out, rows.Err()
}
