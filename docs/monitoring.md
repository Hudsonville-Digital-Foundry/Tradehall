# Monitoring

Monitoring (under Admin in the sidebar) shows the work Tradehall does in the background in one place: queued jobs such as emails and Stripe syncs, scheduled tasks such as recurring invoices and domain syncs, automation runs, and agent runs.

## Pages

- **Overview** shows what's failing now, the queue backlog, when the scheduler last ran, and recent failures from every source.
- **Queue** lists jobs waiting or running. A queued job can be cancelled.
- **Schedule** lists every scheduled task with when it runs next and how its last run went.
- **History** lists the latest 100 runs, filtered by source and status. A failed run can be retried when it hadn't changed anything before it failed.

Backups and domain syncs report here too.

## Alerts

Every 5 minutes `monitoring:check` looks for failed jobs, tasks and runs, and for a queue backed up longer than the backlog limit (which usually means no worker is running). When something is wrong it emails staff who hold `monitoring.manage` one digest. Turn alerts off, or change the backlog limit and how long history is kept, under Settings, Monitoring. History is pruned every night.

A stopped scheduler can't report itself, because the check runs on the scheduler. `/health` shows it, and so does the watchdog below.

## Urgent alerts

Most failures can wait for the email. A few can't: a failed backup, and a backed-up queue, which usually means the worker is down and nothing else (email included) is going out. For those, Tradehall can page your phone through [Pushover](https://pushover.net). It sends them at emergency priority, which rings even on silent and in Do Not Disturb, and repeats every minute for up to an hour until someone acknowledges it.

1. Install Pushover on your phone ($4.99 once per platform after a 30-day trial). On an iPhone, allow Critical Alerts for it when asked, or later under Settings, Notifications, Pushover.
2. At pushover.net, create an application named Tradehall and copy its API token. Copy your user key, or a group key to page several people.
3. Paste both into the Pushover card under Settings, Integrations, then press Test. A test page repeats for two minutes unless you acknowledge it.

Or set `PUSHOVER_APP_TOKEN` and `PUSHOVER_USER_KEY`, which win over the card. Pages go straight to Pushover from the scheduler, not through the queue, so a stopped worker can't hold them up.

Claude and agents can check on things with `monitoring_status` and send a test page with `monitoring_test_page`.

### Watchdog

Tradehall can't page you when Tradehall itself is down. For that, give it a check-in address under Settings, Monitoring. After every check, every 5 minutes, it requests that address. A watchdog such as [Healthchecks.io](https://healthchecks.io) (free for up to 20 checks) alerts you when the check-ins stop, which covers the server, database, and scheduler being down. Set the check's period to 5 minutes and its grace to 10, and connect the watchdog to Pushover so it pages you the same way.

Tradehall skips the check-in when an alert couldn't go out, such as Pushover refusing the key, so the watchdog tells you alerting is broken too.

## Health checks and metrics

For uptime checks and Prometheus, set `TRADEHALL_METRICS_TOKEN`. With it set:

- `/health` answers JSON with a check for the database, queue, scheduler, and failed jobs, and status 503 when any is failing.
- `/metrics` answers Prometheus text with the same numbers as gauges.

Send the token as a bearer token, or as `?token=` for checkers that can't set headers. With no token set, both addresses answer 404.

## Error tracking

Tradehall can send its errors to Sentry, or to a tracker you host that takes Sentry's SDKs, such as [Bugsink](https://www.bugsink.com) or [GlitchTip](https://glitchtip.com). Create a project there and set its DSN:

```ini
SENTRY_DSN=https://key@errors.example.com/1
```

With it set, every server error a page, queued job, scheduled task, or command fails with opens an issue there, tagged with the route, request ID, and the release (`tradehall@` and the version). Errors in the browser go to the same project. Set `SENTRY_BROWSER=false` to report only server errors, and `SENTRY_ENVIRONMENT` to tell installs apart (it defaults to `APP_ENV`). Tradehall attaches no user details or form contents to them.

With `SENTRY_DSN` empty, which is the default, Tradehall sends errors nowhere, and pages load no tracking script. An invalid DSN stops Tradehall from starting, so a typo shows up right away.

## Permissions

| Permission | Lets a person |
| --- | --- |
| `monitoring.view` | See the monitoring pages |
| `monitoring.manage` | Retry and cancel runs, change monitoring settings, and get alert emails |
