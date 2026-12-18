package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"jobhub-ai/backend/internal/auth"
	"jobhub-ai/backend/internal/turnstile"
)

type authService interface {
	Register(c *gin.Context, input auth.RegisterInput) (auth.Session, string, error)
}

type authHandler struct {
	service auth.Service
	logger  *slog.Logger
	origin  string
	secure  bool
	// Brute force and bot limits: per IP, and per email for password guessing.
	loginIP, loginEmail, registerIP, oauthIP *limiter
	// captcha is Cloudflare Turnstile on login and registration; nil when off.
	captcha *turnstile.Client
}

type registerRequest struct {
	FullName               string `json:"full_name"`
	Email                  string `json:"email"`
	Password               string `json:"password"`
	Role                   string `json:"role"`
	CompanyName            string `json:"company_name"`
	EmailVerificationToken string `json:"email_verification_token"`
	// Website is a field people never see; bots that fill every input do.
	Website      string `json:"website"`
	CaptchaToken string `json:"captcha_token"`
}

type loginRequest struct {
	Email        string `json:"email"`
	Password     string `json:"password"`
	CaptchaToken string `json:"captcha_token"`
}

type oauthGoogleRequest struct {
	AccessToken string `json:"access_token"`
}

type sessionResponse struct {
	User               auth.User     `json:"user"`
	Company            *auth.Company `json:"company,omitempty"`
	CSRFToken          string        `json:"csrf_token"`
	ExpiresAt          time.Time     `json:"expires_at"`
	OnboardingRequired bool          `json:"onboarding_required"`
}

func RegisterAuthRoutes(router *gin.Engine, service auth.Service, logger *slog.Logger, origin, environment string, limits RateLimiter, captcha *turnstile.Client) {
	h := authHandler{service: service, logger: logger, origin: origin, secure: environment == "production",
		loginIP:    &limiter{name: "login-ip", n: 30, window: 15 * time.Minute, store: limits, logger: logger},
		loginEmail: &limiter{name: "login-email", n: 10, window: 15 * time.Minute, store: limits, logger: logger},
		registerIP: &limiter{name: "register-ip", n: 10, window: time.Hour, store: limits, logger: logger},
		oauthIP:    &limiter{name: "oauth-ip", n: 30, window: 15 * time.Minute, store: limits, logger: logger},
		captcha:    captcha,
	}
	group := router.Group("/api/v1/auth")
	group.POST("/register", h.requireTrustedOrigin(), h.register)
	group.POST("/login", h.requireTrustedOrigin(), h.login)
	group.POST("/oauth/google", h.requireTrustedOrigin(), h.oauthGoogle)
	group.GET("/me", h.me)
	group.GET("/captcha", func(c *gin.Context) {
		siteKey := ""
		if h.captcha != nil {
			siteKey = h.captcha.SiteKey
		}
		c.JSON(http.StatusOK, gin.H{"site_key": siteKey})
	})
	group.POST("/logout", h.requireTrustedOrigin(), h.requireCSRF(), h.logout)
	if onboarding, ok := service.(auth.OnboardingService); ok {
		RegisterOnboardingRoutes(group, h, onboarding)
	}
}

// captchaPassed checks the Turnstile token and answers 400 CAPTCHA_FAILED when
// it is missing or wrong. If Cloudflare cannot be reached the request goes on:
// the attempt limits still hold, and people can still sign in.
func (h authHandler) captchaPassed(c *gin.Context, token string) bool {
	if h.captcha == nil {
		return true
	}
	ok, err := h.captcha.Verify(c.Request.Context(), token, c.ClientIP())
	if err != nil {
		h.logger.Error("captcha check failed", "error", err)
		return true
	}
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "CAPTCHA_FAILED", "message": "Confirm you are not a robot"}})
	}
	return ok
}

func (h authHandler) register(c *gin.Context) {
	if h.registerIP.tooMany(c, c.ClientIP()) {
		return
	}
	var req registerRequest
	if !decodeJSON(c, &req) {
		return
	}
	if !h.captchaPassed(c, req.CaptchaToken) {
		return
	}
	if req.Website != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Registration could not be completed"}})
		return
	}
	session, token, err := h.service.Register(c.Request.Context(), auth.RegisterInput{
		FullName: req.FullName, Email: req.Email, Password: req.Password, Role: req.Role, CompanyName: req.CompanyName,
		EmailVerificationToken: req.EmailVerificationToken,
	})
	if err != nil {
		h.writeAuthError(c, err)
		return
	}
	h.setSessionCookie(c, token, session.ExpiresAt)
	h.setCSRFCookie(c, session.CSRFToken, session.ExpiresAt)
	c.JSON(http.StatusCreated, mapSessionResponse(session))
}

