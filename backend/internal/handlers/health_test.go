package handlers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"jobhub-ai/backend/internal/services"
)

type checker struct{ err error }

func (s checker) Check(context.Context) error { return s.err }

type schemaChecker struct {
	state services.SchemaState
	err   error
}

func (s schemaChecker) Check(context.Context) error                          { return nil }
func (s schemaChecker) Schema(context.Context) (services.SchemaState, error) { return s.state, s.err }

func TestHealthReportsOutdatedSchema(t *testing.T) {
	router := NewRouter(schemaChecker{services.SchemaState{Current: 15, Expected: 20}, services.ErrSchemaOutdated}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest("GET", "/api/v1/health", nil))
	if res.Code != 503 || !strings.Contains(res.Body.String(), `"code":"SCHEMA_OUTDATED"`) || !strings.Contains(res.Body.String(), `"current":15`) {
		t.Fatalf("%d %s", res.Code, res.Body.String())
	}
	router = NewRouter(schemaChecker{state: services.SchemaState{Current: 20, Expected: 20}}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173")
	res = httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest("GET", "/api/v1/health", nil))
	if res.Code != 200 {
		t.Fatalf("current schema: %d %s", res.Code, res.Body.String())
	}
}
func TestHealth(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		body   string
	}{
		{"healthy", nil, 200, `"database":"up"`},
		{"unavailable", errors.New("private connection details"), 503, `"code":"DATABASE_UNAVAILABLE"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := NewRouter(checker{tc.err}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173")
			req := httptest.NewRequest("GET", "/api/v1/health", nil)
			req.Header.Set("Origin", "http://localhost:5173")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.body) {
				t.Fatalf("unexpected response: %d %s", res.Code, res.Body.String())
			}
			if strings.Contains(res.Body.String(), "private") {
				t.Fatal("internal details exposed")
			}
			if res.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
				t.Fatal("missing CORS header")
			}
		})
	}
}
