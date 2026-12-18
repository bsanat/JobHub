// Package ratelimit counts attempts per key in Postgres, so every copy of the
// API sees the same counts.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
	salt string
}

// New keeps counts in the pool's database. salt makes the stored key hashes
// useless outside this site.
func New(pool *pgxpool.Pool, salt string) *Store {
	return &Store{pool: pool, salt: salt}
}

// Hit counts one attempt for key in the current window and says whether it is
// within limit. When it is not, retry is the time until the window ends.
func (s *Store) Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	sum := sha256.Sum256([]byte(s.salt + "|" + key))
	now := time.Now().UTC()
	start := now.Truncate(window)
	var hits int
	err := s.pool.QueryRow(ctx, `INSERT INTO jobhub.rate_limits (key, window_start) VALUES ($1, $2)
		ON CONFLICT (key, window_start) DO UPDATE SET hits = jobhub.rate_limits.hits + 1
		RETURNING hits`, hex.EncodeToString(sum[:]), start).Scan(&hits)
	if err != nil {
		return true, 0, err
	}
	// Old windows are cleared now and then instead of by a separate job.
	if rand.IntN(200) == 0 {
		_, _ = s.pool.Exec(ctx, `DELETE FROM jobhub.rate_limits WHERE window_start < now() - interval '2 days'`)
	}
	return hits <= limit, start.Add(window).Sub(now), nil
}
