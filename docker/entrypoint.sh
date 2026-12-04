#!/bin/sh
# Starts Tradehall in a container. The first `serve` generates an app key, runs migrations, and
# seeds demo data unless SEED_DEMO_DATA is false (then /setup creates the owner); the key and a seeded marker live in the storage volume, so they survive restarts
# and the worker and scheduler containers share them.
set -e

key_file=storage/app/.app_key
seeded_file=storage/app/.seeded

# The app reads .env from its directory; variables from compose take precedence over it.
[ -f .env ] || cp .env.example .env

if [ "$1" = "serve" ]; then
    if [ -z "$APP_KEY" ] && [ ! -s "$key_file" ]; then
        tradehall key:generate --show > "$key_file"
        echo "Generated an app key in the storage volume."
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

if [ "$1" = "serve" ]; then
    # Holds a database lock while migrating, so app replicas that start together take turns.
    tradehall migrate:safely

    if [ "${SEED_DEMO_DATA:-true}" = "true" ] && [ ! -f "$seeded_file" ]; then
        tradehall db:seed --force
        touch "$seeded_file"
        echo "Seeded demo data. Sign in as owner@tradehall.test with password \"password\"."
    fi

    exec tradehall
fi

# The worker and scheduler must not run new code against an old schema, so they wait for the app
# container to finish migrating. In Kubernetes all three can start in the same pod at once.
case "$1" in
    queue:work | schedule:work) tradehall migrate:wait ;;
esac

exec tradehall "$@"
