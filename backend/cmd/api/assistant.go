package main

import (
	"log/slog"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"jobhub-ai/backend/internal/assistant"
	"jobhub-ai/backend/internal/auth"
	"jobhub-ai/backend/internal/candidates"
	"jobhub-ai/backend/internal/handlers"
)

// registerAssistant adds the AI resume assistant. Without ANTHROPIC_API_KEY the
// routes stay up and answer "not configured", so the page can say so.
func registerAssistant(router *gin.Engine, pool *pgxpool.Pool, people *candidates.Service, authService auth.Service, logger *slog.Logger, origin string, production bool) {
	store := assistant.NewStore(pool, production)
	service := &assistant.Service{
		Limits:  store,
		PerUser: envLimit("AI_ASSISTANT_DAILY_LIMIT", 5),
		PerSite: envLimit("AI_ASSISTANT_SITE_DAILY_LIMIT", 200),
	}
	if key := os.Getenv("ANTHROPIC_API_KEY"); key != "" {
		service.Model = assistant.NewClaude(key)
	} else {
		logger.Info("AI assistant disabled: ANTHROPIC_API_KEY is not set")
	}
	handlers.RegisterAssistantRoutes(router, service, store, people, authService, logger, origin)
}

func envLimit(name string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v >= 0 {
		return v
	}
	return fallback
}
