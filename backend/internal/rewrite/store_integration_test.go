package rewrite

import (
	"os"
	"testing"

	"jobhub-ai/backend/internal/database"
)

// An import writes the source text again on every run. The edited text must
// survive that, and must go away when the source really changes.
func TestRewriteSurvivesImport(t *testing.T) {
	url := os.Getenv("ASSISTANT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("ASSISTANT_TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()
	pool, err := database.Connect(ctx, url, "cache_statement")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `INSERT INTO jobhub.job_sources (source, provider, display_name) VALUES ('rewrite-test','test','test') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		_, _ = pool.Exec(t.Context(), `DELETE FROM jobhub.jobs WHERE source='rewrite-test'`)
		_, _ = pool.Exec(t.Context(), `DELETE FROM jobhub.job_sources WHERE source='rewrite-test'`)
	}
	defer clean()
	j := Job{Title: "инженера в команду", Description: "Ищем инженера"}
	if err := pool.QueryRow(ctx, `INSERT INTO jobhub.jobs (source, external_id, source_url, title, description, description_kind, application_method, source_status, first_seen_at, last_seen_at, last_synced_at, fresh_until)
		VALUES ('rewrite-test','1','https://x.test/1',$1,$2,'full','external','active',now(),now(),now(),now()+interval '1 day') RETURNING id::text`, j.Title, j.Description).Scan(&j.ID); err != nil {
		t.Fatal(err)
	}
	store := Store{Pool: pool}
	if err := store.Fail(ctx, j, os.ErrInvalid); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.Save(ctx, j, Edited{Title: "Инженер", Description: "Текст", Company: "Acme", Skills: []string{"Go"}}); err != nil || !ok {
		t.Fatalf("save = %v, %v", ok, err)
	}
	state := func(step, title, desc, company string, skills int) {
		t.Helper()
		var a, b, c string
		var n int
		if err := pool.QueryRow(ctx, `SELECT title, description, COALESCE(company_name_raw,''), cardinality(skills) FROM jobhub.jobs WHERE id=$1::uuid`, j.ID).Scan(&a, &b, &c, &n); err != nil {
			t.Fatal(err)
		}
		if a != title || b != desc || c != company || n != skills {
			t.Fatalf("%s: %q %q %q %d", step, a, b, c, n)
		}
	}
	state("edited", "Инженер", "Текст", "Acme", 1)
	imported := func(title, desc string) {
		if _, err := pool.Exec(ctx, `UPDATE jobhub.jobs SET title=$2, description=$3, company_name_raw=NULL WHERE id=$1::uuid`, j.ID, title, desc); err != nil {
			t.Fatal(err)
		}
	}
	imported(j.Title, j.Description)
	state("same import", "Инженер", "Текст", "Acme", 1)
	if ok, err := store.Save(ctx, j, Edited{Title: "Другое"}); err != nil || ok {
		t.Fatalf("stale save = %v, %v", ok, err)
	}
	imported("сеньора", "Новый текст")
	state("new text", "сеньора", "Новый текст", "", 0)
}
