#!/usr/bin/env bash
# Collects vacancies from every source in backend/config/sources.json and hides
# cross-source duplicates. Run it from cron, e.g. every 3 hours:
#   0 */3 * * * /path/to/JobHub/scripts/aggregate-jobs.sh >> /var/log/jobhub-aggregate.log 2>&1
set -euo pipefail
repo_dir=$(cd "$(dirname "$0")/.." && pwd)
set -a
[ -f "$repo_dir/.env" ] && . "$repo_dir/.env"
set +a
config="${JOBHUB_SOURCES_CONFIG:-$repo_dir/backend/config/sources.json}"
[ -f "$config" ] || config="$repo_dir/backend/config/sources.example.json"
cd "$repo_dir/backend"
go run ./cmd/aggregate --config "$config" --ingest
