package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"jobhub-ai/backend/internal/auth"
	"jobhub-ai/backend/internal/growth"
	"jobhub-ai/backend/internal/locations"
	"jobhub-ai/backend/internal/mailer"
)

type GrowthStore interface {
	CreateAlert(ctx context.Context, in growth.AlertInput) (growth.Alert, error)
	ConfirmEmail(ctx context.Context, code string) (growth.Alert, error)
	Unsubscribe(ctx context.Context, token string) error
	CreateReport(ctx context.Context, jobID, reason, comment, reporter string) error
	ListOpenReports(ctx context.Context) ([]growth.ReportGroup, error)
	ResolveReports(ctx context.Context, adminID, jobID, resolution string) error
	RecordEvent(ctx context.Context, jobID, kind string) error
	CompanyStats(ctx context.Context, companyID string) ([]growth.JobStat, error)
	RecordExternalApply(ctx context.Context, userID, jobID string) error
	ListExternalApplies(ctx context.Context, userID string) ([]growth.ExternalApply, error)
	SetPromotion(ctx context.Context, adminID, jobID string, days int) error
	StartClaim(ctx context.Context, userID, companyID, email string) (string, error)
	VerifyClaim(ctx context.Context, userID, companyID, code string) error
	SourceHealth(ctx context.Context) ([]growth.SourceHealth, error)
	SitemapJobs(ctx context.Context, limit int) ([]growth.SitemapJob, error)
}

// GrowthDeps is passed to NewRouter to enable alerts, complaints, statistics and SEO routes.
type GrowthDeps struct {
	Store       GrowthStore
	Mailer      *mailer.Mailer
	BotUsername string // Telegram bot for alerts, without @
	BaseURL     string // public site URL for links in letters and the sitemap
	Salt        string // salts the visitor hash used to count complaints once per person
}

// limiter allows n actions per key per window; it keeps memory bounded by resetting.
type limiter struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	start  time.Time
	seen   map[string]int
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.start) > l.window || l.seen == nil {
		l.start, l.seen = time.Now(), map[string]int{}
	}
	l.seen[key]++
	return l.seen[key] <= l.n
}

var (
	alertQueryPattern = regexp.MustCompile(`^[\p{L}\p{N} .,+#/()-]*$`)
	claimCodePattern  = regexp.MustCompile(`^[0-9]{6}$`)
	tokenPattern      = regexp.MustCompile(`^[a-z2-7]{8,40}$`)
)

