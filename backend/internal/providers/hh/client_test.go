package hh

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const fixture = `{"pages":1,"page":0,"items":[
 {"id":"101","name":"Бухгалтер","alternate_url":"https://hh.kz/vacancy/101","published_at":"2026-12-10T09:30:00+0500","area":{"id":"160","name":"Алматы"},
  "employer":{"name":"ТОО Kaspi"},"salary":{"from":400000,"to":600000,"currency":"KZT","gross":false},
  "snippet":{"requirement":"Опыт от <highlighttext>2 лет</highlighttext>","responsibility":"Ведение учёта"},
  "schedule":{"id":"remote","name":"Удалённо"},"employment":{"id":"full","name":"Полная"},"professional_roles":[{"id":"18","name":"Бухгалтер"}]},
 {"id":"102","name":"Архивная","archived":true,"area":{"id":"159","name":"Астана"},"employer":{"name":"X"}}
]}`

func TestCollectNormalizesSearchItems(t *testing.T) {
	var gotUA, gotArea string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotArea = r.Header.Get("HH-User-Agent"), r.URL.Query().Get("area")
		_, _ = w.Write([]byte(fixture))
	}))
	defer srv.Close()
	res, err := NewClient(Config{BaseURL: srv.URL, UserAgent: "JobHubTest/1.0"}, srv.Client()).Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != "JobHubTest/1.0" || gotArea != KazakhstanArea {
		t.Fatalf("headers/params: %q %q", gotUA, gotArea)
	}
	if len(res.Items) != 1 || res.Malformed != 1 {
		t.Fatalf("items=%d malformed=%d", len(res.Items), res.Malformed)
	}
	it := res.Items[0]
	if it.CanonicalCityID != "almaty" || it.SalaryRaw != "400000–600000 ₸" || it.WorkMode != "remote" || it.EmploymentType != "full_time" || it.Description != "Ведение учёта\n\nОпыт от 2 лет" || it.ExternalPublishedAt == nil {
		t.Fatalf("bad item: %+v", it)
	}
}

func TestCollectReportsAccessDenied(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer srv.Close()
	if _, err := NewClient(Config{BaseURL: srv.URL}, srv.Client()).Collect(context.Background()); err == nil || err.Error() != "PROVIDER_ACCESS_DENIED" {
		t.Fatalf("got %v", err)
	}
}
