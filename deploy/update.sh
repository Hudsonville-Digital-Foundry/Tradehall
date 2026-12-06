#!/bin/sh
# Updates a Tradehall server that deploy/install.sh set up, and goes back if the new version
# doesn't start. install.sh puts this file in /opt/tradehall, next to compose.yml and .env.
#
#   sudo /opt/tradehall/update.sh 0.4.2      update to a release
#   sudo /opt/tradehall/update.sh --rollback go back to the version that ran before the last update
#   sudo /opt/tradehall/update.sh --pending  install the update Tradehall asked for (systemd runs this)
#
# Options, before the version:
#   --skip-backup      don't back up the database first (only when Tradehall itself won't start)
#   --allow-downgrade  install an older release than the one running
#
# An update downloads the release's image, backs up the database with Tradehall's own backup
# command (so it lands wherever Settings > Backups sends backups), restarts Tradehall on the new
# image, and waits for it to report healthy. The app runs new migrations as it starts. If it doesn't
# come up, this puts the previous image and compose file back. Migrations always leave the schema
# usable by the previous release (docs/releasing.md), so going back one release is safe.
#
# Tradehall can't reach Docker from its container. It asks for an update by writing
# updater/request.json, which a systemd path unit (or cron, without systemd) watches, and reads how
# it's going from updater/status.json and updater/update.log.
set -eu

UPDATER_VERSION=1

dir=${TRADEHALL_DIR:-$(cd "$(dirname "$0")" && pwd)}
state="$dir/updater"
raw=${TRADEHALL_RAW_URL:-https://raw.githubusercontent.com/Hudsonville-Digital-Foundry/Tradehall}
wait_for=${TRADEHALL_UPDATE_TIMEOUT:-600}
log_file="$state/update.log"

now() { date -u +%Y-%m-%dT%H:%M:%SZ; }

log() {
    line="$(date -u +%H:%M:%S) $*"
    echo "$line"
    echo "$line" >> "$log_file"
}

# Runs a command, copying its output to the log, and returns its exit status.
run() {
    log "\$ $*"
    rc_file="$state/.rc"
    { "$@" 2>&1; echo $? > "$rc_file"; } | while IFS= read -r line; do
        echo "  $line"
        echo "  $line" >> "$log_file"
    done
    return "$(cat "$rc_file")"
}

json() { printf '"%s"' "$(printf '%s' "$1" | tr -d '\r\t' | tr '\n' ' ' | sed 's/\\/\\\\/g; s/"/\\"/g')"; }

id="" from="" to="" by="" started="" backup=""
# Where roll_back finds what to go back to: the attempt.* files during an update, and
# previous and compose.yml.previous (the last update that worked) for --rollback.
prefix=""

status() {
    finished=null
    case "$1" in done | failed | rolled_back) finished="\"$(now)\"" ;; esac
    printf '{"id":%s,"state":%s,"from":%s,"to":%s,"requested_by":%s,"started_at":%s,"finished_at":%s,"message":%s,"backup":%s}\n' \
        "$(json "$id")" "$(json "$1")" "$(json "$from")" "$(json "$to")" "$(json "$by")" "\"$started\"" "$finished" \
        "$(json "${2:-}")" "$(json "$backup")" > "$state/.status.tmp"
    mv "$state/.status.tmp" "$state/status.json"
    [ -z "${2:-}" ] || log "$2"
}

env_version() { sed -n 's/^TRADEHALL_VERSION=//p' .env | tail -1; }

set_env_version() {
    if grep -q '^TRADEHALL_VERSION=' .env; then
        sed -i "s/^TRADEHALL_VERSION=.*/TRADEHALL_VERSION=$1/" .env
    else
        echo "TRADEHALL_VERSION=$1" >> .env
    fi
}

