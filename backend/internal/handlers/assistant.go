package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"jobhub-ai/backend/internal/assistant"
	"jobhub-ai/backend/internal/auth"
	"jobhub-ai/backend/internal/candidates"
)

// AssistantStore is what the assistant routes read besides the model.
type AssistantStore interface {
	Jobs(ctx context.Context, limit int) ([]assistant.Job, error)
	Remaining(ctx context.Context, userID string, perUser int, now time.Time) (int, error)
	SaveHistory(ctx context.Context, userID string, item assistant.HistoryItem) error
	History(ctx context.Context, userID string) ([]assistant.HistoryItem, error)
	HistoryItem(ctx context.Context, userID, id string) (assistant.HistoryItem, error)
	DeleteHistory(ctx context.Context, userID, id string) error
}

const (
	assistantJobPool       = 400
	assistantMaxResume     = 5 << 20
	assistantMaxInstrRunes = 500
	assistantTimeout       = 150 * time.Second
)

func RegisterAssistantRoutes(router *gin.Engine, service *assistant.Service, store AssistantStore, people *candidates.Service, authService auth.Service, logger *slog.Logger, origin string) {
	read := []gin.HandlerFunc{RequireRole(authService, auth.RoleJobSeeker)}
	write := []gin.HandlerFunc{RequireTrustedOrigin(origin), RequireRole(authService, auth.RoleJobSeeker), RequireCSRF(authService)}
	router.GET("/api/v1/assistant", append(read, assistantStatus(service, store, logger))...)
	router.POST("/api/v1/assistant/review", append(write, assistantReview(service, store, people, logger))...)
	router.POST("/api/v1/assistant/resume", append(write, assistantResume(service, store, people, logger))...)
	router.GET("/api/v1/assistant/history", append(read, assistantHistory(store, logger))...)
	router.GET("/api/v1/assistant/history/:id", append(read, assistantHistoryItem(store, logger))...)
	router.DELETE("/api/v1/assistant/history/:id", append(write, assistantHistoryDelete(store, logger))...)
}

// saveHistory keeps the answer for the history list. A failure here is logged
// and does not cost the person the answer they already paid a request for.
func saveHistory(ctx context.Context, store AssistantStore, logger *slog.Logger, userID, kind, instruction, title string, score *int, result any) {
	raw, err := json.Marshal(result)
	if err == nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		err = store.SaveHistory(ctx, userID, assistant.HistoryItem{Kind: kind, Instruction: instruction, Title: historyTitle(title), Score: score, Result: raw})
	}
	if err != nil {
		logger.Error("assistant history save failed", "error", err)
	}
}

func historyTitle(text string) string {
	if r := []rune(strings.TrimSpace(text)); len(r) > 160 {
		return string(r[:159]) + "…"
	}
	return strings.TrimSpace(text)
}

func assistantHistory(store AssistantStore, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.History(c.Request.Context(), currentUser(c).ID)
		if err != nil {
			logger.Error("assistant history failed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "History is unavailable"}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func assistantHistoryItem(store AssistantStore, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		item, err := store.HistoryItem(c.Request.Context(), currentUser(c).ID, c.Param("id"))
		if errors.Is(err, assistant.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "NOT_FOUND", "message": "Resource not found"}})
			return
		}
		if err != nil {
			logger.Error("assistant history item failed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "History is unavailable"}})
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func assistantHistoryDelete(store AssistantStore, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		err := store.DeleteHistory(c.Request.Context(), currentUser(c).ID, c.Param("id"))
		if errors.Is(err, assistant.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "NOT_FOUND", "message": "Resource not found"}})
			return
		}
		if err != nil {
			logger.Error("assistant history delete failed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "History is unavailable"}})
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func assistantStatus(service *assistant.Service, store AssistantStore, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !service.Configured() {
			c.JSON(http.StatusOK, gin.H{"configured": false, "remaining": 0, "daily_limit": 0})
			return
		}
		remaining, err := store.Remaining(c.Request.Context(), currentUser(c).ID, service.PerUser, time.Now())
		if err != nil {
			logger.Error("assistant status failed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Assistant status is unavailable"}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"configured": true, "remaining": remaining, "daily_limit": service.PerUser})
	}
}

type assistantRequest struct {
	Language    string `json:"language"`
	Instruction string `json:"instruction"`
}

