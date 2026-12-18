package tgbot

import (
	"context"
	"errors"
	"time"

	"jobhub-ai/backend/internal/providers/telegram"
)

// lookback bounds how far back a round looks, so a long pause does not
// flood people with old vacancies.
const lookback = 48 * time.Hour

// Notify sends every active subscriber the vacancies collected since their
// last round that match their categories and city. It returns how many
// people got a message.
func (b *Bot) Notify(ctx context.Context) (int, error) {
	subs, err := b.Store.Active(ctx)
	if err != nil || len(subs) == 0 {
		return 0, err
	}
	until := b.now()
	from := until.Add(-lookback)
	oldest := until
	for _, s := range subs {
		if s.LastNotifiedAt.Before(oldest) {
			oldest = s.LastNotifiedAt
		}
	}
	if oldest.After(from) {
		from = oldest
	}
	jobs, err := b.Store.NewJobs(ctx, from, until, 1000)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, s := range subs {
		if ctx.Err() != nil {
			return sent, ctx.Err()
		}
		var fresh []Job
		for _, j := range jobs {
			if j.FirstSeenAt.After(s.LastNotifiedAt) {
				fresh = append(fresh, j)
			}
		}
		matched := Match(s, fresh)
		if len(matched) > 0 {
			title := pick(s.Language, "Новые вакансии по вашей подписке", "Жазылымыңыз бойынша жаңа вакансиялар")
			if err := b.deliver(ctx, s.ChatID, Digest(s, title, matched, b.BaseURL)); err != nil {
				var apiErr *telegram.APIError
				if errors.As(err, &apiErr) && apiErr.Category == "TELEGRAM_FORBIDDEN" {
					// The person blocked the bot: stop until they /start again.
					if _, err := b.Store.Stop(ctx, s.ChatID); err != nil {
						b.Logger.Error("telegram subscriber stop failed", "error", err)
					}
					continue
				}
				b.Logger.Warn("telegram notification failed", "error", err)
				continue // try again next round
			}
			sent++
		}
		if err := b.Store.MarkNotified(ctx, s.ChatID, until); err != nil {
			return sent, err
		}
	}
	return sent, nil
}

// deliver sends one message, waiting once if Telegram asks to slow down.
func (b *Bot) deliver(ctx context.Context, chatID int64, text string) error {
	_, err := b.Telegram.SendKeyboard(ctx, chatID, text, nil)
	var apiErr *telegram.APIError
	if errors.As(err, &apiErr) && apiErr.Category == "TELEGRAM_RATE_LIMITED" && apiErr.RetryAfter > 0 && apiErr.RetryAfter <= time.Minute {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(apiErr.RetryAfter):
		}
		_, err = b.Telegram.SendKeyboard(ctx, chatID, text, nil)
	}
	if err == nil {
		time.Sleep(40 * time.Millisecond) // stay under Telegram's 30 messages a second
	}
	return err
}
