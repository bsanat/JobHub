package handlers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"jobhub-ai/backend/internal/auth"
	"jobhub-ai/backend/internal/turnstile"
	"strconv"
)

type authStub struct {
	session       auth.Session
	token         string
	err           error
	csrfErr       error
	loggedOut     bool
	registerInput auth.RegisterInput
}

func (s *authStub) Register(_ context.Context, input auth.RegisterInput) (auth.Session, string, error) {
	s.registerInput = input
	return s.session, s.token, s.err
}
func (s *authStub) Login(context.Context, auth.LoginInput) (auth.Session, string, error) {
	return s.session, s.token, s.err
}
func (s *authStub) LoginWithOAuth(context.Context, auth.OAuthLoginInput) (auth.Session, string, error) {
	return s.session, s.token, s.err
}
func (s *authStub) Authenticate(context.Context, string) (auth.Session, error) {
	return s.session, s.err
}
func (s *authStub) ValidateCSRF(context.Context, string, string) error { return s.csrfErr }
func (s *authStub) Logout(context.Context, string) error {
	s.loggedOut = true
	return s.err
}
func (s *authStub) CreateAdmin(context.Context, auth.AdminInput) (auth.User, error) {
	return auth.User{}, nil
}

func TestAuthRegisterSetsHttpOnlyCookie(t *testing.T) {
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	stub := &authStub{token: "opaque-token", session: auth.Session{
		User:      auth.User{ID: "user-id", FullName: "Aigerim", Email: "a@example.com", Role: auth.RoleJobSeeker, Status: auth.StatusActive},
		CSRFToken: "csrf", ExpiresAt: now.Add(time.Hour),
	}}
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", stub, "development")
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"full_name":"Aigerim","email":"a@example.com","password":"verysecure1","role":"job_seeker","email_verification_token":"verified-token"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5173")
	router.ServeHTTP(res, req)
	if res.Code != http.StatusCreated || !strings.Contains(res.Body.String(), `"csrf_token":"csrf"`) {
		t.Fatalf("unexpected response: %d %s", res.Code, res.Body.String())
	}
	cookie := res.Result().Cookies()[0]
	if cookie.Name != auth.SessionCookieName || !cookie.HttpOnly || cookie.Value != "opaque-token" {
		t.Fatalf("unexpected cookie: %#v", cookie)
	}
	if stub.registerInput.EmailVerificationToken != "verified-token" {
		t.Fatalf("verification token was not passed to auth service")
	}
}

func TestAuthRejectsAdminRegistrationAndDuplicateEmail(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"admin", auth.ErrForbidden, http.StatusForbidden},
		{"duplicate", auth.ErrDuplicateEmail, http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", &authStub{err: tc.err}, "development")
			res := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"full_name":"Admin","email":"a@example.com","password":"verysecure1","role":"admin"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "http://localhost:5173")
			router.ServeHTTP(res, req)
			if res.Code != tc.want {
				t.Fatalf("expected %d, got %d %s", tc.want, res.Code, res.Body.String())
			}
		})
	}
}

func TestAuthMeAndLogout(t *testing.T) {
	stub := &authStub{session: auth.Session{User: auth.User{ID: "u", Role: auth.RoleEmployer, Status: auth.StatusActive}, CSRFToken: "csrf", ExpiresAt: time.Now().Add(time.Hour)}}
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", stub, "development")

	me := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "token"})
	req.AddCookie(&http.Cookie{Name: auth.CSRFCookieName, Value: "csrf"})
	router.ServeHTTP(me, req)
	if me.Code != http.StatusOK {
		t.Fatalf("me failed: %d %s", me.Code, me.Body.String())
	}

	logout := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set(auth.CSRFHeaderName, "csrf")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "token"})
	router.ServeHTTP(logout, req)
	if logout.Code != http.StatusNoContent || !stub.loggedOut {
		t.Fatalf("logout failed: %d", logout.Code)
	}
}

