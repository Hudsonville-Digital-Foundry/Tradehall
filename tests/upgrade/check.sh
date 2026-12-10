#!/usr/bin/env bash
# Upgrades a database made by a past release to a new build, the way a real install updates.
#
#   tests/upgrade/check.sh <from-version> <postgres|sqlite> <new-image>
#
# It starts the published image for <from-version> on an empty database, which migrates and seeds
# the demo data, then stops it and starts <new-image> on the same database and storage volume. The
# new build must migrate with migrate:safely, leave no migration pending, record its own version,
# keep every row the old release had, and serve the main pages to the demo owner and client.
# .github/workflows/upgrade.yml runs it for a few past releases; see docs/releasing.md.
set -euo pipefail

from=${1:?usage: check.sh <from-version> <postgres|sqlite> <new-image>}
database=${2:?usage: check.sh <from-version> <postgres|sqlite> <new-image>}
new_image=${3:?usage: check.sh <from-version> <postgres|sqlite> <new-image>}
old_image=${OLD_IMAGE_REPOSITORY:-ghcr.io/hudsonville-digital-foundry/tradehall}:$from
expected=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' "$(dirname "$0")/../../updates/updates.go")
port=${UPGRADE_PORT:-8000}
url=http://127.0.0.1:$port

# Tables whose rows come and go on their own (sessions, cache, queued jobs, run history), so a
# smaller count after the update isn't lost data.
volatile='^(sessions|cache|cache_locks|jobs|job_batches|failed_jobs|rate_limits|monitoring_.*)$'

name=tradehall-upgrade-$$
work=$(mktemp -d)
network=$name
volume=$name-storage
postgres=$name-postgres

cleanup() {
    docker rm -f "$name-old" "$name-new" "$postgres" >/dev/null 2>&1 || true
    docker volume rm "$volume" >/dev/null 2>&1 || true
    docker network rm "$network" >/dev/null 2>&1 || true
    rm -rf "$work"
}
trap cleanup EXIT

step() { printf '\n==> %s\n' "$*"; }
fail() {
    echo "::error::$*"
    exit 1
}

docker network create "$network" >/dev/null
docker volume create "$volume" >/dev/null

case "$database" in
    postgres)
        docker run -d --name "$postgres" --network "$network" \
            -e POSTGRES_USER=tradehall -e POSTGRES_PASSWORD=password -e POSTGRES_DB=tradehall \
            "${POSTGRES_IMAGE:-postgres:17-alpine}" >/dev/null
        until docker exec "$postgres" pg_isready -U tradehall -d tradehall >/dev/null 2>&1; do sleep 1; done
        database_url=postgres://tradehall:password@$postgres:5432/tradehall
        ;;
    sqlite)
        database_url=sqlite:///app/storage/database/tradehall.sqlite
        ;;
    *) fail "unknown database $database: use postgres or sqlite" ;;
esac

# Starts an image the way deploy/compose.yml does and waits until it answers.
start() {
    local container=$1 image=$2
    docker run -d --name "$container" --network "$network" -p "127.0.0.1:$port:8000" \
        -v "$volume:/app/storage" \
        -e DATABASE_URL="$database_url" -e APP_URL="$url" -e TRADEHALL_INSTALL=compose \
        "$image" serve >/dev/null

    for _ in $(seq 120); do
        if curl -fsS -o /dev/null "$url/up" 2>/dev/null; then
            return 0
        fi
        if [ "$(docker inspect -f '{{.State.Running}}' "$container")" != true ]; then
            break
        fi
        sleep 2
    done

    docker logs "$container" 2>&1 | tail -60
    fail "$image didn't start"
}

# Prints "table count" for every table, sorted. SQLite is read from a copy of its folder, taken
# while the container is stopped.
row_counts() {
    case "$database" in
        postgres)
            docker exec "$postgres" psql -U tradehall -d tradehall -At -F ' ' -c "
                select table_name,
                       (xpath('/row/c/text()', query_to_xml(format('select count(*) as c from %I', table_name), false, true, '')))[1]::text
                from information_schema.tables
                where table_schema = 'public' and table_type = 'BASE TABLE'
                order by table_name"
            ;;
        sqlite)
            local copy=$work/sqlite-$1
            docker cp -q "$1:/app/storage/database" "$copy"
            sqlite "$copy/tradehall.sqlite" "select name from sqlite_master where type = 'table' and name not like 'sqlite_%' order by name" |
                while read -r table; do
                    echo "$table $(sqlite "$copy/tradehall.sqlite" "select count(*) from \"$table\"")"
                done
            ;;
    esac
}

