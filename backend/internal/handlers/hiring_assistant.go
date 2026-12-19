package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"jobhub-ai/backend/internal/assistant"
	"jobhub-ai/backend/internal/auth"
	"jobhub-ai/backend/internal/candidates"
)

// HiringStore is what the hiring chat reads besides applications.
type HiringStore interface {
	Vacancy(ctx context.Context, jobID string) (assistant.Vacancy, error)
}

const (
	hiringMaxPeople = 10
	// Gemini takes about 20 MB per request and base64 adds a third.
	hiringMaxBytes = 12 << 20
	hiringMaxTurns = 6
	hiringMaxSeen  = 500
)

func RegisterHiringRoutes(router *gin.Engine, service *assistant.Service, store HiringStore, people *candidates.Service, authService auth.Service, logger *slog.Logger, origin string) {
	router.POST("/api/v1/employer/assistant", RequireTrustedOrigin(origin), RequireRole(authService, auth.RoleEmployer), RequireCSRF(authService), hiringChat(service, store, people, logger))
}

type hiringRequest struct {
	JobID       string               `json:"job_id"`
	Language    string               `json:"language"`
	Instruction string               `json:"instruction"`
	History     []assistant.ChatTurn `json:"history"`
	// Exclude lists applications already compared, so a long queue goes in parts.
	Exclude []string `json:"exclude"`
}

func (r hiringRequest) valid() bool {
	if !uuidPattern.MatchString(r.JobID) || !oneOf(r.Language, "ru", "kk") || r.Instruction == "" ||
		len([]rune(r.Instruction)) > assistantMaxInstrRunes || len(r.History) > hiringMaxTurns || len(r.Exclude) > hiringMaxSeen {
		return false
	}
	for _, turn := range r.History {
		if !oneOf(turn.Role, "user", "assistant") {
			return false
		}
	}
	return true
}

func hiringChat(service *assistant.Service, store HiringStore, people *candidates.Service, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body hiringRequest
		if !decodeJSON(c, &body) {
			return
		}
		body.Instruction = strings.TrimSpace(body.Instruction)
		if !body.valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Choose a vacancy and write a request of at most 500 characters"}})
			return
		}
		if service.Files == nil {
			writeAssistantError(c, logger, assistant.ErrNotConfigured)
			return
		}
		_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(assistantTimeout + 10*time.Second))
		ctx, cancel := context.WithTimeout(c.Request.Context(), assistantTimeout)
		defer cancel()
		employerID := currentUser(c).ID
		// This call also refuses a vacancy of another company.
		items, err := people.Store().ListEmployerApplications(ctx, employerID, body.JobID)
		if err != nil {
			writeCandidateError(c, logger, err)
			return
		}
		queue := hiringQueue(items, body.Exclude)
		if len(queue) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "AI_NO_CANDIDATES", "message": "No candidates to compare"}})
			return
		}
		vacancy, err := store.Vacancy(ctx, body.JobID)
		if err != nil {
			logger.Error("hiring assistant vacancy failed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "INTERNAL_ERROR", "message": "The vacancy is unavailable"}})
			return
		}
		batch, err := hiringBatch(ctx, people, employerID, queue, logger)
		if err != nil {
			writeCandidateError(c, logger, err)
			return
		}
		result, err := service.Hire(ctx, employerID, assistant.HireRequest{Vacancy: vacancy, Applicants: batch, Language: body.Language, Instruction: body.Instruction, History: body.History})
		if err != nil {
			writeAssistantError(c, logger, err)
			return
		}
		compared := make([]string, len(batch))
		for i, person := range batch {
			compared[i] = person.ApplicationID
		}
		c.JSON(http.StatusOK, gin.H{"reply": result.Reply, "decisions": result.Decisions, "remaining": result.Remaining, "compared": compared, "left": len(queue) - len(batch)})
	}
}

// hiringQueue keeps undecided applications, earliest stage and longest wait first.
func hiringQueue(items []candidates.Application, exclude []string) []candidates.Application {
	order := map[string]int{"sent": 1, "viewed": 1, "in_review": 2, "contacted": 3, "interview": 4}
	var queue []candidates.Application
	for _, item := range items {
		if order[item.Status] > 0 && !slices.Contains(exclude, item.ID) {
			queue = append(queue, item)
		}
	}
	slices.SortStableFunc(queue, func(a, b candidates.Application) int {
		if d := order[a.Status] - order[b.Status]; d != 0 {
			return d
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	return queue
}

// hiringBatch loads what the employer may already see: the resume sent with the
// application, and the profile only when the person shows it to employers.
func hiringBatch(ctx context.Context, people *candidates.Service, employerID string, queue []candidates.Application, logger *slog.Logger) ([]assistant.Applicant, error) {
	var batch []assistant.Applicant
	size := 0
	for _, item := range queue {
		if len(batch) == hiringMaxPeople {
			break
		}
		person := assistant.Applicant{ApplicationID: item.ID, Name: item.CandidateName, Status: item.Status, Message: item.Message}
		resume, file, err := people.OpenEmployerResume(ctx, employerID, item.ID)
		if err != nil {
			logger.Warn("hiring assistant could not open a resume", "error", err)
		} else {
			if resume.ContentType == "application/pdf" {
				person.PDF = readPDF(file)
			}
			file.Close()
		}
		if size += len(person.PDF); size > hiringMaxBytes && len(batch) > 0 {
			break
		}
		profile, err := people.Store().GetProfile(ctx, item.CandidateID)
		if err != nil {
			return nil, err
		}
		if profile.ShowProfileToEmployers && !emptyProfile(profile) {
			person.Profile = &profile
		}
		batch = append(batch, person)
	}
	return batch, nil
}
