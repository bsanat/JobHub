// Package alerts delivers saved searches: it binds Telegram chats that open
// the bot with /start <code>, and once a day sends each active alert the new
// vacancies that match it, by Telegram or email.
package alerts

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"jobhub-ai/backend/internal/growth"
	"jobhub-ai/backend/internal/locations"
	"jobhub-ai/backend/internal/providers/telegram"
)

type Store interface {
	ActivateTelegram(ctx context.Context, code string, chatID int64) (growth.Alert, error)
	UnsubscribeChat(ctx context.Context, chatID int64) (int64, error)
	DueAlerts(ctx context.Context, minGap time.Duration, limit int) ([]growth.Alert, error)
	NewJobsFor(ctx context.Context, a growth.Alert, since time.Time, limit int) ([]growth.AlertJob, int, error)
	MarkSent(ctx context.Context, id string, at time.Time) error
}

type Bot interface {
	GetUpdates(ctx context.Context, offset int64) ([]telegram.Update, error)
	SendHTMLMessageAndReturnID(ctx context.Context, chatID int64, text string) (int64, error)
}

type Mailer interface {
	Enabled() bool
	Send(ctx context.Context, to, subject, body string) error
}

type Worker struct {
	Store   Store
	Bot     Bot // nil disables Telegram
	Mail    Mailer
	BaseURL string // public site, e.g. https://jobhub.kz
	Logger  *slog.Logger
	// SendHour is the local hour (Asia/Almaty) from which daily digests go out.
	SendHour int
	Now      func() time.Time
	// Dispatch, when set, receives every bot update instead of HandleMessage
	// (the registration bot in package tgbot).
	Dispatch func(context.Context, telegram.Update)
}

// UnsubscribeChat turns off the site's saved searches sent to this chat.
func (w *Worker) UnsubscribeChat(ctx context.Context, chatID int64) (int64, error) {
	return w.Store.UnsubscribeChat(ctx, chatID)
}

// almaty is UTC+5 all year (no daylight saving since 2024).
var almaty = time.FixedZone("Asia/Almaty", 5*60*60)

func (w *Worker) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// Run polls the bot and sends digests until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	if w.Bot != nil {
		go w.pollBot(ctx)
	}
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		if _, err := w.SendDue(ctx); err != nil && ctx.Err() == nil {
			w.Logger.Error("job alert digest failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) pollBot(ctx context.Context) {
	var offset int64
	for ctx.Err() == nil {
		updates, err := w.Bot.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() == nil {
				w.Logger.Warn("job alert bot polling failed", "error", err)
				time.Sleep(15 * time.Second)
			}
			continue
		}
		for _, u := range updates {
			offset = u.ID + 1
			if w.Dispatch != nil {
				w.Dispatch(ctx, u)
			} else if msg, ok := u.DirectMessage(); ok {
				w.HandleMessage(ctx, msg)
			}
		}
	}
}

// HandleMessage answers /start <code>, /start and /stop in a private chat.
func (w *Worker) HandleMessage(ctx context.Context, msg telegram.DirectMessage) {
	kk := strings.HasPrefix(msg.LanguageCode, "kk")
	reply := func(ru, kz string) {
		text := ru
		if kk {
			text = kz
		}
		if _, err := w.Bot.SendHTMLMessageAndReturnID(ctx, msg.ChatID, text); err != nil {
			w.Logger.Warn("job alert bot reply failed", "error", err)
		}
	}
	fields := strings.Fields(msg.Text)
	if len(fields) == 0 {
		return
	}
	switch strings.SplitN(fields[0], "@", 2)[0] {
	case "/start":
		if len(fields) < 2 {
			reply("Здравствуйте! Я присылаю новые вакансии JobHub. Откройте поиск на сайте "+w.BaseURL+"/jobs и нажмите «Присылать новые вакансии».",
				"Сәлеметсіз бе! Мен JobHub-тағы жаңа вакансияларды жіберемін. Сайтта "+w.BaseURL+"/jobs іздеуін ашып, «Жаңа вакансияларды жіберу» батырмасын басыңыз.")
			return
		}
		a, err := w.Store.ActivateTelegram(ctx, fields[1], msg.ChatID)
		if errors.Is(err, growth.ErrNotFound) {
			reply("Ссылка устарела. Нажмите «Присылать новые вакансии» на сайте ещё раз.", "Сілтеменің мерзімі өтті. Сайтта «Жаңа вакансияларды жіберу» батырмасын қайта басыңыз.")
			return
		}
		if err != nil {
			w.Logger.Error("job alert activation failed", "error", err)
			return
		}
		label := html.EscapeString(Label(a))
		reply("Готово! Каждое утро пришлю новые вакансии: <b>"+label+"</b>.\nОтписаться: /stop",
			"Дайын! Күн сайын таңертең жаңа вакансияларды жіберемін: <b>"+label+"</b>.\nЖазылымнан шығу: /stop")
	case "/stop":
		n, err := w.Store.UnsubscribeChat(ctx, msg.ChatID)
		if err != nil {
			w.Logger.Error("job alert unsubscribe failed", "error", err)
			return
		}
		if n == 0 {
			reply("У вас нет активных подписок.", "Сізде белсенді жазылым жоқ.")
			return
		}
		reply("Подписка отключена. Включить снова можно на сайте.", "Жазылым өшірілді. Сайтта қайта қосуға болады.")
	}
}

// Label is the human name of an alert: "аналитик · Алматы".
func Label(a growth.Alert) string {
	parts := []string{}
	if a.Query != "" {
		parts = append(parts, a.Query)
	}
	if a.CityID != "" {
		if name := locations.Name(a.CityID, a.Language); name != "" {
			parts = append(parts, name)
		}
	}
	if len(parts) == 0 {
		if a.Language == "kk" {
			return "барлық вакансиялар"
		}
		return "все вакансии"
	}
	return strings.Join(parts, " · ")
}

