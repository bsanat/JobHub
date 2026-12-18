package database

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ExpectedSchemaVersion is the newest migration in backend/migrations. The code
// relies on every migration up to it; TestExpectedSchemaVersionMatchesMigrations
// fails when a migration is added without bumping this number.
const ExpectedSchemaVersion = 26

type RowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// SchemaVersion reads the golang-migrate state of the connected database.
func SchemaVersion(ctx context.Context, db RowQuerier) (version int, dirty bool, err error) {
	err = db.QueryRow(ctx, `SELECT version, dirty FROM public.schema_migrations LIMIT 1`).Scan(&version, &dirty)
	return version, dirty, err
}
