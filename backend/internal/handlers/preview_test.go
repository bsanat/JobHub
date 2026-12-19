package handlers

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"jobhub-ai/backend/internal/jobs"
)

type previewReader struct{ jobs.Reader }

func (previewReader) Get(_ context.Context, id string) (jobs.Job, error) {
	if id != "1" {
		return jobs.Job{}, jobs.ErrNotFound
	}
	return jobs.Job{ID: "1", Title: `QA "senior" <script>`, CompanyName: "Acme", Location: "Алматы", SalaryRaw: "500 000 ₸", SalaryVisible: true, Description: "Ищем.\n\n## Требования\n\n- Опыт"}, nil
}

func TestJobPreview(t *testing.T) {
	router := gin.New()
	router.GET("/jobs/:id", JobPreview(previewReader{}, "https://jobhub.kz", slog.New(slog.NewTextHandler(io.Discard, nil))))
	get := func(path string) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		return res
	}
	res := get("/jobs/1")
	body := res.Body.String()
	for _, want := range []string{`og:title" content="QA &#34;senior&#34; &lt;script&gt; — Acme"`, `Алматы · 500 000 ₸ · Ищем. Требования Опыт`, `og:url" content="https://jobhub.kz/jobs/1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in %s", want, body)
		}
	}
	if res.Code != 200 || strings.Contains(body, "<script>") || res.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("%d %v", res.Code, res.Header())
	}
	if res := get("/jobs/2"); res.Code != 404 || !strings.Contains(res.Body.String(), "Вакансии в Казахстане") {
		t.Errorf("missing job: %d", res.Code)
	}
}
