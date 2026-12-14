// Command job-alerts sends one round of daily job alert digests. Use it from
// cron where the API cannot run a background worker (Vercel).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"jobhub-ai/backend/internal/alerts"
	"jobhub-ai/backend/internal/database"
	"jobhub-ai/backend/internal/growth"
	"jobhub-ai/backend/internal/mailer"
	"jobhub-ai/backend/internal/providers/telegram"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	mode := os.Getenv("PGX_QUERY_EXEC_MODE")
	if mode == "" {
		mode = "cache_statement"
	}
	pool, err := database.Connect(ctx, os.Getenv("DATABASE_URL"), mode)
	if err != nil {
		fmt.Fprintln(os.Stderr, "job-alerts: cannot connect to database")
		os.Exit(1)
	}
	defer pool.Close()
	worker := &alerts.Worker{Store: growth.NewStore(pool, os.Getenv("APP_ENV") == "production"), Mail: mailer.FromEnv(logger),
		BaseURL: strings.TrimRight(os.Getenv("JOBHUB_PUBLIC_BASE_URL"), "/"), Logger: logger, SendHour: 0}
	if token := strings.TrimSpace(os.Getenv("TELEGRAM_ALERTS_BOT_TOKEN")); token != "" {
		bot, err := telegram.NewClient(token, &http.Client{Timeout: 20 * time.Second})
		if err != nil {
			fmt.Fprintln(os.Stderr, "job-alerts: invalid bot token")
			os.Exit(1)
		}
		worker.Bot = bot
	}
	sent, err := worker.SendDue(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "job-alerts:", err)
		os.Exit(1)
	}
	fmt.Printf("{\"sent\":%d}\n", sent)
}
