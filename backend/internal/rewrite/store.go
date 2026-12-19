package rewrite

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jobhub-ai/backend/internal/assistant"
)

type Store struct{ Pool *pgxpool.Pool }

// Pending returns listed imported vacancies that are not edited yet, newest
// first. A vacancy without a full text is taken only when its title is bad. A
// failed one is tried again after 12 hours, three times at most, or at once
// when its source changed the text.
func (s Store) Pending(ctx context.Context, limit int) ([]Job, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT j.id::text, j.title, COALESCE(j.description, ''), COALESCE(c.name, j.company_name_raw, ''),
		       j.description IS NULL OR j.description_kind <> 'full' OR length(j.description) > $2
		FROM jobhub.jobs j
		LEFT JOIN jobhub.companies c ON c.id = j.company_id
		LEFT JOIN jobhub.job_rewrites r ON r.job_id = j.id
		WHERE j.source <> 'jobhub' AND jobhub.job_is_listed(j)
		  AND ((j.description IS NOT NULL AND j.description_kind = 'full' AND length(j.description) <= $2)
		       OR length(j.title) > $3 OR j.title ~ '^[^[:upper:][:digit:]]')
		  AND (r.job_id IS NULL OR (r.status = 'failed' AND (
		       r.source_title <> j.title OR r.source_description IS DISTINCT FROM j.description
		       OR (r.attempts < 3 AND r.updated_at < now() - interval '12 hours'))))
		ORDER BY j.first_seen_at DESC, j.id
		LIMIT $1`, limit, sourceMax, TitleMax)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Job, error) {
		var j Job
		err := row.Scan(&j.ID, &j.Title, &j.Description, &j.Company, &j.TitleOnly)
		return j, err
	})
}

// Save stores the source text and shows the edited one. It changes nothing
// when an import replaced the text in the meantime.
func (s Store) Save(ctx context.Context, j Job, e Edited) (bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		INSERT INTO jobhub.job_rewrites (job_id, status, source_title, source_description, title, description, company_name)
		SELECT j.id, 'done', j.title, j.description, $4, NULLIF($5, ''), NULLIF($6, '')
		FROM jobhub.jobs j
		WHERE j.id = $1::uuid AND j.title = $2 AND COALESCE(j.description, '') = $3
		FOR UPDATE
		ON CONFLICT (job_id) DO UPDATE SET status = 'done', attempts = 1, last_error = NULL,
			source_title = EXCLUDED.source_title, source_description = EXCLUDED.source_description,
			title = EXCLUDED.title, description = EXCLUDED.description,
			company_name = EXCLUDED.company_name, updated_at = now()`,
		j.ID, j.Title, j.Description, e.Title, e.Description, e.Company)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	skills := e.Skills
	if skills == nil {
		skills = []string{}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE jobhub.jobs SET title = $2, description = NULLIF($3, ''), skills = $4::text[],
			company_name_raw = COALESCE(company_name_raw, NULLIF($5, '')), updated_at = now()
		WHERE id = $1::uuid`, j.ID, e.Title, e.Description, skills, e.Company); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// Fail remembers a refused answer, so the same vacancy does not use up the
// quota on every run. The vacancy keeps the text of its source.
func (s Store) Fail(ctx context.Context, j Job, reason error) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO jobhub.job_rewrites AS r (job_id, status, last_error, source_title, source_description)
		VALUES ($1::uuid, 'failed', $4, $2, NULLIF($3, ''))
		ON CONFLICT (job_id) DO UPDATE SET status = 'failed', last_error = EXCLUDED.last_error, updated_at = now(),
			attempts = CASE WHEN r.source_title = EXCLUDED.source_title AND r.source_description IS NOT DISTINCT FROM EXCLUDED.source_description THEN r.attempts + 1 ELSE 1 END,
			source_title = EXCLUDED.source_title, source_description = EXCLUDED.source_description`,
		j.ID, j.Title, j.Description, reason.Error())
	return err
}

// Stats is the result of one run.
type Stats struct {
	Found  int    `json:"found"`
	Edited int    `json:"edited"`
	Failed int    `json:"failed"`
	Stop   string `json:"stopped,omitempty"`
}

// Run edits up to limit vacancies. It pauses between requests and stops early
// when the model has no quota left; the next run goes on from there.
func Run(ctx context.Context, s Store, m Model, limit int, pause time.Duration, logger *slog.Logger) (Stats, error) {
	var st Stats
	jobs, err := s.Pending(ctx, limit)
	if err != nil {
		return st, fmt.Errorf("load vacancies: %w", err)
	}
	st.Found = len(jobs)
	asked, down := false, 0
	ask := func(batch []Job, note string) ([]Edited, []error, error) {
		if asked {
			select {
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			case <-time.After(pause):
			}
		}
		asked = true
		return Edit(ctx, m, batch, note)
	}
	for _, batch := range Batches(jobs) {
		edited, errs, err := ask(batch, "")
		if err != nil {
			down++
			if errors.Is(err, assistant.ErrQuota) || ctx.Err() != nil || down == 3 {
				st.Stop = err.Error()
				return st, nil
			}
			logger.Warn("batch skipped", "error", err)
			continue
		}
		down = 0
		for i, j := range batch {
			e, bad := edited[i], errs[i]
			if bad != nil { // one more try, alone and with the reason
				one, again, err := ask([]Job{j}, bad.Error())
				if err != nil {
					logger.Warn("retry skipped", "job", j.ID, "error", err)
					if errors.Is(err, assistant.ErrQuota) {
						st.Stop = err.Error()
						return st, nil
					}
					continue
				}
				e, bad = one[0], again[0]
			}
			if bad != nil {
				st.Failed++
				logger.Warn("answer refused", "job", j.ID, "reason", bad)
				if err := s.Fail(ctx, j, bad); err != nil {
					return st, err
				}
				continue
			}
			saved, err := s.Save(ctx, j, e)
			if err != nil {
				return st, fmt.Errorf("save %s: %w", j.ID, err)
			}
			if saved {
				st.Edited++
			}
		}
	}
	return st, nil
}
