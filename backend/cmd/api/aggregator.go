package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"jobhub-ai/backend/internal/aggregate"
)

// startAggregator collects new vacancies from every configured source on a
// timer, so the site fills itself without a manual import.
// AGGREGATE_CONFIG names the sources file; AGGREGATE_INTERVAL (e.g. 2h) the period.
func startAggregator(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, afterRun func(context.Context)) error {
	path := strings.TrimSpace(os.Getenv("AGGREGATE_CONFIG"))
	if path == "" {
		return nil
	}
	if os.Getenv("VERCEL") == "1" {
		logger.Warn("vacancy aggregator disabled in Vercel API; run cmd/aggregate from a scheduled worker")
		return nil
	}
	interval := 2 * time.Hour
	if raw := strings.TrimSpace(os.Getenv("AGGREGATE_INTERVAL")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < 15*time.Minute {
			return fmt.Errorf("AGGREGATE_INTERVAL must be a duration of at least 15m")
		}
		interval = d
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("AGGREGATE_CONFIG file is not readable")
	}
	go func() {
		// Let the API finish starting before the first, network-heavy run.
		timer := time.NewTimer(time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			runCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
			started := time.Now()
			result, err := aggregate.Ingest(runCtx, pool, path, "", os.Getenv, logger)
			cancel()
			if err != nil {
				logger.Error("vacancy aggregation failed", "error", err)
			} else {
				logger.Info("vacancy aggregation finished", "duration", time.Since(started).Round(time.Second).String(), "sources", len(result["sources"].([]map[string]any)), "dedupe", result["dedupe"])
			}
			if afterRun != nil {
				afterRun(ctx)
			}
			timer.Reset(interval)
		}
	}()
	logger.Info("vacancy aggregator scheduled", "interval", interval.String())
	return nil
}
