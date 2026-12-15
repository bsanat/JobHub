<p align="center">
  <img src="frontend/public/brand/jobhub-logo.png" alt="Логотип JobHub" width="320">
</p>

# JobHub

JobHub — сайт вакансий для Казахстана. Соискатели ищут работу, сохраняют
вакансии, заполняют профиль и отправляют отклики. Работодатели управляют
компанией, публикуют вакансии и рассматривают кандидатов. Интерфейс
доступен на казахском и русском языках.



## Что работает

- Публичный каталог вакансий и компаний, поиск, сортировка и отдельные
  страницы вакансий и компаний.
- Регистрация соискателя и работодателя с подтверждением email через Neon
  Auth OTP, сессии в HttpOnly-cookie и защита изменяющих запросов CSRF-заголовком.
- Админ-раздел `/admin`: модерация вакансий JobHub, приостановка компаний и
  журнал действий администраторов.
- Кабинет работодателя: создание, редактирование, публикация, приостановка,
  закрытие вакансий и просмотр откликов своей компании.
- Профиль соискателя, сохранённые вакансии, подписки на компании, PDF-резюме
  и отклики с сохранением версии резюме на момент отправки.
- Импортируемые вакансии и вакансии JobHub обрабатываются по разным правилам:
  на внешнюю вакансию отклик ведёт к источнику, на собственную — внутри сайта.
- Автоматическая публикация подходящих вакансий в Telegram-канал
  [@jobhu_test_jobs_2026](https://t.me/jobhu_test_jobs_2026) после
  одобрения и появления в публичном каталоге. Повторные сообщения
  блокируются записью в базе данных.

## Архитектура

| Компонент | Технологии | Production |
| --- | --- | --- |
| Frontend | React, TypeScript, Vite, TanStack Query, React Router, i18next | Сервис Vercel `/` |
| Backend | Go, Gin, pgx, sqlc | Сервис Vercel `/api/...` |
| Данные | PostgreSQL 18, миграции golang-migrate | Neon, проект `floral-frost-85848358`, ветка `production` |
| Приватные PDF-резюме | S3-совместимое хранилище | Закрытый bucket Neon Object Storage `uploads` |
| Telegram publisher | Go webhook, `cmd/telegram-publisher` | Триггеры `pg_net`/`pg_cron` работали в Supabase и на Neon не перенесены; publisher выключен |

Секреты находятся только в серверных переменных Vercel и,
для резервного GitHub Actions workflow, в GitHub Secrets. Frontend не
подключается к базе напрямую. Подробнее: [документация publisher](docs/telegram-publisher-webhook.md).

## Локальная разработка

Нужны Go 1.25+, Node.js 22.12+, npm и локальный PostgreSQL 16+ (например,
`brew install postgresql@16`). Docker не нужен.

```bash
cp .env.example .env
```

В `.env` укажите `DATABASE_URL` на локальную базу. Имя базы должно
соответствовать шаблону `jobhub_*_poc_*`, иначе seed откажется её заполнять:

```bash
createdb jobhub_local_poc_dev
```

```bash
make dev-native
```

`make dev-native` применяет новые миграции, заполняет демо-данные (10 компаний,
вакансии и три входа: `seeker@jobhub.local`, `employer@jobhub.local`,
`admin@jobhub.local`, пароль — `JOBHUB_DEMO_PASSWORD` из `.env`) и запускает
backend и frontend. Без Neon Auth (`NEON_AUTH_BASE_URL`, `VITE_NEON_AUTH_URL`) локальная
регистрация работает без кода из письма — только при `APP_ENV=development` и
локальной базе `jobhub_*_poc_*`; вход через Google в этом режиме скрыт. `make dev` запускает то же против уже
подготовленной базы из `DATABASE_URL`.

- Сайт: <http://localhost:5173>
- Проверка API: <http://localhost:8080/api/v1/health>

Остановите процессы через `Ctrl+C`. Docker-режим для отдельной локальной
PostgreSQL-базы сохранён как `make dev-docker`; для остановки контейнеров
используйте `make local-down`. Не направляйте seed-команды и разрушающие тесты
на тестовые ветки или Production-ветку Neon.

Если backend уже запущен отдельно, не поднимайте второй процесс на том же
порту. Команды локальной разработки перечислены в
[справочнике](docs/developer-command-reference.md).

## Конфигурация Production

Проект Vercel развёрнут из репозитория как два сервиса (`frontend` и
`backend`). [`vercel.json`](vercel.json) направляет `/api/...` в Go backend,
а остальные публичные пути — во frontend. Backend использует ветку
`production` в Neon. При изменении переменных Vercel требуется новый
deployment. Vercel не применяет миграции: применяйте их на Neon до merge в
`main` (см. [инструкцию](docs/migration-runbook.md)). Если база отстала от
кода, `/api/v1/health` отвечает `503 SCHEMA_OUTDATED` с текущей и нужной версией.

Главные серверные переменные Vercel Production:

| Переменная | Назначение |
| --- | --- |
| `DATABASE_URL` | Подключение Go API к Neon (pooled-хост `-pooler`) |
| `PGX_QUERY_EXEC_MODE` | Режим pgx для используемого типа подключения |
| `FRONTEND_ORIGIN` | Разрешённый адрес frontend |
| `NEON_AUTH_BASE_URL`, `VITE_NEON_AUTH_URL` | Neon Auth: обязательное подтверждение email и Google OAuth |
| `AWS_ENDPOINT_URL_S3`, `AWS_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | Приватные резюме в Neon Object Storage, bucket `uploads`; ключи только на сервере |
| `TELEGRAM_BOT_TOKEN` | Отправка сообщений через Telegram Bot API |
| `TELEGRAM_WEBHOOK_SECRET` | Проверка вызовов внутреннего publisher endpoint |
| `TELEGRAM_PUBLIC_CHANNEL_ID`, `TELEGRAM_PUBLIC_CHANNEL_USERNAME` | Канал публикации |
| `JOBHUB_PUBLIC_BASE_URL` | Основа ссылки на вакансию в сообщении |

Не копируйте реальные значения из `.env` в код, README или frontend
`VITE_*` переменные. Для миграций используйте отдельное
`DATABASE_MIGRATION_URL` и правила из [инструкции](docs/migration-runbook.md).
Переменные и шаги настройки Telegram подробно описаны в
[документации publisher](docs/telegram-publisher-webhook.md).

## Правила видимости вакансий

Вакансия JobHub видна публично, только если опубликована, одобрена
модерацией, не удалена и не просрочена, а компания и её владелец активны.
Импортируемые вакансии дополнительно зависят от состояния и прав
источника. Черновики, приостановленные и закрытые вакансии не попадают в
публичный каталог. Общие правила описаны в
[заметке о видимости](docs/job-visibility-rules.md).

## Документация

Навигация по темам: [docs/documentation-index.md](docs/documentation-index.md).
В ней есть инструкции по разработке, API, безопасности, источникам
вакансий, миграциям и Telegram publisher.

## Безопасность и ограничения

- `.env` и настоящие ключи не должны попадать в Git.
- Доступ к приватным резюме и откликам проверяет Go backend; скрытая кнопка
  в интерфейсе не является проверкой прав.
- Frontend не подключается к базе: схема `jobhub` доступна только Go API,
  на всех таблицах включён RLS.
- Для внешних источников нужны отдельно подтверждённые права на хранение,
  показ и повторную публикацию вакансий.
- В Production размер PDF ограничен лимитом запроса Vercel; локальный лимит
  может отличаться. Проверяйте действующие ограничения перед загрузкой.
