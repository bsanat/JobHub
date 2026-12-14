package handlers

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"jobhub-ai/backend/internal/admin"
	"jobhub-ai/backend/internal/auth"
)

type adminStoreStub struct {
	calls  int
	status string
}

func (s *adminStoreStub) ListModerationJobs(context.Context, string) ([]admin.Job, error) {
	return nil, nil
}
func (s *adminStoreStub) ListModerationCompanies(context.Context) ([]admin.Company, error) {
	return nil, nil
}
func (s *adminStoreStub) ListAuditEvents(context.Context) ([]admin.AuditEvent, error) {
	return nil, nil
}
func (s *adminStoreStub) SetJobModeration(_ context.Context, _, _, status, _ string) error {
	s.calls++
	s.status = status
	return nil
}
func (s *adminStoreStub) SetCompanyStatus(_ context.Context, _, _, status, _ string) error {
	s.calls++
	s.status = status
	return nil
}

func adminRouter(role string, store *adminStoreStub) http.Handler {
	service := &authStub{session: auth.Session{User: auth.User{ID: "11111111-1111-4111-8111-111111111111", Role: role, Status: auth.StatusActive}}}
	return NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", store, service)
}

func TestAdminModerationRoutes(t *testing.T) {
	jobPath := "/api/v1/admin/jobs/22222222-2222-4222-8222-222222222222/moderation"
	for _, tc := range []struct {
		name, role, path, body string
		want, calls            int
	}{
		{"admin rejects job", auth.RoleAdmin, jobPath, `{"status":"rejected","reason":"spam"}`, http.StatusOK, 1},
		{"employer forbidden", auth.RoleEmployer, jobPath, `{"status":"approved"}`, http.StatusForbidden, 0},
		{"unknown status", auth.RoleAdmin, jobPath, `{"status":"deleted"}`, http.StatusBadRequest, 0},
		{"malformed id", auth.RoleAdmin, "/api/v1/admin/jobs/nope/moderation", `{"status":"approved"}`, http.StatusNotFound, 0},
		{"company cannot be set inactive", auth.RoleAdmin, "/api/v1/admin/companies/22222222-2222-4222-8222-222222222222/status", `{"status":"inactive"}`, http.StatusBadRequest, 0},
		{"admin suspends company", auth.RoleAdmin, "/api/v1/admin/companies/22222222-2222-4222-8222-222222222222/status", `{"status":"suspended"}`, http.StatusOK, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &adminStoreStub{}
			res := performEmployerMutation(adminRouter(tc.role, store), http.MethodPatch, tc.path, tc.body)
			if res.Code != tc.want || store.calls != tc.calls {
				t.Fatalf("got status %d calls %d, want %d/%d: %s", res.Code, store.calls, tc.want, tc.calls, res.Body.String())
			}
		})
	}
}
