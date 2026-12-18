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
	const chat = -987654321 // never a real private chat
	clean := func() { _, _ = pool.Exec(ctx, `DELETE FROM jobhub.telegram_subscribers WHERE chat_id = $1`, chat) }
	clean() // a crashed earlier run may have left the row
	t.Cleanup(func() { clean(); pool.Close() })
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
	var companyID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM jobhub.companies LIMIT 1`).Scan(&companyID); err == nil {
		if s, err = store.FollowCompany(ctx, chat, companyID); err != nil || !slices.Equal(s.Companies, []string{companyID}) {
			t.Fatalf("FollowCompany = %+v, %v", s.Companies, err)
		}
		if s, err = store.ToggleCompany(ctx, chat, companyID); err != nil || len(s.Companies) != 0 {
			t.Fatalf("ToggleCompany = %+v, %v", s.Companies, err)
		}
		if _, err := store.TopCompanies(ctx, 5); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.FollowCompany(ctx, chat, "00000000-0000-0000-0000-000000000000"); err != ErrNotFound {
		t.Fatalf("unknown company = %v", err)
	}
	if s, _ = store.ClearCategories(ctx, chat); !slices.Equal(s.Categories, []string{"all"}) {
		t.Fatalf("all categories = %v", s.Categories)
	}
	if s, _ = store.ToggleCategory(ctx, chat, "it"); !slices.Equal(s.Categories, []string{"it"}) {
		t.Fatalf("picking a category drops all = %v", s.Categories)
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
