// Command threads-publisher posts new vacancies to the JobHub Threads account.
//
//	go run ./cmd/threads-publisher           # post one batch
//	go run ./cmd/threads-publisher --preview 3  # print the next posts, change nothing
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"jobhub-ai/backend/internal/config"
	"jobhub-ai/backend/internal/database"
	"jobhub-ai/backend/internal/threadspublisher"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("Threads publisher stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	preview := flag.Int("preview", 0, "print the next N posts without posting or changing anything")
	flag.Parse()

	appConfig, err := config.Load()
	if err != nil {
		return err
	}
	links := threadspublisher.Links{
		SiteURL:    strings.TrimRight(os.Getenv("JOBHUB_PUBLIC_BASE_URL"), "/"),
		ChannelURL: strings.TrimSpace(os.Getenv("THREADS_TELEGRAM_CHANNEL_URL")),
	}
	if !httpsURL(links.SiteURL, "") {
		return errors.New("JOBHUB_PUBLIC_BASE_URL must be an https URL")
	}
	if links.ChannelURL != "" && !httpsURL(links.ChannelURL, "t.me") {
		return errors.New("THREADS_TELEGRAM_CHANNEL_URL must be an https://t.me/ link")
	}
	if *preview <= 0 && os.Getenv("THREADS_PUBLISHER_ENABLED") != "true" {
		return errors.New("set THREADS_PUBLISHER_ENABLED=true or pass --preview")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	pool, err := database.Connect(startup, appConfig.DatabaseURL, appConfig.PGXQueryExecMode)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()
	store := &threadspublisher.PGStore{Pool: pool}

	if *preview > 0 {
		items, err := store.Preview(ctx, *preview)
		if err != nil {
			return err
		}
		for _, item := range items {
			text := threadspublisher.FormatPost(item, links)
			fmt.Printf("----- %s (%d/%d)\n%s\n--- полный текст: %d символов\n--- комментарий:\n%s\n\n", item.ID, threadspublisher.Length(text), threadspublisher.MaxPostLength, text,
				len([]rune(threadspublisher.FormatAttachment(item))), threadspublisher.FormatReply(item, links))
		}
		fmt.Printf("%d vacancies ready to post\n", len(items))
		return nil
	}

	batch := 1
	if raw := os.Getenv("THREADS_BATCH"); raw != "" {
		if batch, err = strconv.Atoi(raw); err != nil || batch < 1 || batch > 10 {
			return errors.New("THREADS_BATCH must be 1-10")
		}
	}
	topic := os.Getenv("THREADS_TOPIC_TAG")
	if topic == "" {
		topic = "Вакансии"
	}
	publisher := &threadspublisher.Publisher{
		API:   threadspublisher.NewClient(),
		Store: store,
		Config: threadspublisher.Config{
			Links:    links,
			TopicTag: topic,
			Batch:    batch,
			EnvToken: strings.TrimSpace(os.Getenv("THREADS_ACCESS_TOKEN")),
		},
		Logger: logger,
	}
	result, err := publisher.RunOnce(ctx)
	logger.Info("Threads publisher run finished", "account", result.Account, "sent", result.Sent, "failed", result.Failed, "unknown", result.Unknown)
	return err
}

func httpsURL(raw, host string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
		return false
	}
	return host == "" || parsed.Hostname() == host
}
