package assistant

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"jobhub-ai/backend/internal/database"
)

func TestPGStoreLimits(t *testing.T) {
	databaseURL := os.Getenv("ASSISTANT_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("ASSISTANT_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, databaseURL, "cache_statement")
	if err != nil {
		t.Fatal(err)
	}
	const email = "assistant-limit-test@example.invalid"
	clean := func() { _, _ = pool.Exec(ctx, `DELETE FROM jobhub.users WHERE normalized_email = $1`, email) }
	clean()
	t.Cleanup(func() { clean(); pool.Close() })
	var userID string
	if err := pool.QueryRow(ctx, `INSERT INTO jobhub.users (full_name, email, normalized_email, password_hash, role)
		VALUES ('Test', $1, $1, 'x', 'job_seeker') RETURNING id::text`, email).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	store := NewStore(pool, false)
	now := time.Now()
	for want := 1; want >= 0; want-- {
		left, err := store.Take(ctx, userID, 2, 100000, now)
		if err != nil || left != want {
			t.Fatalf("take: left = %d, err = %v; want %d", left, err, want)
		}
	}
	if _, err := store.Take(ctx, userID, 2, 100000, now); !errors.Is(err, ErrUserLimit) {
		t.Fatalf("third take err = %v", err)
	}
	if err := store.Release(ctx, userID, now); err != nil {
		t.Fatal(err)
	}
	if left, err := store.Remaining(ctx, userID, 2, now); err != nil || left != 1 {
		t.Fatalf("remaining = %d, err = %v", left, err)
	}
	if _, err := store.Take(ctx, userID, 5, 1, now); !errors.Is(err, ErrSiteLimit) {
		t.Fatalf("site limit err = %v", err)
	}
	if _, err := store.Jobs(ctx, 5); err != nil {
		t.Fatal(err)
	}
}

func TestPGStoreHistory(t *testing.T) {
	databaseURL := os.Getenv("ASSISTANT_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("ASSISTANT_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, databaseURL, "cache_statement")
	if err != nil {
		t.Fatal(err)
	}
	const email = "assistant-history-test@example.invalid"
	clean := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM jobhub.users WHERE normalized_email IN ($1, 'other-'||$1)`, email)
	}
	clean()
	t.Cleanup(func() { clean(); pool.Close() })
	var userID, otherID string
	for _, target := range []struct {
		email string
		id    *string
	}{{email, &userID}, {"other-" + email, &otherID}} {
		if err := pool.QueryRow(ctx, `INSERT INTO jobhub.users (full_name, email, normalized_email, password_hash, role)
			VALUES ('Test', $1, $1, 'x', 'job_seeker') RETURNING id::text`, target.email).Scan(target.id); err != nil {
			t.Fatal(err)
		}
	}
	store := NewStore(pool, false)
	score := 45
	for i := 0; i < historyKeep+2; i++ {
		if err := store.SaveHistory(ctx, userID, HistoryItem{Kind: "resume", Title: "t", Score: &score, Result: []byte(`{"verdict":"v"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	items, err := store.History(ctx, userID)
	if err != nil || len(items) != historyKeep || items[0].Score == nil || *items[0].Score != 45 {
		t.Fatalf("history = %d items, err = %v", len(items), err)
	}
	if _, err := store.HistoryItem(ctx, otherID, items[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user read err = %v", err)
	}
	if err := store.DeleteHistory(ctx, otherID, items[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user delete err = %v", err)
	}
	item, err := store.HistoryItem(ctx, userID, items[0].ID)
	if err != nil || string(item.Result) != `{"verdict": "v"}` {
		t.Fatalf("item = %s, err = %v", item.Result, err)
	}
	if err := store.DeleteHistory(ctx, userID, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.HistoryItem(ctx, userID, "not-a-uuid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bad id err = %v", err)
	}
}