func assistantReview(service *assistant.Service, store AssistantStore, people *candidates.Service, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body assistantRequest
		if !decodeJSON(c, &body) {
			return
		}
		body.Instruction = strings.TrimSpace(body.Instruction)
		if len([]rune(body.Instruction)) > assistantMaxInstrRunes || (body.Language != "ru" && body.Language != "kk") {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Language must be ru or kk and the instruction at most 500 characters"}})
			return
		}
		if !service.Configured() {
			writeAssistantError(c, logger, assistant.ErrNotConfigured)
			return
		}
		// The model can take a minute; this route alone may outlive the server's
		// usual write timeout.
		_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(assistantTimeout + 10*time.Second))
		ctx, cancel := context.WithTimeout(c.Request.Context(), assistantTimeout)
		defer cancel()
		userID := currentUser(c).ID
		profile, err := people.Store().GetProfile(ctx, userID)
		if err != nil {
			writeCandidateError(c, logger, err)
			return
		}
		pdf := ownResumePDF(ctx, people, userID, logger)
		if len(pdf) == 0 && emptyProfile(profile) {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "AI_PROFILE_EMPTY", "message": "Upload a resume or fill in the profile first"}})
			return
		}
		jobs, err := store.Jobs(ctx, assistantJobPool)
		if err != nil {
			logger.Error("assistant jobs failed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "Vacancies are unavailable"}})
			return
		}
		result, err := service.Review(ctx, userID, assistant.Request{Profile: profile, ResumePDF: pdf, Jobs: jobs, Language: body.Language, Instruction: body.Instruction})
		if err != nil {
			writeAssistantError(c, logger, err)
			return
		}
		saveHistory(ctx, store, logger, userID, "review", body.Instruction, result.Summary, nil, result)
		c.JSON(http.StatusOK, result)
	}
}

func assistantResume(service *assistant.Service, store AssistantStore, people *candidates.Service, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body assistantRequest
		if !decodeJSON(c, &body) {
			return
		}
		body.Instruction = strings.TrimSpace(body.Instruction)
		if len([]rune(body.Instruction)) > assistantMaxInstrRunes || (body.Language != "ru" && body.Language != "kk") {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Language must be ru or kk and the instruction at most 500 characters"}})
			return
		}
		if !service.Configured() {
			writeAssistantError(c, logger, assistant.ErrNotConfigured)
			return
		}
		_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(assistantTimeout + 10*time.Second))
		ctx, cancel := context.WithTimeout(c.Request.Context(), assistantTimeout)
		defer cancel()
		userID := currentUser(c).ID
		profile, err := people.Store().GetProfile(ctx, userID)
		if err != nil {
			writeCandidateError(c, logger, err)
			return
		}
		check, err := service.CheckResume(ctx, userID, assistant.ResumeRequest{Profile: profile, ResumePDF: ownResumePDF(ctx, people, userID, logger), Language: body.Language, Instruction: body.Instruction})
		if err != nil {
			writeAssistantError(c, logger, err)
			return
		}
		saveHistory(ctx, store, logger, userID, "resume", body.Instruction, check.Verdict, &check.Score, check)
		c.JSON(http.StatusOK, check)
	}
}

// ownResumePDF returns the uploaded resume, or nothing when there is none or it
// cannot be read: the assistant then works from the profile alone.
func ownResumePDF(ctx context.Context, people *candidates.Service, userID string, logger *slog.Logger) []byte {
	r, file, err := people.OpenOwnResume(ctx, userID)
	if err != nil {
		if !errors.Is(err, candidates.ErrNotFound) {
			logger.Warn("assistant could not open the resume", "error", err)
		}
		return nil
	}
	defer file.Close()
	if r.ContentType != "application/pdf" {
		return nil
	}
	return readPDF(file)
}

func readPDF(file io.Reader) []byte {
	data, err := io.ReadAll(io.LimitReader(file, assistantMaxResume+1))
	if err != nil || len(data) > assistantMaxResume {
		return nil
	}
	return data
}

func emptyProfile(p candidates.Profile) bool {
	return strings.TrimSpace(p.About) == "" && strings.TrimSpace(p.CurrentPosition) == "" && strings.TrimSpace(p.DesiredPosition) == "" &&
		len(p.Skills) == 0 && len(p.WorkExperience) == 0
}

func writeAssistantError(c *gin.Context, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, assistant.ErrNotConfigured):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "AI_NOT_CONFIGURED", "message": "The AI assistant is not configured"}})
	case errors.Is(err, assistant.ErrNoResume):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "AI_RESUME_REQUIRED", "message": "Upload a PDF resume first"}})
	case errors.Is(err, assistant.ErrBadFile):
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "AI_BAD_RESUME", "message": "The resume PDF could not be read"}})
	case errors.Is(err, assistant.ErrUserLimit):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"code": "AI_DAILY_LIMIT", "message": "Daily assistant limit reached"}})
	case errors.Is(err, assistant.ErrSiteLimit):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"code": "AI_BUSY", "message": "The assistant is busy today"}})
	case errors.Is(err, assistant.ErrRefused):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "AI_REFUSED", "message": "The assistant could not process this request"}})
	default:
		logger.Error("assistant review failed", "error", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"code": "AI_FAILED", "message": "The assistant is temporarily unavailable"}})
	}
}
