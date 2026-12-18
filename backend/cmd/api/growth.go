package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"jobhub-ai/backend/internal/alerts"
	"jobhub-ai/backend/internal/growth"
	"jobhub-ai/backend/internal/handlers"
	"jobhub-ai/backend/internal/mailer"
	"jobhub-ai/backend/internal/providers/telegram"
	"jobhub-ai/backend/internal/tgbot"
)

// newTelegramBot is the registration bot: /start, channel and group links,
// categories and city (TELEGRAM_BOT_CHANNEL_URL, TELEGRAM_BOT_GROUP_URL).
func newTelegramBot(pool *pgxpool.Pool, client *telegram.Client, worker *alerts.Worker, baseURL string, logger *slog.Logger, production bool) *tgbot.Bot {
	return &tgbot.Bot{Store: tgbot.NewStore(pool, production), Telegram: client, Alerts: worker, BaseURL: baseURL,
		ChannelURL: tgbot.LinkFromEnv("TELEGRAM_BOT_CHANNEL_URL"), GroupURL: tgbot.LinkFromEnv("TELEGRAM_BOT_GROUP_URL"), Logger: logger}
}

// startGrowth wires job alerts (TELEGRAM_ALERTS_BOT_TOKEN / _USERNAME, SMTP_*),
// complaints, statistics and the sitemap, and starts the alert worker.
func startGrowth(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, production bool) (*handlers.GrowthDeps, *alerts.Worker) {
	store := growth.NewStore(pool, production)
	baseURL := strings.TrimRight(os.Getenv("JOBHUB_PUBLIC_BASE_URL"), "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(os.Getenv("FRONTEND_ORIGIN"), "/")
	}
	salt := os.Getenv("ALERTS_HASH_SALT")
	if salt == "" {
		// shortcut: a per-process salt lets one person report again after a restart; set ALERTS_HASH_SALT in production.
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		salt = hex.EncodeToString(b)
	}
	deps := &handlers.GrowthDeps{Store: store, Mailer: mailer.FromEnv(logger), BaseURL: baseURL, Salt: salt}
	token := strings.TrimSpace(os.Getenv("TELEGRAM_ALERTS_BOT_TOKEN"))
	var bot *telegram.Client
	if token != "" {
		client, err := telegram.NewClient(token, &http.Client{Timeout: 45 * time.Second})
		if err != nil {
			logger.Error("job alert bot disabled", "error", err)
		} else {
			bot = client
			deps.BotUsername = strings.TrimPrefix(strings.TrimSpace(os.Getenv("TELEGRAM_ALERTS_BOT_USERNAME")), "@")
			if deps.BotUsername == "" {
				if me, err := client.GetMe(ctx); err == nil {
					deps.BotUsername = me.Username
				}
			}
		}
	}
	hour := 9
	if v, err := strconv.Atoi(os.Getenv("ALERTS_SEND_HOUR")); err == nil && v >= 0 && v <= 23 {
		hour = v
	}
	worker := &alerts.Worker{Store: store, Mail: deps.Mailer, BaseURL: baseURL, Logger: logger, SendHour: hour}
	if bot != nil {
		worker.Bot = bot
		worker.Dispatch = newTelegramBot(pool, bot, worker, baseURL, logger, production).Handle
	}
	if os.Getenv("VERCEL") == "1" {
		logger.Warn("job alert digests disabled in Vercel API; run cmd/job-alerts from cron and use the bot webhook")
		return deps, worker
	}
	go worker.Run(ctx)
	logger.Info("job alerts started", "telegram", bot != nil, "email", deps.Mailer.Enabled(), "send_hour", hour)
	return deps, worker
}

