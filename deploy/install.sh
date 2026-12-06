#!/bin/sh
# Installs Tradehall on a Linux server with Docker Compose, or updates an install it made before.
#
#   curl -fsSL https://raw.githubusercontent.com/Hudsonville-Digital-Foundry/Tradehall/main/deploy/install.sh | sudo sh
#
# Settings, all optional (pass them to sh, e.g. `| sudo TRADEHALL_DOMAIN=portal.example.com sh`):
#   TRADEHALL_DOMAIN   serve on this domain over HTTPS (its DNS must point here); asked if not set
#   TRADEHALL_DIR      where the compose file, .env, and nothing else live (default /opt/tradehall)
#   TRADEHALL_VERSION  image tag: latest (default), a release such as 0.3.1, or main for edge builds
#   TRADEHALL_REF      git ref to download deploy/compose.yml from (default main), or skip to
#                      use the compose.yml already in TRADEHALL_DIR
#   GHCR_USER, GHCR_TOKEN  sign in to ghcr.io first, while the image is private
#   APP_PORT           port for plain HTTP when there's no domain (default 8000)
#   TRADEHALL_YES=1    don't ask before installing Docker
#
# Running it again keeps .env and the data, pulls the newest image for TRADEHALL_VERSION, and
# restarts Tradehall, so it doubles as the update command.
set -eu

dir=${TRADEHALL_DIR:-/opt/tradehall}
ref=${TRADEHALL_REF:-main}
compose_url="https://raw.githubusercontent.com/Hudsonville-Digital-Foundry/Tradehall/$ref/deploy/compose.yml"

say() { printf '\033[1m%s\033[0m\n' "$*"; }
fail() { printf 'Error: %s\n' "$*" >&2; exit 1; }

# Reads an answer from the terminal even when this script arrives through a pipe.
ask() {
    answer=""
    if (exec < /dev/tty) 2> /dev/null; then
        printf '%s' "$1" > /dev/tty
        read -r answer < /dev/tty || true
    fi
}

random() { head -c "$1" /dev/urandom | base64 | tr -d '\n'; }

[ "$(uname -s)" = "Linux" ] || fail "this script installs on Linux. On a Mac or Windows, use docker compose from a checkout (see the README)."
[ "$(id -u)" = "0" ] || fail "run it as root, for example: curl -fsSL ... | sudo sh"
command -v curl > /dev/null || fail "curl is needed."

if ! command -v docker > /dev/null; then
    if [ "${TRADEHALL_YES:-}" != "1" ]; then
        ask "Docker isn't installed. Install it now with Docker's script from get.docker.com? [Y/n] "
        case "$answer" in [nN]*) fail "Tradehall needs Docker with the compose plugin." ;; esac
    fi
    say "Installing Docker..."
    curl -fsSL https://get.docker.com | sh
fi
docker compose version > /dev/null 2>&1 || fail "Docker's compose plugin is missing. Install docker-compose-plugin and run this again."

mkdir -p "$dir"
cd "$dir"

if [ "$ref" = "skip" ]; then
    [ -f compose.yml ] || fail "TRADEHALL_REF=skip needs $dir/compose.yml in place already."
else
    say "Downloading the compose file..."
    curl -fsSL "$compose_url" -o compose.yml.new ||
        fail "couldn't download $compose_url. While the repository is private, copy deploy/compose.yml to $dir/compose.yml by hand and run this with TRADEHALL_REF=skip."
    mv compose.yml.new compose.yml
fi

if [ ! -f .env ]; then
    domain=${TRADEHALL_DOMAIN:-}
    if [ -z "$domain" ]; then
        ask "Domain for Tradehall, such as portal.example.com (leave empty to use http://<this server>:8000 for now): "
        domain=$answer
    fi

    {
        echo "# Written by deploy/install.sh. Tradehall's settings are listed in .env.example in the repository."
        echo "TRADEHALL_VERSION=${TRADEHALL_VERSION:-latest}"
        echo "APP_ENV=production"
        echo "APP_DEBUG=false"
        echo "APP_KEY=base64:$(random 32)"
        echo "POSTGRES_PASSWORD=$(random 24 | tr -d '/+=')"
        # The first visit to /setup creates the owner account. Demo data would add a public demo login.
        echo "SEED_DEMO_DATA=false"
        if [ -n "$domain" ]; then
            echo "TRADEHALL_DOMAIN=$domain"
            echo "APP_URL=https://$domain"
            echo "COMPOSE_PROFILES=https"
            # Only Caddy can reach the app port, so trusting whichever proxy calls is safe here.
            echo "TRUSTED_PROXIES=*"
            echo "SESSION_SECURE_COOKIE=true"
        else
            # Tradehall answers only requests for APP_URL's host, so it needs the address people will use.
            ip=$(curl -fsS4 --max-time 5 https://api.ipify.org 2> /dev/null || hostname -I | cut -d' ' -f1)
            echo "APP_URL=http://$ip:${APP_PORT:-8000}"
            echo "APP_BIND=0.0.0.0"
            echo "APP_PORT=${APP_PORT:-8000}"
        fi
        echo
        echo "# Email. Set it up in Settings > Email, or here (see docs/sending-email.md)."
        echo "# Until then, emails only go to the log."
        echo "MAIL_MAILER="
        echo "MAIL_FROM_ADDRESS=hello@example.com"
        echo "MAIL_SMTP_HOST="
        echo "MAIL_SMTP_PORT=587"
        echo "MAIL_SMTP_USERNAME="
        echo "MAIL_SMTP_PASSWORD="
        echo
        echo "# Optional: online payments and AI agents."
        echo "STRIPE_SECRET="
        echo "STRIPE_WEBHOOK_SECRET="
        echo "ANTHROPIC_API_KEY="
        echo "TRADEHALL_UPDATE_TOKEN="
    } > .env
    chmod 600 .env
    say "Wrote $dir/.env. Keep a copy of APP_KEY somewhere safe: backups are unreadable without it."
elif [ -n "${TRADEHALL_VERSION:-}" ]; then
    sed -i "s/^TRADEHALL_VERSION=.*/TRADEHALL_VERSION=$TRADEHALL_VERSION/" .env
fi

if [ -n "${GHCR_TOKEN:-}" ]; then
    printf '%s' "$GHCR_TOKEN" | docker login ghcr.io -u "${GHCR_USER:-token}" --password-stdin
fi

say "Starting Tradehall..."
docker compose pull --ignore-pull-failures
docker compose up -d --wait

url=$(sed -n 's/^APP_URL=//p' .env)
say "Tradehall is running at $url"
echo "It answers only on that address. To use another one, change APP_URL in $dir/.env and run: docker compose up -d"
cat <<EOF

Next steps:
  1. Open $url/setup to create the owner account. It asks for a setup token, which is in the log:
       cd $dir && docker compose logs app | grep 'Finish setup'
  2. Set up email in Settings > Email (any SMTP server, such as SendGrid).
  3. Back up the postgres volume and $dir/.env.

To update later, run this script again, or: cd $dir && docker compose pull && docker compose up -d
EOF
