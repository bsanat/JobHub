package tgbot

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"jobhub-ai/backend/internal/database"
)

func TestPGStore(t *testing.T) {
	databaseURL := os.Getenv("TELEGRAM_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TELEGRAM_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, databaseURL, "cache_statement")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const chat = -987654321 // never a real private chat
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM jobhub.telegram_subscribers WHERE chat_id = $1`, chat) })
	store := NewStore(pool, false)
	s, err := store.Register(ctx, Subscriber{ChatID: chat, UserID: 1, Username: "test", FirstName: "Test", Language: "kk"})
	if err != nil || s.Status != "active" || s.Language != "kk" {
		t.Fatalf("Register = %+v, %v", s, err)
	}
	s, _ = store.ToggleCategory(ctx, chat, "it")
	s, _ = store.ToggleCategory(ctx, chat, "sales")
	s, err = store.ToggleCategory(ctx, chat, "it")
	if err != nil || !slices.Equal(s.Categories, []string{"sales"}) {
		t.Fatalf("toggle = %+v, %v", s.Categories, err)
	}
	if s, err = store.SetCity(ctx, chat, "almaty"); err != nil || s.CityID != "almaty" {
		t.Fatalf("SetCity = %+v, %v", s, err)
	}
	if stopped, err := store.Stop(ctx, chat); err != nil || !stopped {
		t.Fatalf("Stop = %v, %v", stopped, err)
	}
	s, err = store.Register(ctx, Subscriber{ChatID: chat, UserID: 1, Language: "ru"})
	if err != nil || s.Status != "active" || !slices.Equal(s.Categories, []string{"sales"}) {
		t.Fatalf("re-register keeps choices: %+v, %v", s, err)
	}
	now := time.Now()
	if err := store.MarkNotified(ctx, chat, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.NewJobs(ctx, now.Add(-30*24*time.Hour), now, 5); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, 1); err != ErrNotFound {
		t.Fatalf("missing chat = %v", err)
	}
}
