package handlers

import (
	"context"
	"github.com/gin-gonic/gin"
	"log/slog"
	"net/http"

	"jobhub-ai/backend/internal/services"
)

type HealthChecker interface{ Check(context.Context) error }

// SchemaChecker is optional: when present, health also fails while migrations are missing.
type SchemaChecker interface {
	Schema(context.Context) (services.SchemaState, error)
}

func Health(service HealthChecker, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := service.Check(c.Request.Context()); err != nil {
			logger.ErrorContext(c.Request.Context(), "database health check failed", "error", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "DATABASE_UNAVAILABLE", "message": "Database is unavailable"}})
			return
		}
		if schema, ok := service.(SchemaChecker); ok {
			state, err := schema.Schema(c.Request.Context())
			if err != nil {
				logger.ErrorContext(c.Request.Context(), "database schema check failed", "error", err, "current", state.Current, "expected", state.Expected, "dirty", state.Dirty)
				c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "database": "up", "schema": state, "error": gin.H{"code": "SCHEMA_OUTDATED", "message": "Database migrations are not applied"}})
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "database": "up", "service": "jobhub-ai"})
	}
}