// SendDue sends one digest to every alert that has had none for 20 hours,
// starting at SendHour local time. Alerts with no new vacancies stay silent.
func (w *Worker) SendDue(ctx context.Context) (int, error) {
	now := w.now()
	if now.In(almaty).Hour() < w.SendHour {
		return 0, nil
	}
	due, err := w.Store.DueAlerts(ctx, 20*time.Hour, 500)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, a := range due {
		since := a.CreatedAt
		if a.LastSentAt != nil {
			since = *a.LastSentAt
		}
		items, total, err := w.Store.NewJobsFor(ctx, a, since, 8)
		if err != nil {
			return sent, err
		}
		if total > 0 {
			if err := w.deliver(ctx, a, items, total); err != nil {
				w.Logger.Warn("job alert delivery failed", "alert", a.ID, "channel", a.Channel, "error", err)
				continue // retried on the next tick
			}
			sent++
		}
		if err := w.Store.MarkSent(ctx, a.ID, now); err != nil {
			return sent, err
		}
	}
	return sent, nil
}

func (w *Worker) jobURL(id, channel string) string {
	return w.BaseURL + "/jobs/" + url.PathEscape(id) + "?utm_source=jobhub_alert&utm_medium=" + channel
}

func (w *Worker) deliver(ctx context.Context, a growth.Alert, items []growth.AlertJob, total int) error {
	label := Label(a)
	switch a.Channel {
	case "telegram":
		if w.Bot == nil {
			return errors.New("telegram bot is not configured")
		}
		_, err := w.Bot.SendHTMLMessageAndReturnID(ctx, a.TelegramChatID, TelegramDigest(a, label, items, total, w.jobURL, w.BaseURL))
		return err
	case "email":
		if w.Mail == nil || !w.Mail.Enabled() {
			return errors.New("email is not configured")
		}
		subject, body := EmailDigest(a, label, items, total, w.jobURL, w.BaseURL)
		return w.Mail.Send(ctx, a.Email, subject, body)
	}
	return fmt.Errorf("unknown channel %q", a.Channel)
}

func searchURL(base string, a growth.Alert) string {
	q := url.Values{}
	if a.Query != "" {
		q.Set("q", a.Query)
	}
	if a.CityID != "" {
		q.Set("city", a.CityID)
	}
	q.Set("sort", "newest")
	return base + "/jobs?" + q.Encode()
}

func headline(a growth.Alert, label string, total int) string {
	if a.Language == "kk" {
		return fmt.Sprintf("%d жаңа вакансия: %s", total, label)
	}
	return fmt.Sprintf("%s: %s", Plural(total, "новая вакансия", "новые вакансии", "новых вакансий"), label)
}

// Plural picks the Russian form for n: 1 вакансия, 2 вакансии, 5 вакансий.
func Plural(n int, one, few, many string) string {
	form := many
	switch m10, m100 := n%10, n%100; {
	case m10 == 1 && m100 != 11:
		form = one
	case m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14):
		form = few
	}
	return fmt.Sprintf("%d %s", n, form)
}

func line(j growth.AlertJob, lang string) string {
	parts := []string{}
	if j.Company != "" {
		parts = append(parts, j.Company)
	}
	if name := locations.Name(j.CityID, lang); name != "" {
		parts = append(parts, name)
	}
	if j.Salary != "" {
		parts = append(parts, j.Salary)
	}
	return strings.Join(parts, " · ")
}

func TelegramDigest(a growth.Alert, label string, items []growth.AlertJob, total int, jobURL func(id, channel string) string, base string) string {
	var b strings.Builder
	b.WriteString("<b>" + html.EscapeString(headline(a, label, total)) + "</b>\n")
	for _, j := range items {
		b.WriteString("\n• <a href=\"" + html.EscapeString(jobURL(j.ID, "telegram")) + "\">" + html.EscapeString(j.Title) + "</a>")
		if meta := line(j, a.Language); meta != "" {
			b.WriteString("\n  " + html.EscapeString(meta))
		}
	}
	more, stop := "Все новые вакансии", "Отписаться: /stop"
	if a.Language == "kk" {
		more, stop = "Барлық жаңа вакансиялар", "Жазылымнан шығу: /stop"
	}
	if total > len(items) {
		b.WriteString("\n\n<a href=\"" + html.EscapeString(searchURL(base, a)) + "\">" + more + " →</a>")
	}
	b.WriteString("\n\n" + stop)
	return b.String()
}

func EmailDigest(a growth.Alert, label string, items []growth.AlertJob, total int, jobURL func(id, channel string) string, base string) (string, string) {
	subject := headline(a, label, total) + " — JobHub"
	var b strings.Builder
	for _, j := range items {
		b.WriteString(j.Title + "\n")
		if meta := line(j, a.Language); meta != "" {
			b.WriteString(meta + "\n")
		}
		b.WriteString(jobURL(j.ID, "email") + "\n\n")
	}
	more, stop := "Все новые вакансии: ", "Отписаться от рассылки: "
	if a.Language == "kk" {
		more, stop = "Барлық жаңа вакансиялар: ", "Таратылымнан бас тарту: "
	}
	if total > len(items) {
		b.WriteString(more + searchURL(base, a) + "\n\n")
	}
	b.WriteString("—\n" + stop + base + "/alerts/unsubscribe?token=" + url.QueryEscape(a.UnsubscribeToken) + "\n")
	return subject, b.String()
}
