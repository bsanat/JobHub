#!/bin/sh
# Local development without Docker: applies pending migrations to the PostgreSQL database in
# DATABASE_URL (a local jobhub_*_poc_* database), seeds demo data, then starts backend + frontend.
set -eu
export PGOPTIONS="-c client_min_messages=warning"

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo_dir=$(dirname "$script_dir")
for command_name in psql go npm; do
	command -v "$command_name" >/dev/null 2>&1 || { echo "Required command is missing: $command_name" >&2; exit 1; }
done
[ -f "$repo_dir/.env" ] || { echo "Copy .env.example to .env and set DATABASE_URL first." >&2; exit 1; }
set -a
. "$repo_dir/.env"
set +a
case "${DATABASE_URL:-}" in
	*localhost*|*127.0.0.1*) ;;
	*) echo "dev-native only runs against a local DATABASE_URL." >&2; exit 1 ;;
esac

if ! psql "$DATABASE_URL" -X -Atqc 'SELECT 1' >/dev/null 2>&1; then
	echo "Cannot connect to DATABASE_URL. Create the database first, for example: createdb <name>" >&2
	exit 1
fi

# Same bookkeeping table as golang-migrate, so `make migrate-local` stays compatible.
psql "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 -c 'CREATE TABLE IF NOT EXISTS public.schema_migrations (version bigint PRIMARY KEY, dirty boolean NOT NULL)'
current=$(psql "$DATABASE_URL" -X -Atqc 'SELECT COALESCE(max(version), 0) FROM public.schema_migrations WHERE NOT dirty')
for file in "$repo_dir"/backend/migrations/*.up.sql; do
	version=$(basename "$file" | sed 's/_.*//' | sed 's/^0*//')
	[ "$version" -gt "$current" ] || continue
	echo "Applying $(basename "$file")"
	# Each migration runs in one transaction, as golang-migrate does.
	psql "$DATABASE_URL" -X -q -1 -v ON_ERROR_STOP=1 -f "$file" \
		-c "DELETE FROM public.schema_migrations; INSERT INTO public.schema_migrations VALUES ($version, false)" >/dev/null
done

(cd "$repo_dir/backend" && APP_ENV=development go run ./cmd/seed-demo)
exec "$script_dir/dev-neon.sh"
