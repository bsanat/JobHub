// Command rewrite-jobs puts new imported vacancies into the JobHub format with
// Gemini. Run it after each import.
//
//	go run ./cmd/rewrite-jobs --limit 120
//	go run ./cmd/rewrite-jobs --preview --limit 4  # print, change nothing
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"jobhub-ai/backend/internal/assistant"
	"jobhub-ai/backend/internal/database"
	"jobhub-ai/backend/internal/rewrite"
)

func main() {
	limit := flag.Int("limit", 120, "most vacancies to edit in this run")
	pause := flag.Duration("pause", 5*time.Second, "pause between requests")
	budget := flag.Duration("timeout", 12*time.Minute, "stop after this long")
	preview := flag.Bool("preview", false, "print the edited vacancies and change nothing")
	flag.Parse()
	if err := run(*limit, *pause, *budget, *preview); err != nil {
		fmt.Fprintln(os.Stderr, "rewrite-jobs:", err)
		os.Exit(1)
	}
}

func run(limit int, pause, budget time.Duration, preview bool) error {
	key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if key == "" {
		return fmt.Errorf("GEMINI_API_KEY is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	mode := os.Getenv("PGX_QUERY_EXEC_MODE")
	if mode == "" {
		mode = "cache_statement"
	}
	pool, err := database.Connect(ctx, os.Getenv("DATABASE_URL"), mode)
	if err != nil {
		return fmt.Errorf("cannot connect to database")
	}
	defer pool.Close()
	store := rewrite.Store{Pool: pool}
	model := assistant.NewGemini(key, strings.TrimSpace(os.Getenv("GEMINI_MODEL")))
	model.Client.Timeout = 75 * time.Second // a stuck request must not eat the run
	if !preview {
		stats, err := rewrite.Run(ctx, store, model, limit, pause, slog.New(slog.NewTextHandler(os.Stderr, nil)))
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(stats)
	}
	jobs, err := store.Pending(ctx, limit)
	if err != nil {
		return err
	}
	for _, batch := range rewrite.Batches(jobs) {
		edited, errs, err := rewrite.Edit(ctx, model, batch, "")
		if err != nil {
			fmt.Println("=== запрос не удался:", err)
			continue
		}
		for i, j := range batch {
			fmt.Printf("=== %s\nбыло: %s\n", j.ID, j.Title)
			if errs[i] != nil {
				fmt.Println("отклонено:", errs[i])
				continue
			}
			e := edited[i]
			fmt.Printf("стало: %s | %s | %v | %d → %d\n%s\n\n", e.Title, e.Company, e.Skills, len([]rune(j.Description)), len([]rune(e.Description)), e.Description)
		}
	}
	return nil
}