func growthError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func RegisterGrowthRoutes(router *gin.Engine, deps *GrowthDeps, authService auth.Service, logger *slog.Logger, origin string) {
	store := deps.Store
	visitor := func(c *gin.Context) string {
		sum := sha256.Sum256([]byte(deps.Salt + "|" + c.ClientIP() + "|" + c.GetHeader("User-Agent")))
		return hex.EncodeToString(sum[:16])
	}
	internal := func(c *gin.Context, err error) {
		logger.Error("growth request failed", "path", c.FullPath(), "error", err)
		growthError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred")
	}
	alertLimit := &limiter{n: 5, window: time.Hour}
	reportLimit := &limiter{n: 20, window: time.Hour}
	trusted := RequireTrustedOrigin(origin)

	router.POST("/api/v1/alerts", trusted, func(c *gin.Context) {
		var req struct {
			Channel  string `json:"channel"`
			Query    string `json:"query"`
			City     string `json:"city"`
			Language string `json:"language"`
			Email    string `json:"email"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		req.Query = strings.Join(strings.Fields(req.Query), " ")
		if req.Language != "kk" {
			req.Language = "ru"
		}
		switch {
		case req.Channel != "telegram" && req.Channel != "email":
			growthError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Channel must be telegram or email")
			return
		case utf8.RuneCountInString(req.Query) > 120 || !alertQueryPattern.MatchString(req.Query):
			growthError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Query is invalid")
			return
		case req.City != "" && !locations.Valid(req.City):
			growthError(c, http.StatusBadRequest, "VALIDATION_ERROR", "City is invalid")
			return
		case req.Channel == "email" && !mailer.ValidAddress(req.Email):
			growthError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Email is invalid")
			return
		case req.Channel == "telegram" && deps.BotUsername == "":
			growthError(c, http.StatusServiceUnavailable, "ALERTS_TELEGRAM_DISABLED", "Telegram alerts are not configured")
			return
		case req.Channel == "email" && !deps.Mailer.Enabled():
			growthError(c, http.StatusServiceUnavailable, "ALERTS_EMAIL_DISABLED", "Email alerts are not configured")
			return
		}
		if !alertLimit.allow(visitor(c)) {
			growthError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Too many subscriptions, try again later")
			return
		}
		if req.Channel == "telegram" {
			req.Email = ""
		}
		a, err := store.CreateAlert(c.Request.Context(), growth.AlertInput{Channel: req.Channel, Query: req.Query, CityID: req.City, Language: req.Language, Email: req.Email})
		if err != nil {
			internal(c, err)
			return
		}
		if a.Channel == "telegram" {
			c.JSON(http.StatusCreated, gin.H{"status": "pending", "bot_url": "https://t.me/" + deps.BotUsername + "?start=" + a.StartCode})
			return
		}
		subject, body := "Подтвердите подписку на вакансии JobHub", "Здравствуйте!\n\nЧтобы получать новые вакансии раз в день, подтвердите подписку:\n"
		if a.Language == "kk" {
			subject, body = "JobHub вакансияларына жазылуды растаңыз", "Сәлеметсіз бе!\n\nЖаңа вакансияларды күніне бір рет алу үшін жазылуды растаңыз:\n"
		}
		body += deps.BaseURL + "/alerts/confirm?code=" + url.QueryEscape(a.StartCode) + "\n\nЕсли вы не подписывались, просто проигнорируйте это письмо."
		if err := deps.Mailer.Send(c.Request.Context(), a.Email, subject, body); err != nil {
			internal(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"status": "confirm_sent"})
	})
	router.POST("/api/v1/alerts/confirm", trusted, func(c *gin.Context) {
		var req struct {
			Code string `json:"code"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		if !tokenPattern.MatchString(req.Code) {
			growthError(c, http.StatusNotFound, "NOT_FOUND", "Subscription not found")
			return
		}
		a, err := store.ConfirmEmail(c.Request.Context(), req.Code)
		if errors.Is(err, growth.ErrNotFound) {
			growthError(c, http.StatusNotFound, "NOT_FOUND", "Subscription not found")
			return
		}
		if err != nil {
			internal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "active", "query": a.Query, "city": a.CityID})
	})
	router.POST("/api/v1/alerts/unsubscribe", trusted, func(c *gin.Context) {
		var req struct {
			Token string `json:"token"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		if !tokenPattern.MatchString(req.Token) {
			growthError(c, http.StatusNotFound, "NOT_FOUND", "Subscription not found")
			return
		}
		if err := store.Unsubscribe(c.Request.Context(), req.Token); errors.Is(err, growth.ErrNotFound) {
			growthError(c, http.StatusNotFound, "NOT_FOUND", "Subscription not found")
			return
		} else if err != nil {
			internal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "unsubscribed"})
	})

	router.POST("/api/v1/jobs/:id/reports", trusted, func(c *gin.Context) {
		var req struct {
			Reason  string `json:"reason"`
			Comment string `json:"comment"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		req.Comment = strings.TrimSpace(req.Comment)
		if !uuidPattern.MatchString(c.Param("id")) || !oneOf(req.Reason, "scam", "closed", "duplicate", "other") || utf8.RuneCountInString(req.Comment) > 500 {
			growthError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Report is invalid")
			return
		}
		who := visitor(c)
		if !reportLimit.allow(who) {
			growthError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Too many reports, try again later")
			return
		}
		if err := store.CreateReport(c.Request.Context(), c.Param("id"), req.Reason, req.Comment, who); errors.Is(err, growth.ErrNotFound) {
			growthError(c, http.StatusNotFound, "NOT_FOUND", "Job not found")
			return
		} else if err != nil {
			internal(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"status": "received"})
	})
	router.POST("/api/v1/jobs/:id/events", trusted, func(c *gin.Context) {
		var req struct {
			Kind string `json:"kind"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		if !uuidPattern.MatchString(c.Param("id")) || !oneOf(req.Kind, "view", "save", "apply_click") {
			growthError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Event is invalid")
			return
		}
		if err := store.RecordEvent(c.Request.Context(), c.Param("id"), req.Kind); errors.Is(err, growth.ErrNotFound) {
			growthError(c, http.StatusNotFound, "NOT_FOUND", "Job not found")
			return
		} else if err != nil {
			internal(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	})

	sitemap := func(c *gin.Context) {
		jobs, err := store.SitemapJobs(c.Request.Context(), 20000)
		if err != nil {
			internal(c, err)
			return
		}
		type loc struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod,omitempty"`
		}
		set := struct {
			XMLName xml.Name `xml:"urlset"`
			NS      string   `xml:"xmlns,attr"`
			URLs    []loc    `xml:"url"`
		}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
		for _, p := range []string{"/", "/jobs", "/companies", "/students"} {
			set.URLs = append(set.URLs, loc{Loc: deps.BaseURL + p})
		}
		for _, city := range locations.Cities {
			set.URLs = append(set.URLs, loc{Loc: deps.BaseURL + "/vakansii/" + city.ID})
		}
		for _, j := range jobs {
			set.URLs = append(set.URLs, loc{Loc: deps.BaseURL + "/jobs/" + j.ID, LastMod: j.UpdatedAt.UTC().Format("2006-01-02")})
		}
		c.Header("Cache-Control", "public, max-age=3600")
		c.XML(http.StatusOK, set)
	}
	router.GET("/sitemap.xml", sitemap)
	router.GET("/api/v1/sitemap.xml", sitemap)

	if authService == nil {
		return
	}
	adminRead := []gin.HandlerFunc{RequireRole(authService, auth.RoleAdmin)}
	adminWrite := []gin.HandlerFunc{trusted, RequireRole(authService, auth.RoleAdmin), RequireCSRF(authService)}
	router.GET("/api/v1/admin/reports", append(adminRead, func(c *gin.Context) {
		items, err := store.ListOpenReports(c.Request.Context())
		adminRespond(c, logger, items, err)
	})...)
	router.POST("/api/v1/admin/reports/:id", append(adminWrite, func(c *gin.Context) {
		var req struct {
			Resolution string `json:"resolution"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		if !uuidPattern.MatchString(c.Param("id")) || !oneOf(req.Resolution, "hidden", "kept") {
			adminValidationError(c, "Resolution is invalid")
			return
		}
		session := c.MustGet("session").(auth.Session)
		if err := store.ResolveReports(c.Request.Context(), session.User.ID, c.Param("id"), req.Resolution); errors.Is(err, growth.ErrNotFound) {
			growthError(c, http.StatusNotFound, "NOT_FOUND", "No open reports for this job")
			return
		} else if err != nil {
			internal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"id": c.Param("id"), "resolution": req.Resolution})
	})...)
	router.GET("/api/v1/admin/sources", append(adminRead, func(c *gin.Context) {
		items, err := store.SourceHealth(c.Request.Context())
		adminRespond(c, logger, items, err)
	})...)
	router.POST("/api/v1/admin/jobs/:id/promotion", append(adminWrite, func(c *gin.Context) {
		var req struct {
			Days int `json:"days"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		if !uuidPattern.MatchString(c.Param("id")) || req.Days < 0 || req.Days > 30 {
			adminValidationError(c, "Promotion must be 0–30 days")
			return
		}
		session := c.MustGet("session").(auth.Session)
		if err := store.SetPromotion(c.Request.Context(), session.User.ID, c.Param("id"), req.Days); errors.Is(err, growth.ErrNotFound) {
			growthError(c, http.StatusNotFound, "NOT_FOUND", "Job not found")
			return
		} else if err != nil {
			internal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"id": c.Param("id"), "days": req.Days})
	})...)

	seeker := []gin.HandlerFunc{RequireRole(authService, auth.RoleJobSeeker)}
	seekerWrite := []gin.HandlerFunc{trusted, RequireRole(authService, auth.RoleJobSeeker), RequireCSRF(authService)}
	router.GET("/api/v1/me/external-applies", append(seeker, func(c *gin.Context) {
		session := c.MustGet("session").(auth.Session)
		items, err := store.ListExternalApplies(c.Request.Context(), session.User.ID)
		adminRespond(c, logger, items, err)
	})...)
	router.POST("/api/v1/me/external-applies", append(seekerWrite, func(c *gin.Context) {
		var req struct {
			JobID string `json:"job_id"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		if !uuidPattern.MatchString(req.JobID) {
			growthError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Job id is invalid")
			return
		}
		session := c.MustGet("session").(auth.Session)
		if err := store.RecordExternalApply(c.Request.Context(), session.User.ID, req.JobID); errors.Is(err, growth.ErrNotFound) {
			growthError(c, http.StatusNotFound, "NOT_FOUND", "External job not found")
			return
		} else if err != nil {
			internal(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	})...)

	employer := []gin.HandlerFunc{RequireRole(authService, auth.RoleEmployer)}
	employerWrite := []gin.HandlerFunc{trusted, RequireRole(authService, auth.RoleEmployer), RequireCSRF(authService)}
	company := func(c *gin.Context) (string, string, bool) {
		session := c.MustGet("session").(auth.Session)
		if session.Company == nil || session.Company.ID == "" {
			growthError(c, http.StatusConflict, "COMPANY_REQUIRED", "Create a company profile first")
			return "", "", false
		}
		return session.User.ID, session.Company.ID, true
	}
	router.GET("/api/v1/employer/stats", append(employer, func(c *gin.Context) {
		_, companyID, ok := company(c)
		if !ok {
			return
		}
		items, err := store.CompanyStats(c.Request.Context(), companyID)
		adminRespond(c, logger, items, err)
	})...)
	claimLimit := &limiter{n: 5, window: time.Hour}
	router.POST("/api/v1/employer/company/claim", append(employerWrite, func(c *gin.Context) {
		var req struct {
			Email string `json:"email"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		userID, companyID, ok := company(c)
		if !ok {
			return
		}
		req.Email = strings.ToLower(strings.TrimSpace(req.Email))
		if !mailer.ValidAddress(req.Email) {
			growthError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Email is invalid")
			return
		}
		if !deps.Mailer.Enabled() {
			growthError(c, http.StatusServiceUnavailable, "EMAIL_DISABLED", "Email is not configured")
			return
		}
		if !claimLimit.allow(userID) {
			growthError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Too many codes, try again later")
			return
		}
		code, err := store.StartClaim(c.Request.Context(), userID, companyID, req.Email)
		switch {
		case errors.Is(err, growth.ErrDomain):
			growthError(c, http.StatusBadRequest, "EMAIL_DOMAIN_MISMATCH", "Use an address on the company website domain")
			return
		case errors.Is(err, growth.ErrNotFound):
			growthError(c, http.StatusNotFound, "NOT_FOUND", "Company not found")
			return
		case errors.Is(err, growth.ErrInvalid):
			growthError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Too many codes, try again later")
			return
		case err != nil:
			internal(c, err)
			return
		}
		body := "Код подтверждения компании на JobHub: " + code + "\nКод действует 30 минут.\n\nJobHub-тағы компанияны растау коды: " + code
		if err := deps.Mailer.Send(c.Request.Context(), req.Email, "Код подтверждения JobHub: "+code, body); err != nil {
			internal(c, err)
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"status": "code_sent"})
	})...)
	router.POST("/api/v1/employer/company/claim/verify", append(employerWrite, func(c *gin.Context) {
		var req struct {
			Code string `json:"code"`
		}
		if !decodeJSON(c, &req) {
			return
		}
		userID, companyID, ok := company(c)
		if !ok {
			return
		}
		if !claimCodePattern.MatchString(req.Code) {
			growthError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Code must have 6 digits")
			return
		}
		switch err := store.VerifyClaim(c.Request.Context(), userID, companyID, req.Code); {
		case errors.Is(err, growth.ErrInvalid):
			growthError(c, http.StatusBadRequest, "CODE_INVALID", "Code is wrong")
		case errors.Is(err, growth.ErrExpired), errors.Is(err, growth.ErrNotFound):
			growthError(c, http.StatusGone, "CODE_EXPIRED", "Request a new code")
		case err != nil:
			internal(c, err)
		default:
			c.JSON(http.StatusOK, gin.H{"status": "verified"})
		}
	})...)
}
