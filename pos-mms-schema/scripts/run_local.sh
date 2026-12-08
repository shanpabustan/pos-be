#!/usr/bin/env bash
# Local verification without goose: applies the "Up" half of every migration
# with psql, as app_owner. Usage: PGHOST=/tmp PGPORT=5433 scripts/run_local.sh [down]
set -euo pipefail
cd "$(dirname "$0")/.."
DB=${DB:-posmms}
psql -v ON_ERROR_STOP=1 -U postgres -q -f bootstrap/00_roles.sql
psql -U postgres -q -c "DROP DATABASE IF EXISTS $DB" -c "CREATE DATABASE $DB OWNER app_owner"
for f in migrations/*.sql; do
  echo "== up $f"
  awk '/^-- \+goose Down/{exit} {print}' "$f" | psql -v ON_ERROR_STOP=1 -q -o /dev/null -U app_owner -d "$DB" -f -
done
if [[ "${1:-}" == "down" ]]; then
  for f in $(ls -r migrations/*.sql); do
    echo "== down $f"
    awk 'f{print} /^-- \+goose Down/{f=1}' "$f" | psql -v ON_ERROR_STOP=1 -q -o /dev/null -U app_owner -d "$DB" -f -
  done
fi
