# Monitoring

Monitoring (under Admin in the sidebar) shows the work Tradehall does in the background in one place: queued jobs such as emails and Stripe syncs, scheduled tasks such as recurring invoices and domain syncs, automation runs, and agent runs.

## Pages

- **Overview** shows what's failing now, the queue backlog, when the scheduler last ran, and recent failures from every source.
- **Queue** lists jobs waiting or running. A queued job can be cancelled.
- **Schedule** lists every scheduled task with when it runs next and how its last run went.
- **History** lists the latest 100 runs, filtered by source and status. A failed run can be retried when it hadn't changed anything before it failed.

Backups and domain syncs report here too.

## Alerts

Every 5 minutes `monitoring:check` looks for failed jobs and tasks, a queue backed up longer than the backlog limit (which usually means no worker is running), and a scheduler that has stopped. When something is wrong it emails staff who hold `monitoring.manage` one digest. Turn alerts off, or change the backlog limit and how long history is kept, under Settings, Monitoring. History is pruned every night.

## Health checks and metrics

For uptime checks and Prometheus, set `TRADEHALL_METRICS_TOKEN`. With it set:

- `/health` answers JSON with a check for the database, queue, scheduler, and failed jobs, and status 503 when any is failing.
- `/metrics` answers Prometheus text with the same numbers as gauges.

Send the token as a bearer token, or as `?token=` for checkers that can't set headers. With no token set, both addresses answer 404.

## Permissions

| Permission | Lets a person |
| --- | --- |
| `monitoring.view` | See the monitoring pages |
| `monitoring.manage` | Retry and cancel runs, change monitoring settings, and get alert emails |