func TestAuthLogoutRejectsMissingCSRF(t *testing.T) {
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", &authStub{csrfErr: auth.ErrForbidden}, "development")
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "token"})
	router.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("expected csrf failure, got %d", res.Code)
	}
}

func TestAuthMeWithoutSessionReturns401(t *testing.T) {
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", &authStub{err: auth.ErrInvalidSession}, "development")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", res.Code)
	}
}

func TestAuthCrossOriginMutationRejected(t *testing.T) {
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", &authStub{}, "development")
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{}`))
	req.Header.Set("Origin", "https://evil.example")
	router.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden origin, got %d", res.Code)
	}
}

func TestProtectedRoleEndpointRejectsWrongRole(t *testing.T) {
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", &authStub{session: auth.Session{User: auth.User{Role: auth.RoleJobSeeker}}}, "development")
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/employer/me", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "token"})
	router.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden, got %d", res.Code)
	}
}

func TestAuthLoginInvalidCredentialsGeneric(t *testing.T) {
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", &authStub{err: auth.ErrInvalidCredentials}, "development")
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"a@example.com","password":"wrong"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5173")
	router.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized || !strings.Contains(res.Body.String(), "INVALID_CREDENTIALS") || strings.Contains(res.Body.String(), "not found") {
		t.Fatalf("unexpected response: %d %s", res.Code, res.Body.String())
	}
}

func TestAuthGoogleOAuthSetsSessionCookie(t *testing.T) {
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	stub := &authStub{token: "oauth-token", session: auth.Session{
		User:      auth.User{ID: "user-id", FullName: "Aigerim", Email: "a@example.com", Role: auth.RoleJobSeeker, Status: auth.StatusActive},
		CSRFToken: "csrf", ExpiresAt: now.Add(time.Hour),
	}}
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", stub, "development")
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/oauth/google", strings.NewReader(`{"access_token":"supabase-token"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5173")
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"csrf_token":"csrf"`) {
		t.Fatalf("unexpected response: %d %s", res.Code, res.Body.String())
	}
	cookie := res.Result().Cookies()[0]
	if cookie.Name != auth.SessionCookieName || !cookie.HttpOnly || cookie.Value != "oauth-token" {
		t.Fatalf("unexpected cookie: %#v", cookie)
	}
}

var _ auth.Service = (*authStub)(nil)
var _ = errors.Is

func TestAuthLoginLimitsGuessesPerEmail(t *testing.T) {
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", &authStub{err: auth.ErrInvalidCredentials}, "development")
	login := func(email string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"`+email+`","password":"guess"}`))
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	for i := 0; i < 10; i++ {
		if rec := login("Victim@Example.com"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i+1, rec.Code)
		}
	}
	rec := login("victim@example.com")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("11th attempt: %d %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := login("someone@example.com"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("other email blocked: %d", rec.Code)
	}
}

func TestAuthRegisterRejectsHoneypot(t *testing.T) {
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", &authStub{}, "development")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"full_name":"Bot","email":"bot@example.com","password":"password12345","role":"job_seeker","website":"http://spam"}`))
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestAuthLoginNeedsCaptchaWhenOn(t *testing.T) {
	cf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		_, _ = w.Write([]byte(`{"success":` + strconv.FormatBool(r.Form.Get("response") == "solved") + `}`))
	}))
	defer cf.Close()
	router := NewRouter(checker{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "http://localhost:5173", &authStub{err: auth.ErrInvalidCredentials}, "development", turnstile.New("site-key", "secret", cf.URL))
	login := func(token string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"a@example.com","password":"x","captcha_token":"`+token+`"}`))
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := login(""); code != http.StatusBadRequest {
		t.Fatalf("no token: %d", code)
	}
	if code := login("solved"); code != http.StatusUnauthorized {
		t.Fatalf("solved token should reach the password check: %d", code)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/captcha", nil))
	if !strings.Contains(rec.Body.String(), `"site_key":"site-key"`) {
		t.Fatalf("captcha config = %s", rec.Body.String())
	}
}
