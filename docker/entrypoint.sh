#!/bin/sh
# Starts Tradehall in a container. The first `serve` generates an app key, runs migrations, and
# seeds demo data unless SEED_DEMO_DATA is false (then /setup creates the owner); the key and a seeded marker live in the storage volume, so they survive restarts
# and the worker and scheduler containers share them.
#
# `all` (or TRADEHALL_ALL_IN_ONE=true with `serve`) runs the server, a queue worker, and the
# scheduler in this one container, for hosts that charge per service and the one-click templates.
set -e

key_file=storage/app/.app_key
seeded_file=storage/app/.seeded

# The app reads .env from its directory; variables from compose take precedence over it.
[ -f .env ] || cp .env.example .env

# Render, Railway, and DigitalOcean tell the container which port to listen on.
[ -n "${PORT:-}" ] && export SERVER_PORT="$PORT"

# In production Tradehall answers only requests for APP_URL's host, so on hosting platforms that
# give the app an address of their own, default to it until a custom domain sets APP_URL.
if [ -z "${APP_URL:-}" ]; then
    if [ -n "${RENDER_EXTERNAL_URL:-}" ]; then
        export APP_URL="$RENDER_EXTERNAL_URL"
    elif [ -n "${RAILWAY_PUBLIC_DOMAIN:-}" ]; then
        export APP_URL="https://$RAILWAY_PUBLIC_DOMAIN"
    elif [ -n "${FLY_APP_NAME:-}" ]; then
        export APP_URL="https://$FLY_APP_NAME.fly.dev"
    fi
fi

if [ "$1" = "serve" ] && [ "${TRADEHALL_ALL_IN_ONE:-}" = "true" ]; then
    set -- all
fi

if [ "$1" = "serve" ] || [ "$1" = "all" ]; then
    if [ -z "$APP_KEY" ] && [ ! -s "$key_file" ]; then
        tradehall key:generate --show > "$key_file"
        echo "Generated an app key in the storage volume."
        echo "Warning: without a storage volume that outlives this container, set APP_KEY instead, or sign-ins and saved secrets break on the next deploy."
    fi
fi

if [ -z "$APP_KEY" ]; then
    until [ -s "$key_file" ]; do
        echo "Waiting for the app container to generate an app key..."
        sleep 2
    done
    APP_KEY=$(cat "$key_file")
    export APP_KEY
fi

# SQLite creates its database file, but not the folder it goes in.
case "${DATABASE_URL:-}" in
    sqlite:*)
        db_path=${DATABASE_URL#sqlite:}
        db_path=${db_path#//}
        db_path=${db_path%%\?*}
        [ "$db_path" = ":memory:" ] || mkdir -p "$(dirname "$db_path")"
        ;;
esac

# Restarts a long-running command whenever it exits, until this shell is told to stop.
keep_running() {
    trap 'kill -TERM "$child" 2>/dev/null; wait "$child"; exit 0' TERM
    while :; do
        tradehall "$@" &
        child=$!
        wait "$child" || true
        echo "tradehall $* stopped; starting it again in 5 seconds."
        sleep 5
    done
}

if [ "$1" = "serve" ] || [ "$1" = "all" ]; then
    # Holds a database lock while migrating, so app replicas that start together take turns.
    tradehall migrate:safely

    if [ "${SEED_DEMO_DATA:-true}" = "true" ] && [ ! -f "$seeded_file" ]; then
        tradehall db:seed --force
        touch "$seeded_file"
        echo "Seeded demo data. Sign in as owner@tradehall.test with password \"password\"."
    fi

    [ "$1" = "serve" ] && exec tradehall

    # Migrations are done, so the worker and scheduler can start straight away. Stopping the
    # container stops all three gracefully; if the server exits, the others stop with it.
    set +e
    keep_running queue:work &
    worker=$!
    keep_running schedule:work &
    scheduler=$!
    tradehall &
    server=$!
    trap 'kill -TERM "$server" "$worker" "$scheduler" 2>/dev/null' TERM INT
    wait "$server"
    status=$?
    kill -TERM "$server" "$worker" "$scheduler" 2>/dev/null
    wait
    exit "$status"
fi

# The worker and scheduler must not run new code against an old schema, so they wait for the app
# container to finish migrating. In Kubernetes all three can start in the same pod at once.
case "$1" in
    queue:work | schedule:work) tradehall migrate:wait ;;
esac

exec tradehall "$@"
