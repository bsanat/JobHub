// Command telegram-notify sends one round of new vacancies to people
// registered in the Telegram bot. Run it right after each import.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"jobhub-ai/backend/internal/database"
	"jobhub-ai/backend/internal/providers/telegram"
	"jobhub-ai/backend/internal/tgbot"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	token := strings.TrimSpace(os.Getenv("TELEGRAM_ALERTS_BOT_TOKEN"))
	base := strings.TrimRight(os.Getenv("JOBHUB_PUBLIC_BASE_URL"), "/")
	if token == "" || base == "" {
		fmt.Fprintln(os.Stderr, "telegram-notify: TELEGRAM_ALERTS_BOT_TOKEN and JOBHUB_PUBLIC_BASE_URL are required")
		os.Exit(1)
	}
	client, err := telegram.NewClient(token, &http.Client{Timeout: 20 * time.Second})
	if err != nil {
		fmt.Fprintln(os.Stderr, "telegram-notify: invalid bot token")
		os.Exit(1)
	}
	mode := os.Getenv("PGX_QUERY_EXEC_MODE")
	if mode == "" {
		mode = "cache_statement"
	}
	pool, err := database.Connect(ctx, os.Getenv("DATABASE_URL"), mode)
	if err != nil {
		fmt.Fprintln(os.Stderr, "telegram-notify: cannot connect to database")
		os.Exit(1)
	}
	defer pool.Close()
	bot := &tgbot.Bot{Store: tgbot.NewStore(pool, os.Getenv("APP_ENV") == "production"), Telegram: client, BaseURL: base, Logger: logger}
	sent, err := bot.Notify(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "telegram-notify:", err)
		os.Exit(1)
	}
	fmt.Printf("{\"notified\":%d}\n", sent)
}
