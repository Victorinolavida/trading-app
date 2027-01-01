#!/bin/sh
# Manage the monolith database: one database with a schema per module.
#
#   db.sh up      create the database and schemas, apply pending migrations
#   db.sh status  show applied and pending migrations
#   db.sh seed    load the UDI quotes and securities (safe to run again)
#
# The migrations are the ones each module already owns. Set DATABASE_URL to use
# another server. Needs dbmate; seed also needs psql or the local container.
set -eu

cd "$(dirname "$0")/.."
url=${DATABASE_URL:-postgres://postgres:postgres@localhost:5432/trading_app?sslmode=disable}
container=${PG_CONTAINER:-trading-postgres}
securities=securities/internal/adapters/out/postgres

# dbmate creates the schema in search_path and keeps its migrations table there.
with_schema() {
    case "$url" in
        *\?*) echo "$url&search_path=$1" ;;
        *) echo "$url?search_path=$1" ;;
    esac
}

each_module() {
    for module in users securities orders notifications; do
        echo "== $module"
        dbmate --url "$(with_schema "$module")" --no-dump-schema \
            --migrations-dir "$module/internal/adapters/out/postgres/migrations" "$@"
    done
}

# The seed files use unqualified names, so every session sets search_path.
run_psql() {
    if command -v psql >/dev/null 2>&1; then
        PGOPTIONS='-c search_path=securities' psql "$url" -q -v ON_ERROR_STOP=1 "$@"
    else
        docker exec -i -e PGOPTIONS='-c search_path=securities' "$container" \
            psql "$url" -q -v ON_ERROR_STOP=1 "$@"
    fi
}

case "${1:-}" in
    up) each_module up ;;
    status) each_module status ;;
    seed)
        run_psql -c 'CREATE TEMP TABLE udi_seed (date date, value numeric)' \
            -c '\copy udi_seed (date, value) FROM STDIN WITH (FORMAT csv, HEADER true)' \
            -c 'INSERT INTO udi_values (date, value) SELECT date, value FROM udi_seed ON CONFLICT (date) DO NOTHING' \
            < "$securities/seed_data/udi.csv"
        for file in "$securities"/seeds/*.sql; do
            run_psql < "$file"
        done
        ;;
    *)
        echo "usage: db.sh up|status|seed" >&2
        exit 2
        ;;
esac
