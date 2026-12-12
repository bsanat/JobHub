package handlers

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"jobhub-ai/backend/internal/auth"
	"jobhub-ai/backend/internal/growth"
	"jobhub-ai/backend/internal/mailer"
)

type growthStub struct {
	alerts   []growth.AlertInput
	reports  int
	resolved string
	promo    int
}

func (s *growthStub) CreateAlert(_ context.Context, in growth.AlertInput) (growth.Alert, error) {
	s.alerts = append(s.alerts, in)
	return growth.Alert{Channel: in.Channel, StartCode: "abcdefghij", Language: in.Language, Email: in.Email}, nil
}
func (s *growthStub) ConfirmEmail(context.Context, string) (growth.Alert, error) {
	return growth.Alert{}, growth.ErrNotFound
}
func (s *growthStub) Unsubscribe(context.Context, string) error { return nil }
func (s *growthStub) CreateReport(context.Context, string, string, string, string) error {
	s.reports++
	return nil
}
func (s *growthStub) ListOpenReports(context.Context) ([]growth.ReportGroup, error) { return nil, nil }
func (s *growthStub) ResolveReports(_ context.Context, _, _, r string) error {
	s.resolved = r
	return nil
}
func (s *growthStub) RecordEvent(context.Context, string, string) error { return nil }
func (s *growthStub) CompanyStats(context.Context, string) ([]growth.JobStat, error) {
	return nil, nil
}
func (s *growthStub) RecordExternalApply(context.Context, string, string) error { return nil }
func (s *growthStub) ListExternalApplies(context.Context, string) ([]growth.ExternalApply, error) {
	return nil, nil
}
func (s *growthStub) SetPromotion(_ context.Context, _, _ string, days int) error {
	s.promo = days
	return nil
}
func (s *growthStub) StartClaim(context.Context, string, string, string) (string, error) {
	return "", growth.ErrDomain
}
func (s *growthStub) VerifyClaim(context.Context, string, string, string) error { return nil }
func (s *growthStub) SourceHealth(context.Context) ([]growth.SourceHealth, error) {
	return nil, nil
}
func (s *growthStub) SitemapJobs(context.Context, int) ([]growth.SitemapJob, error) {
	return []growth.SitemapJob{{ID: "j1", UpdatedAt: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)}}, nil
}

func growthRouter(role string, store *growthStub, bot string) http.Handler {
	service := &authStub{session: auth.Session{User: auth.User{ID: "11111111-1111-4111-8111-111111111111", Role: role, Status: auth.StatusActive}, Company: &auth.Company{ID: "33333333-3333-4333-8333-333333333333"}}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	deps := &GrowthDeps{Store: store, Mailer: mailer.FromEnv(logger), BotUsername: bot, BaseURL: "https://jobhub.kz", Salt: "s"}
	return NewRouter(checker{}, logger, "http://localhost:5173", service, deps)
}

func TestAlertRoutes(t *testing.T) {
	store := &growthStub{}
	res := performEmployerMutation(growthRouter("", store, "jobhub_alerts_bot"), http.MethodPost, "/api/v1/alerts", `{"channel":"telegram","query":"  аналитик  данных ","city":"almaty","language":"kk"}`)
	if res.Code != http.StatusCreated || !strings.Contains(res.Body.String(), "https://t.me/jobhub_alerts_bot?start=abcdefghij") || store.alerts[0].Query != "аналитик данных" || store.alerts[0].Language != "kk" {
		t.Fatalf("%d %s %+v", res.Code, res.Body.String(), store.alerts)
	}
	for _, body := range []string{`{"channel":"sms"}`, `{"channel":"telegram","city":"mars"}`, `{"channel":"telegram","query":"<script>"}`, `{"channel":"email","email":"not-an-email"}`} {
		if res := performEmployerMutation(growthRouter("", store, "bot"), http.MethodPost, "/api/v1/alerts", body); res.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, res.Code)
		}
	}
	if res := performEmployerMutation(growthRouter("", store, ""), http.MethodPost, "/api/v1/alerts", `{"channel":"telegram"}`); res.Code != http.StatusServiceUnavailable {
		t.Errorf("telegram without bot: %d", res.Code)
	}
}

func TestReportAndAdminRoutes(t *testing.T) {
	store := &growthStub{}
	job := "/api/v1/jobs/22222222-2222-4222-8222-222222222222"
	if res := performEmployerMutation(growthRouter("", store, ""), http.MethodPost, job+"/reports", `{"reason":"scam","comment":"просят предоплату"}`); res.Code != http.StatusCreated || store.reports != 1 {
		t.Fatalf("report: %d", res.Code)
	}
	if res := performEmployerMutation(growthRouter("", store, ""), http.MethodPost, job+"/reports", `{"reason":"spam"}`); res.Code != http.StatusBadRequest {
		t.Fatalf("bad reason: %d", res.Code)
	}
	if res := performEmployerMutation(growthRouter(auth.RoleEmployer, store, ""), http.MethodPost, "/api/v1/admin/reports/22222222-2222-4222-8222-222222222222", `{"resolution":"hidden"}`); res.Code != http.StatusForbidden {
		t.Fatalf("employer resolved reports: %d", res.Code)
	}
	if res := performEmployerMutation(growthRouter(auth.RoleAdmin, store, ""), http.MethodPost, "/api/v1/admin/reports/22222222-2222-4222-8222-222222222222", `{"resolution":"hidden"}`); res.Code != http.StatusOK || store.resolved != "hidden" {
		t.Fatalf("admin resolve: %d", res.Code)
	}
	if res := performEmployerMutation(growthRouter(auth.RoleAdmin, store, ""), http.MethodPost, job+"/promotion", `{"days":31}`); res.Code != http.StatusNotFound && res.Code != http.StatusBadRequest {
		t.Fatalf("wrong path accepted: %d", res.Code)
	}
	if res := performEmployerMutation(growthRouter(auth.RoleAdmin, store, ""), http.MethodPost, "/api/v1/admin/jobs/22222222-2222-4222-8222-222222222222/promotion", `{"days":31}`); res.Code != http.StatusBadRequest {
		t.Fatalf("31 days accepted: %d", res.Code)
	}
	if res := performEmployerMutation(growthRouter(auth.RoleAdmin, store, ""), http.MethodPost, "/api/v1/admin/jobs/22222222-2222-4222-8222-222222222222/promotion", `{"days":7}`); res.Code != http.StatusOK || store.promo != 7 {
		t.Fatalf("promotion: %d", res.Code)
	}
}

func TestSitemapListsCitiesAndJobs(t *testing.T) {
	res := httptest.NewRecorder()
	growthRouter("", &growthStub{}, "").ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
	body := res.Body.String()
	if res.Code != http.StatusOK || !strings.Contains(body, "<loc>https://jobhub.kz/vakansii/almaty</loc>") || !strings.Contains(body, "<loc>https://jobhub.kz/jobs/j1</loc><lastmod>2026-12-12</lastmod>") {
		t.Fatalf("%d %s", res.Code, body)
	}
}
