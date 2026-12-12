package smartrecruiters

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCollect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"totalFound":1,"content":[{"id":"744","name":"Sales Manager","releasedDate":"2026-12-01T10:00:00.000Z","location":{"city":"Almaty","country":"kz"},"company":{"name":"Acme KZ"},"typeOfEmployment":{"label":"Full-time"},"function":{"label":"Sales"}}]}`))
	}))
	defer srv.Close()
	res, err := NewClient("AcmeKZ", "Acme", srv.Client()).WithBaseURL(srv.URL).Collect(context.Background())
	if err != nil || len(res.Items) != 1 || !res.Complete {
		t.Fatalf("%v %+v", err, res)
	}
	if it := res.Items[0]; it.SourceURL != "https://jobs.smartrecruiters.com/AcmeKZ/744" || it.CanonicalCityID != "almaty" || it.CompanyNameRaw != "Acme KZ" {
		t.Fatalf("%+v", it)
	}
}
