package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"jobhub-ai/backend/internal/admin"
	"jobhub-ai/backend/internal/auth"
)

// uuidPattern rejects malformed ids before they reach a ::uuid comparison in SQL.
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type AdminStore interface {
	ListModerationJobs(ctx context.Context, status string) ([]admin.Job, error)
	ListModerationCompanies(ctx context.Context) ([]admin.Company, error)
	SetJobModeration(ctx context.Context, adminID, jobID, status, reason string) error
	SetCompanyStatus(ctx context.Context, adminID, companyID, status, reason string) error
	ListAuditEvents(ctx context.Context) ([]admin.AuditEvent, error)
}

type adminChangeRequest struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func RegisterAdminRoutes(router *gin.Engine, store AdminStore, authService auth.Service, logger *slog.Logger, origin string) {
	read := []gin.HandlerFunc{RequireRole(authService, auth.RoleAdmin)}
	write := []gin.HandlerFunc{RequireTrustedOrigin(origin), RequireRole(authService, auth.RoleAdmin), RequireCSRF(authService)}
	router.GET("/api/v1/admin/jobs", append(read, func(c *gin.Context) {
		status := c.Query("moderation_status")
		if status != "" && !oneOf(status, "pending", "approved", "rejected") {
			adminValidationError(c, "Moderation status is invalid")
			return
		}
		items, err := store.ListModerationJobs(c.Request.Context(), status)
		adminRespond(c, logger, items, err)
	})...)
	router.GET("/api/v1/admin/companies", append(read, func(c *gin.Context) {
		items, err := store.ListModerationCompanies(c.Request.Context())
		adminRespond(c, logger, items, err)
	})...)
	router.GET("/api/v1/admin/audit-events", append(read, func(c *gin.Context) {
		items, err := store.ListAuditEvents(c.Request.Context())
		adminRespond(c, logger, items, err)
	})...)
	router.PATCH("/api/v1/admin/jobs/:id/moderation", append(write, adminChange(logger, []string{"pending", "approved", "rejected"}, store.SetJobModeration))...)
	router.PATCH("/api/v1/admin/companies/:id/status", append(write, adminChange(logger, []string{"active", "suspended"}, store.SetCompanyStatus))...)
}

func adminChange(logger *slog.Logger, allowed []string, apply func(ctx context.Context, adminID, targetID, status, reason string) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		var request adminChangeRequest
		if !decodeJSON(c, &request) {
			return
		}
		request.Reason = strings.TrimSpace(request.Reason)
		if !oneOf(request.Status, allowed...) || utf8.RuneCountInString(request.Reason) > 1000 {
			adminValidationError(c, "Status or reason is invalid")
			return
		}
		if !uuidPattern.MatchString(c.Param("id")) {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "NOT_FOUND", "message": "Not found"}})
			return
		}
		err := apply(c.Request.Context(), currentUser(c).ID, c.Param("id"), request.Status, request.Reason)
		if errors.Is(err, admin.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "NOT_FOUND", "message": "Not found"}})
			return
		}
		if err != nil {
			logger.Error("admin change failed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "An unexpected error occurred"}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"id": c.Param("id"), "status": request.Status})
	}
}

func adminRespond[T any](c *gin.Context, logger *slog.Logger, items []T, err error) {
	if err != nil {
		logger.Error("admin list failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "An unexpected error occurred"}})
		return
	}
	if items == nil {
		items = []T{}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func adminValidationError(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": message}})
}
