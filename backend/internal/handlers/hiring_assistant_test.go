package handlers

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"jobhub-ai/backend/internal/assistant"
	"jobhub-ai/backend/internal/auth"
	"jobhub-ai/backend/internal/candidates"
)

func TestHiringChatRefusesOtherRolesAndForeignVacancies(t *testing.T) {
	const body = `{"job_id":"11111111-1111-4111-8111-111111111111","language":"ru","instruction":"Кто подходит?"}`
	for _, tc := range []struct {
		name, role, body string
		err              error
		want             int
	}{
		{"job seeker", auth.RoleJobSeeker, body, nil, http.StatusForbidden},
		{"no vacancy", auth.RoleEmployer, strings.Replace(body, "11111111-1111-4111-8111-111111111111", "", 1), nil, http.StatusBadRequest},
		{"another company", auth.RoleEmployer, body, candidates.ErrNotFound, http.StatusNotFound},
		{"nobody applied", auth.RoleEmployer, body, nil, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			router := gin.New()
			authService := &authStub{session: auth.Session{User: auth.User{ID: "22222222-2222-4222-8222-222222222222", Role: tc.role, Status: auth.StatusActive}}}
			people := candidates.NewService(&candidateStoreStub{err: tc.err}, candidateFilesStub{})
			service := &assistant.Service{Files: assistant.NewGemini("test", "")}
			RegisterHiringRoutes(router, service, nil, people, authService, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173")
			if res := candidateMutation(router, http.MethodPost, "/api/v1/employer/assistant", tc.body); res.Code != tc.want {
				t.Fatalf("want %d got %d: %s", tc.want, res.Code, res.Body.String())
			}
		})
	}
}

func TestHiringQueueSkipsDecidedAndPutsNewestStageFirst(t *testing.T) {
	now := time.Now()
	items := []candidates.Application{
		{ID: "interview", Status: "interview", CreatedAt: now.Add(-9 * time.Hour)},
		{ID: "fresh", Status: "sent", CreatedAt: now},
		{ID: "old", Status: "viewed", CreatedAt: now.Add(-time.Hour)},
		{ID: "rejected", Status: "rejected"}, {ID: "withdrawn", Status: "withdrawn"}, {ID: "offer", Status: "offer"},
		{ID: "seen", Status: "sent"},
	}
	var ids []string
	for _, item := range hiringQueue(items, []string{"seen"}) {
		ids = append(ids, item.ID)
	}
	if got := strings.Join(ids, ","); got != "old,fresh,interview" {
		t.Fatalf("queue = %s", got)
	}
}