# Runs SQL on a SQLite file and prints each row space-separated, with Python so no sqlite3 CLI is needed.
sqlite() {
    python3 -c 'import sqlite3, sys
for row in sqlite3.connect(sys.argv[1]).execute(sys.argv[2]):
    print(*row)' "$1" "$2"
}

query() {
    case "$database" in
        postgres) docker exec "$postgres" psql -U tradehall -d tradehall -At -c "$1" ;;
        sqlite)
            local copy=$work/sqlite-query
            rm -rf "$copy"
            docker cp -q "$name-new:/app/storage/database" "$copy"
            sqlite "$copy/tradehall.sqlite" "$1"
            ;;
    esac
}

# Signs in with a fresh cookie jar, the way the login form does.
sign_in() {
    local jar=$work/$1.cookies email=$2
    rm -f "$jar"
    curl -fsS -c "$jar" -b "$jar" -o /dev/null "$url/login"
    local token
    token=$(awk '$6 == "XSRF-TOKEN" { print $7 }' "$jar" | python3 -c 'import sys, urllib.parse; print(urllib.parse.unquote(sys.stdin.read().strip()))')
    local status
    status=$(curl -sS -c "$jar" -b "$jar" -o /dev/null -w '%{http_code}' \
        -H "X-XSRF-TOKEN: $token" -H 'Content-Type: application/json' \
        --data "{\"email\":\"$email\",\"password\":\"password\"}" "$url/login")
    case "$status" in
        200 | 302 | 303) ;;
        *) fail "signing in as $email answered $status" ;;
    esac
}

# Every path must answer 200 with an Inertia page; a redirect to /login means the session was lost.
pages() {
    local jar=$work/$1.cookies failed=0
    shift
    for path in "$@"; do
        local body=$work/page status
        status=$(curl -sS -b "$jar" -o "$body" -w '%{http_code}' "$url$path")
        if [ "$status" = 200 ] && grep -q 'data-page=' "$body"; then
            echo "  ok   $status $path"
        else
            echo "  FAIL $status $path"
            failed=1
        fi
    done
    [ "$failed" = 0 ] || fail "pages failed after updating from $from"
}

step "Start Tradehall $from on an empty $database database and seed the demo data"
docker pull -q "$old_image" >/dev/null
start "$name-old" "$old_image"
sign_in owner owner@tradehall.test
pages owner / /clients
docker stop -t 30 "$name-old" >/dev/null
row_counts "$name-old" >"$work/before"
echo "$(wc -l <"$work/before") tables, $(awk '{ sum += $2 } END { print sum }' "$work/before") rows"

step "Update to $new_image"
start "$name-new" "$new_image"
docker logs "$name-new" 2>&1 | grep -iE 'migrat' || true

step "Check the schema is current"
docker exec "$name-new" tradehall migrate:wait --timeout 5 || fail "migrations are still pending after the update"
recorded=$(query "select value from settings where key = 'system.version'" | tr -d '"')
echo "Recorded version: $recorded"
[ "$recorded" = "$expected" ] || fail "the database records version '$recorded', expected $expected"

step "Check the pages, signed in as the demo owner and client"
sign_in owner owner@tradehall.test
client=$(query "select id from clients order by id limit 1")
invoice=$(query "select id from invoices order by id limit 1")
ticket=$(query "select id from tickets order by id limit 1")
project=$(query "select id from projects order by id limit 1")
pages owner / /clients "/clients/$client" /invoices "/invoices/$invoice" /quotes /tickets "/tickets/$ticket" \
    /projects "/projects/$project" /monitoring /settings /settings/updates
sign_in client client@tradehall.test
pages client /portal /portal/tickets /portal/invoices

step "Check no rows went missing"
docker stop -t 30 "$name-new" >/dev/null
row_counts "$name-new" >"$work/after"
lost=0
# Tables a migration renamed on purpose: old name, then new name.
declare -A renamed=([domain_connections]=cloudflare_connections)
while read -r table before; do
    after=$(awk -v t="${renamed[$table]:-$table}" '$1 == t { print $2 }' "$work/after")
    if [ -z "$after" ]; then
        echo "  table $table is gone ($before rows before)"
        lost=1
    elif [ "$after" -lt "$before" ] && ! [[ $table =~ $volatile ]]; then
        echo "  table $table has $after rows, $before before"
        lost=1
    fi
done <"$work/before"
[ "$lost" = 0 ] || fail "rows went missing updating from $from"
echo "$(wc -l <"$work/after") tables, $(awk '{ sum += $2 } END { print sum }' "$work/after") rows; nothing lost"

printf '\nTradehall %s upgraded to %s on %s.\n' "$from" "$recorded" "$database"