is_release() { echo "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'; }

# newer A B: A is a later release than B.
newer() { [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -1)" = "$1" ]; }

# The version the app container runs, from the image's label, or .env's tag (such as latest).
running_version() {
    container=$(docker compose ps -q app 2> /dev/null || true)
    if [ -n "$container" ]; then
        label=$(docker inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$container" 2> /dev/null || true)
        if is_release "$label"; then
            echo "$label"
            return
        fi
    fi
    env_version
}

# Waits for every service to be up: the app healthy, and the worker and scheduler still running
# (not restarting) a little later.
start_and_check() {
    run timeout "$wait_for" docker compose up -d --wait --remove-orphans || return 1
    sleep 10
    for service in app worker scheduler; do
        if [ -z "$(docker compose ps -q --status running "$service")" ]; then
            log "The $service container isn't running."
            run docker compose logs --tail 40 "$service" || true
            return 1
        fi
    done
}

register() {
    printf '{"version":"%s","systemd":%s,"installed_at":"%s"}\n' "$UPDATER_VERSION" "$1" "$(now)" > "$state/updater.json"
}

install_next_updater() {
    next="$state/update.sh.next"
    [ -s "$next" ] || return 0
    if sh -n "$next" 2> /dev/null; then
        chmod 755 "$next"
        # A new file, not an edit in place: the shell running this one keeps reading the old file.
        mv "$next" "$dir/update.sh"
        log "Installed the updater from $to."
    else
        rm -f "$next"
    fi
}

update() {
    to=$1
    from=$(running_version)
    before=$(env_version)
    started=$(now)
    : > "$log_file"
    status starting "Updating Tradehall from $from to $to."

    if ! is_release "$to"; then
        status failed "$to isn't a release version, such as 0.4.2."
        return 1
    fi
    if is_release "$from" && ! newer "$to" "$from" && [ "$allow_downgrade" != 1 ]; then
        status failed "$to isn't newer than $from. Run update.sh --allow-downgrade $to to install it anyway, or update.sh --rollback to go back."
        return 1
    fi

    status pulling "Downloading Tradehall $to."
    if ! run docker pull -q "$image:$to"; then
        status failed "Couldn't download $image:$to, so nothing changed."
        return 1
    fi
    # The compose file and this updater come from the same release, when the repository is public.
    rm -f "$state/compose.yml.next" "$state/update.sh.next"
    # A SQLite install (TRADEHALL_DATABASE=sqlite in .env) runs the release's compose.sqlite.yml.
    compose_file=compose.yml
    [ "$(sed -n 's/^TRADEHALL_DATABASE=//p' .env | tail -1)" = sqlite ] && compose_file=compose.sqlite.yml
    curl -fsSL --max-time 30 "$raw/v$to/deploy/$compose_file" -o "$state/compose.yml.next" 2> /dev/null ||
        { rm -f "$state/compose.yml.next"; log "Keeping the current compose file (couldn't download the release's)."; }
    curl -fsSL --max-time 30 "$raw/v$to/deploy/update.sh" -o "$state/update.sh.next" 2> /dev/null ||
        rm -f "$state/update.sh.next"

    if [ "$skip_backup" = 1 ]; then
        log "Skipping the backup (--skip-backup)."
    else
        status backing_up "Backing up the database."
        if ! run docker compose exec -T app tradehall backup:run; then
            status failed "The backup failed, so nothing changed. Fix backups under Settings > Backups, or run update.sh --skip-backup $to if Tradehall won't start."
            return 1
        fi
        backup=$(sed -n 's/.*Backed up the database to \([^ ]*\) .*/\1/p' "$log_file" | tail -1)
    fi

    # Keep what's running now, so --rollback and a failed start can put it back.
    old_image=$(docker inspect -f '{{.Image}}' "$(docker compose ps -q app 2> /dev/null)" 2> /dev/null || true)
    rollback_to=$before
    if [ -n "$old_image" ]; then
        docker tag "$old_image" "$image:rollback"
        is_release "$before" || rollback_to=rollback
    fi
    # Recorded as "previous" only once the update works, so a failed update doesn't replace the
    # version --rollback goes back to.
    prefix="$state/attempt."
    cp compose.yml "${prefix}compose.yml"
    printf 'VERSION=%s\nLABEL=%s\n' "$rollback_to" "$from" > "${prefix}previous"

    status restarting "Restarting Tradehall on $to. It runs new migrations as it starts."
    set_env_version "$to"
    if [ -s "$state/compose.yml.next" ]; then
        cp "$state/compose.yml.next" compose.yml
        if ! docker compose config -q 2> /dev/null; then
            log "The release's compose file doesn't work with this .env; keeping the current one."
            cp "$state/compose.yml.previous" compose.yml
        fi
    fi

    if start_and_check; then
        status checking "Tradehall $to is healthy."
        mv "${prefix}previous" "$state/previous"
        mv "${prefix}compose.yml" "$state/compose.yml.previous"
        install_next_updater
        docker image prune -f > /dev/null 2>&1 || true
        status done "Tradehall $to is running."
        return 0
    fi

    rc=0
    roll_back "Tradehall $to didn't start" || rc=$?
    rm -f "${prefix}previous" "${prefix}compose.yml"
    return "$rc"
}

roll_back() {
    reason=$1
    [ -f "${prefix}previous" ] || { status failed "$reason, and there's no earlier version recorded to go back to."; return 1; }
    rollback_to=$(sed -n 's/^VERSION=//p' "${prefix}previous")
    label=$(sed -n 's/^LABEL=//p' "${prefix}previous")
    back=${label:-$rollback_to}
    # A failed update keeps from and to as the update it tried; going back by hand is its own move.
    if [ "$by_request" = 1 ]; then
        from=$(running_version)
        to=$back
    fi

    if [ "$by_request" = 1 ]; then
        status rolling_back "Going back to $back."
    else
        status rolling_back "$reason. Going back to $back."
    fi
    set_env_version "$rollback_to"
    [ -f "${prefix}compose.yml" ] && cp "${prefix}compose.yml" compose.yml

    if start_and_check; then
        if [ "$by_request" = 1 ]; then
            status rolled_back "Tradehall $back is running again."
        else
            status rolled_back "$reason, so Tradehall $back is running again. The log says why."
        fi
        return 1
    fi

    status failed "$reason, and $back didn't start either. See https://tradehall.hudsonvilledigital.com/docs/updating/#restoring-after-a-failed-update${backup:+; the backup from before the update is $backup}."
    return 1
}

skip_backup=0
by_request=0
allow_downgrade=0
quiet=0
action=""
version=""
while [ $# -gt 0 ]; do
    case "$1" in
        --skip-backup) skip_backup=1 ;;
        --allow-downgrade) allow_downgrade=1 ;;
        --quiet) quiet=1 ;;
        --pending | --rollback) action=${1#--} ;;
        --register) action=register; version=${2:-systemd}; shift ;;
        --version) echo "$UPDATER_VERSION"; exit 0 ;;
        -h | --help) sed -n '2,15p' "$0"; exit 0 ;;
        -*) echo "Unknown option $1. See update.sh --help." >&2; exit 2 ;;
        *) action=update; version=$1 ;;
    esac
    shift