func (h authHandler) login(c *gin.Context) {
	if h.loginIP.tooMany(c, c.ClientIP()) {
		return
	}
	var req loginRequest
	if !decodeJSON(c, &req) {
		return
	}
	if email, err := auth.NormalizeEmail(req.Email); err == nil && h.loginEmail.tooMany(c, email) {
		return
	}
	if !h.captchaPassed(c, req.CaptchaToken) {
		return
	}
	session, token, err := h.service.Login(c.Request.Context(), auth.LoginInput{Email: req.Email, Password: req.Password})
	if err != nil {
		h.writeAuthError(c, err)
		return
	}
	h.setSessionCookie(c, token, session.ExpiresAt)
	h.setCSRFCookie(c, session.CSRFToken, session.ExpiresAt)
	c.JSON(http.StatusOK, mapSessionResponse(session))
}

func (h authHandler) oauthGoogle(c *gin.Context) {
	if h.oauthIP.tooMany(c, c.ClientIP()) {
		return
	}
	var req oauthGoogleRequest
	if !decodeJSON(c, &req) {
		return
	}
	session, token, err := h.service.LoginWithOAuth(c.Request.Context(), auth.OAuthLoginInput{AccessToken: req.AccessToken})
	if err != nil {
		h.writeAuthError(c, err)
		return
	}
	h.setSessionCookie(c, token, session.ExpiresAt)
	h.setCSRFCookie(c, session.CSRFToken, session.ExpiresAt)
	c.JSON(http.StatusOK, mapSessionResponse(session))
}

func (h authHandler) me(c *gin.Context) {
	token, _ := c.Cookie(auth.SessionCookieName)
	session, err := h.service.Authenticate(c.Request.Context(), token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "UNAUTHENTICATED", "message": "Authentication required"}})
		return
	}
	csrf, csrfErr := c.Cookie(auth.CSRFCookieName)
	if csrfErr != nil || h.service.ValidateCSRF(c.Request.Context(), token, csrf) != nil {
		h.clearSessionCookie(c)
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "UNAUTHENTICATED", "message": "Authentication required"}})
		return
	}
	session.CSRFToken = csrf
	c.JSON(http.StatusOK, mapSessionResponse(session))
}

func (h authHandler) logout(c *gin.Context) {
	token, _ := c.Cookie(auth.SessionCookieName)
	if err := h.service.Logout(c.Request.Context(), token); err != nil {
		h.logger.Error("logout failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "AUTH_UNAVAILABLE", "message": "Authentication is temporarily unavailable"}})
		return
	}
	h.clearSessionCookie(c)
	c.Status(http.StatusNoContent)
}

func (h authHandler) requireTrustedOrigin() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && origin != h.origin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN_ORIGIN", "message": "Request origin is not trusted"}})
			return
		}
		c.Next()
	}
}

func (h authHandler) requireCSRF() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := c.Cookie(auth.SessionCookieName)
		if err := h.service.ValidateCSRF(c.Request.Context(), token, c.GetHeader(auth.CSRFHeaderName)); err != nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "CSRF_INVALID", "message": "CSRF token is invalid"}})
			return
		}
		c.Next()
	}
}

func (h authHandler) writeAuthError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, auth.ErrDuplicateEmail):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "EMAIL_ALREADY_EXISTS", "message": "Email is already registered"}})
	case errors.Is(err, auth.ErrInvalidCredentials):
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "INVALID_CREDENTIALS", "message": "Invalid email or password"}})
	case errors.Is(err, auth.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "FORBIDDEN", "message": "Action is not allowed"}})
	case errors.Is(err, auth.ErrSuspended):
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "ACCOUNT_SUSPENDED", "message": "Account is suspended"}})
	case errors.Is(err, auth.ErrOAuthUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "OAUTH_UNAVAILABLE", "message": "Google authentication is temporarily unavailable"}})
	case errors.Is(err, auth.ErrEmailVerificationInvalid):
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "EMAIL_VERIFICATION_INVALID", "message": "Email verification is invalid or expired"}})
	case errors.Is(err, auth.ErrEmailVerificationUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "EMAIL_VERIFICATION_UNAVAILABLE", "message": "Email verification is temporarily unavailable"}})
	default:
		if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "password") {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": err.Error()}})
			return
		}
		h.logger.Error("auth request failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "AUTH_UNAVAILABLE", "message": "Authentication is temporarily unavailable"}})
	}
}

func (h authHandler) setSessionCookie(c *gin.Context, token string, expiresAt time.Time) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: auth.SessionCookieName, Value: token, Path: "/", Expires: expiresAt,
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (h authHandler) setCSRFCookie(c *gin.Context, token string, expiresAt time.Time) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: auth.CSRFCookieName, Value: token, Path: "/", Expires: expiresAt,
		HttpOnly: false, Secure: h.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (h authHandler) clearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: auth.SessionCookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name: auth.CSRFCookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: false, Secure: h.secure, SameSite: http.SameSiteLaxMode,
	})
}

func mapSessionResponse(session auth.Session) sessionResponse {
	return sessionResponse{User: session.User, Company: session.Company, CSRFToken: session.CSRFToken, ExpiresAt: session.ExpiresAt, OnboardingRequired: session.OnboardingRequired}
}