// registerAlertsWebhook lets Telegram push bot messages when the API cannot
// long-poll (Vercel). Set the webhook to <API>/api/v1/telegram/alerts/<secret>.
func registerAlertsWebhook(router *gin.Engine, worker *alerts.Worker, logger *slog.Logger) {
	registerAlertsCron(router, worker, logger)
	secret := strings.TrimSpace(os.Getenv("TELEGRAM_ALERTS_WEBHOOK_SECRET"))
	if secret == "" || worker.Bot == nil {
		return
	}
	if len(secret) < 32 {
		logger.Error("job alert webhook disabled: TELEGRAM_ALERTS_WEBHOOK_SECRET must have at least 32 characters")
		return
	}
	router.POST("/api/v1/telegram/alerts/:secret", func(c *gin.Context) {
		if subtle.ConstantTimeCompare([]byte(c.Param("secret")), []byte(secret)) != 1 {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		var update telegram.Update
		if err := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)).Decode(&update); err != nil {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		if worker.Dispatch != nil {
			worker.Dispatch(c.Request.Context(), update)
		} else if msg, ok := update.DirectMessage(); ok {
			worker.HandleMessage(c.Request.Context(), msg)
		}
		c.Status(http.StatusOK)
	})
}

// adminNotifier tells the admin chat (TELEGRAM_ADMIN_CHAT_ID) about sources
// that just turned unhealthy: three bad collection runs in a row.
func adminNotifier(worker *alerts.Worker, deps *handlers.GrowthDeps, logger *slog.Logger) func(context.Context) {
	chatID, err := strconv.ParseInt(strings.TrimSpace(os.Getenv("TELEGRAM_ADMIN_CHAT_ID")), 10, 64)
	if err != nil || chatID == 0 || worker.Bot == nil {
		return nil
	}
	store := deps.Store
	return func(ctx context.Context) {
		items, err := store.SourceHealth(ctx)
		if err != nil {
			logger.Error("source health check failed", "error", err)
			return
		}
		var broken []string
		for _, h := range items {
			if h.Enabled && h.FailingStreak == 3 {
				broken = append(broken, "• "+h.Name+" ("+h.Source+")")
			}
		}
		if len(broken) == 0 {
			return
		}
		text := "JobHub: источники три сбора подряд без вакансий или с ошибкой:\n" + strings.Join(broken, "\n") + "\n\n" + deps.BaseURL + "/admin"
		if _, err := worker.Bot.SendHTMLMessageAndReturnID(ctx, chatID, html.EscapeString(text)); err != nil {
			logger.Warn("admin notification failed", "error", err)
		}
	}
}

// registerAlertsCron sends the daily digests from Vercel Cron, which calls
// GET /api/v1/cron/job-alerts with "Authorization: Bearer $CRON_SECRET".
func registerAlertsCron(router *gin.Engine, worker *alerts.Worker, logger *slog.Logger) {
	secret := strings.TrimSpace(os.Getenv("CRON_SECRET"))
	if secret == "" {
		return
	}
	if len(secret) < 16 {
		logger.Error("job alert cron disabled: CRON_SECRET must have at least 16 characters")
		return
	}
	router.GET("/api/v1/cron/job-alerts", func(c *gin.Context) {
		if subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+secret)) != 1 {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		// The cron schedule decides the hour, so the worker's own hour gate is off here.
		run := *worker
		run.SendHour = 0
		sent, err := run.SendDue(c.Request.Context())
		if err != nil {
			logger.Error("job alert cron failed", "error", err, "sent", sent)
			c.JSON(http.StatusInternalServerError, gin.H{"sent": sent})
			return
		}
		c.JSON(http.StatusOK, gin.H{"sent": sent})
	})
}

var companyIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// registerCompanyFollow sends the site's "Subscribe" button to the bot with the
// company id, so the bot username stays a server setting.
func registerCompanyFollow(router *gin.Engine, deps *handlers.GrowthDeps) {
	router.GET("/api/v1/telegram/follow/company/:id", func(c *gin.Context) {
		id := strings.ToLower(c.Param("id"))
		if deps.BotUsername == "" || !companyIDPattern.MatchString(id) {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.Redirect(http.StatusFound, "https://t.me/"+url.PathEscape(deps.BotUsername)+"?start=co_"+id)
	})
}