done

[ "$(id -u)" = "0" ] || { echo "Run it as root, for example: sudo $0 $*" >&2; exit 1; }
cd "$dir"
[ -f .env ] && [ -f compose.yml ] || { echo "$dir has no Tradehall install (compose.yml and .env)." >&2; exit 1; }
mkdir -p "$state"
image=$(sed -n 's/^TRADEHALL_IMAGE=//p' .env | tail -1)
image=${image:-ghcr.io/hudsonville-digital-foundry/tradehall}

case "$action" in
    register)
        register "$([ "$version" = cron ] && echo false || echo true)"
        exit 0
        ;;
    "")
        sed -n '2,15p' "$0"
        exit 2
        ;;
esac

# One update at a time, whether systemd, cron, or a person started it.
exec 9> "$state/.lock"
if ! flock -n 9; then
    [ "$quiet" = 1 ] || echo "Another update is running." >&2
    exit 1
fi

case "$action" in
    pending)
        [ -f "$state/request.json" ] || exit 0
        # Take the request first, so the path unit doesn't fire again for it.
        mv "$state/request.json" "$state/request.taken"
        request=$(cat "$state/request.taken")
        id=$(printf '%s' "$request" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
        by=$(printf '%s' "$request" | sed -n 's/.*"requested_by":"\([^"]*\)".*/\1/p')
        version=$(printf '%s' "$request" | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')
        # Tradehall only asks for newer releases; going back is a decision made on the server.
        allow_downgrade=0
        update "$version"
        ;;
    update)
        id="cli-$(date -u +%Y%m%d%H%M%S)"
        by=${SUDO_USER:-root}
        update "$version"
        ;;
    rollback)
        id="cli-$(date -u +%Y%m%d%H%M%S)"
        by=${SUDO_USER:-root}
        started=$(now)
        : > "$log_file"
        by_request=1
        if [ -f "$state/previous" ]; then
            cp "$state/previous" "$state/rollback.previous"
            cp "$state/compose.yml.previous" "$state/rollback.compose.yml"
        fi
        prefix="$state/rollback."
        roll_back "Going back by request" || true
        rm -f "$state/rollback.previous" "$state/rollback.compose.yml"
        [ "$(sed -n 's/.*"state":"\([^"]*\)".*/\1/p' "$state/status.json")" = rolled_back ]
        ;;
esac
