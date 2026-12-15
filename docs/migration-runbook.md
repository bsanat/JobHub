# Порядок выполнения миграций

Рабочая база — Neon PostgreSQL 18 (проект `floral-frost-85848358`,
ветка `production`). Vercel миграции не применяет: код и схема обновляются
отдельно. Сначала миграции, потом merge в `main`.

Как проверить: `GET /api/v1/health`. Если схема старше кода, ответ
`503` с кодом `SCHEMA_OUTDATED` и полями `schema.current` / `schema.expected`.
Нужная версия записана в `backend/internal/database/schema.go`
(`ExpectedSchemaVersion`); тест не даст добавить миграцию, не обновив её.

## Локальные миграции

```sh
make migrate-local
```

Локальные миграции работают с PostgreSQL в Docker и используют
`sslmode=disable`.

## Тестовая ветка Neon

1. В консоли Neon создайте ветку от `production` (Branches → Create branch).
2. Возьмите **прямую** строку подключения: хост без `-pooler`, порт 5432,
   `sslmode=require`.
3. Проверьте и примените:

```sh
APP_ENV=staging DATABASE_MIGRATION_URL='<URL ветки>' make migrate-version
APP_ENV=staging DATABASE_MIGRATION_URL='<URL ветки>' make migrate-staging
```

`cmd/migrate` работает только с `APP_ENV=staging` и отказывается от
pooled-хоста Neon и порта 6543.

## Production

1. Создайте в Neon ветку-копию `backup-before-<версия>` от `production`:
   это точка отката.
2. Примените миграции официальной утилитой golang-migrate через прямой хост:

```sh
brew install golang-migrate
cd backend
migrate -path ./migrations -database '<прямой URL production>' version
migrate -path ./migrations -database '<прямой URL production>' up
```

3. Убедитесь, что `/api/v1/health` отвечает `200`, затем мержите PR.

## Правила

- Не запускайте миграции через пулер: ни через хост Neon с `-pooler`,
  ни через порт `6543`. Блокировки golang-migrate через пулер ненадёжны.
- Не используйте `sslmode=disable` для удалённых баз.
- Не переписывайте применённые миграции.
- Не выполняйте down, reset и force на Production; откат — восстановление
  из ветки-копии Neon.
- Разделяйте подключения приложения (`DATABASE_URL`, pooled) и миграций
  (`DATABASE_MIGRATION_URL`, прямое).

Требования к RLS для таблиц описаны в `backend/migrations/README.md`.
