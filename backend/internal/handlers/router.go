package handlers

import (
	"github.com/gin-gonic/gin"
	"jobhub-ai/backend/internal/auth"
	"jobhub-ai/backend/internal/candidates"
	"jobhub-ai/backend/internal/companies"
	"jobhub-ai/backend/internal/jobs"
	"jobhub-ai/backend/internal/middleware"
	"jobhub-ai/backend/internal/turnstile"
	"log/slog"
	"net/http"
)

func NewRouter(health HealthChecker, logger *slog.Logger, origin string, extras ...any) *gin.Engine {
	var jobReader jobs.Reader
	var employerJobs jobs.EmployerStore
	var authService auth.Service
	var candidateService *candidates.Service
	var companyStore companies.Store
	var adminStore AdminStore
	var growthDeps *GrowthDeps
	var limits RateLimiter
	var captcha *turnstile.Client
	environment := "development"
	for _, extra := range extras {
		if value, ok := extra.(jobs.Reader); ok {
			jobReader = value
		}
		if value, ok := extra.(jobs.EmployerStore); ok {
			employerJobs = value
		}
		if value, ok := extra.(auth.Service); ok {
			authService = value
		}
		if value, ok := extra.(*candidates.Service); ok {
			candidateService = value
		}
		if value, ok := extra.(*turnstile.Client); ok && value != nil {
			captcha = value
		}
		if value, ok := extra.(RateLimiter); ok {
			limits = value
		}
		if value, ok := extra.(AdminStore); ok {
			adminStore = value
		}
		if value, ok := extra.(*GrowthDeps); ok && value != nil && value.Store != nil {
			growthDeps = value
		}
		if value, ok := extra.(companies.Store); ok {
			companyStore = value
		}
		if value, ok := extra.(string); ok {
			environment = value
		}
	}
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(middleware.HTTP(logger, origin))
	router.Use(gin.CustomRecovery(func(c *gin.Context, recovered any) {
		logger.Error("request panic", "panic", recovered)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "An unexpected error occurred"}})
	}))
	router.GET("/api/v1/health", Health(health, logger))
	if jobReader != nil {
		router.GET("/api/v1/jobs", middleware.PublicCache(publicListCache), ListJobs(jobReader, logger))
		router.GET("/api/v1/jobs/:id", middleware.PublicCache(publicListCache), GetJob(jobReader, logger))
	}
	if authService != nil {
		RegisterAuthRoutes(router, authService, logger, origin, environment, limits, captcha)
		router.GET("/api/v1/employer/me", RequireRole(authService, auth.RoleEmployer), func(c *gin.Context) {
			session := c.MustGet("session").(auth.Session)
			c.JSON(http.StatusOK, gin.H{"user": session.User, "company": session.Company})
		})
		router.GET("/api/v1/admin/me", RequireRole(authService, auth.RoleAdmin), func(c *gin.Context) {
			session := c.MustGet("session").(auth.Session)
			c.JSON(http.StatusOK, gin.H{"user": session.User})
		})
	}
	if authService != nil && employerJobs != nil {
		RegisterEmployerJobRoutes(router, employerJobs, authService, logger, origin)
	}
	if authService != nil && candidateService != nil {
		RegisterCandidateRoutes(router, candidateService, authService, logger, origin)
	}
	if authService != nil && adminStore != nil {
		RegisterAdminRoutes(router, adminStore, authService, logger, origin)
	}
	if companyStore != nil {
		RegisterCompanyRoutes(router, companyStore, authService, logger, origin)
	}
	if growthDeps != nil {
		RegisterGrowthRoutes(router, growthDeps, authService, logger, origin, limits)
		if jobReader != nil {
			router.GET("/jobs/:id", JobPreview(jobReader, growthDeps.BaseURL, logger))
		}
	}
	router.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "NOT_FOUND", "message": "Endpoint not found"}})
	})
	router.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"error": gin.H{"code": "METHOD_NOT_ALLOWED", "message": "Method not allowed"}})
	})
	return router
}

// publicListCache keeps public vacancy and company answers at the CDN for a
// minute and serves a slightly older copy while it refreshes.
const publicListCache = "public, max-age=0, s-maxage=60, stale-while-revalidate=120"
