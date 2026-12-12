package lever

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCollect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v0/postings/acme" {
			t.Errorf("path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"id":"a1","text":"Data Analyst","hostedUrl":"https://jobs.lever.co/acme/a1","createdAt":1765000000000,"categories":{"location":"Astana","commitment":"Full-time","team":"Data"},"descriptionPlain":"Analyse data.","lists":[{"text":"Requirements","content":"<li>SQL</li>"}],"workplaceType":"hybrid"},{"id":"","text":"broken"}]`))
	}))
	defer srv.Close()
	res, err := NewClient("acme", "Acme", srv.Client()).WithBaseURL(srv.URL).Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Malformed != 1 || res.Complete {
		t.Fatalf("%+v", res)
	}
	it := res.Items[0]
	if it.Source != "lever:acme" || it.CanonicalCityID != "astana" || it.WorkMode != "hybrid" || it.DescriptionKind != "full" {
		t.Fatalf("%+v", it)
	}
}
