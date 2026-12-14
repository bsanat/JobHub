# Подписки на вакансии: настройка

Посетитель нажимает «Присылать новые такие вакансии» на странице поиска.
Подписка хранит только запрос, город, язык и chat_id или почту.

## Telegram

1. Создайте отдельного бота в @BotFather (не того, что публикует в канал).
2. `TELEGRAM_ALERTS_BOT_TOKEN` и `TELEGRAM_ALERTS_BOT_USERNAME` (без @).
3. Обычный сервер: API сам опрашивает бота (long polling) и раз в 10 минут
   проверяет, кому пора отправить сводку.
4. Vercel: задайте `TELEGRAM_ALERTS_WEBHOOK_SECRET` (32+ символа) и вызовите
   `https://api.telegram.org/bot<TOKEN>/setWebhook?url=<API>/api/v1/telegram/alerts/<SECRET>`.

## Почта

`SMTP_HOST`, `SMTP_PORT` (587), `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`.
Без `SMTP_HOST` в `APP_ENV=development` письма пишутся в лог API.
Почтовая подписка включается только после перехода по ссылке из письма.

## Расписание

- Сводка уходит не раньше `ALERTS_SEND_HOUR` (по умолчанию 9) по Алматы,
  не чаще раза в 20 часов и только если есть новые вакансии.
- На Vercel фоновый процесс не работает: `vercel.json` вызывает
  `/api/v1/cron/job-alerts` в 04:00 UTC. Задайте `CRON_SECRET` (16+ символов).
- Вне Vercel можно запускать `go run ./cmd/job-alerts` из cron.

## Админу

`TELEGRAM_ADMIN_CHAT_ID`: сюда бот пишет, когда источник три сбора подряд
не принёс вакансий. Состояние источников — вкладка «Источники» в модерации.
