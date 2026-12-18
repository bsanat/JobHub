package ratelimit

import (
	"context"
	"os"
	"testing"
	"time"

	"jobhub-ai/backend/internal/database"
)

func TestStoreHit(t *testing.T) {
	databaseURL := os.Getenv("ASSISTANT_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("ASSISTANT_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, databaseURL, "cache_statement")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := New(pool, "test-"+time.Now().String())
	for i := 1; i <= 3; i++ {
		ok, _, err := store.Hit(ctx, "login:a@b.c", 2, time.Minute)
		if err != nil || ok != (i <= 2) {
			t.Fatalf("hit %d: ok = %v, err = %v", i, ok, err)
		}
	}
	if ok, _, _ := store.Hit(ctx, "login:other@b.c", 2, time.Minute); !ok {
		t.Fatal("another key shares the count")
	}
}
