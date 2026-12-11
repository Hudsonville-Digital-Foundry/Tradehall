import { Link, useForm } from '@inertiajs/react';

import { Button, Checkbox, Field, Input, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Props {
    settings: {
        alerts: boolean;
        backlog_minutes: number;
        keep_days: number;
        failed_keep_days: number;
        check_in_url: string;
    };
    paging: { connected: boolean; checked_in_at: string | null };
    endpoints: { enabled: boolean; health: string; metrics: string };
}

export default function MonitoringSettings({ settings, paging, endpoints }: Props) {
    const form = useForm({ ...settings, check_in_url: settings.check_in_url ?? '' });

    return (
        <SettingsLayout
            title="Monitoring"
            description="Failure alerts, how long job history is kept, and the health and metrics endpoints."
        >
            <div className="space-y-6">
                <Panel title="Alerts and history">
                    <form
                        className="space-y-4"
                        onSubmit={(event) => {
                            event.preventDefault();
                            form.put('/settings/monitoring', { preserveScroll: true });
                        }}
                    >
                        <label className="flex items-start gap-3">
                            <Checkbox
                                className="mt-0.5"
                                checked={form.data.alerts}
                                onChange={(event) => form.setData('alerts', event.target.checked)}
                            />
                            <span className="text-sm">
                                <span className="block font-medium text-foreground">Email me when something fails</span>
                                <span className="text-muted-foreground">
                                    Everyone who can manage monitoring gets one digest at most every five minutes, for
                                    failed jobs, scheduled tasks, automation and agent runs, and a backed-up queue.
                                </span>
                            </span>
                        </label>
                        <div className="grid gap-4 sm:grid-cols-3">
                            <Field
                                label="Queue backed up after"
                                error={form.errors.backlog_minutes}
                                hint="Minutes a job may wait before it counts as stuck."
                            >
                                <Input
                                    type="number"
                                    min={1}
                                    value={form.data.backlog_minutes}
                                    onChange={(event) => form.setData('backlog_minutes', Number(event.target.value))}
                                />
                            </Field>
                            <Field label="Keep job history for" error={form.errors.keep_days} hint="Days.">
                                <Input
                                    type="number"
                                    min={1}
                                    value={form.data.keep_days}
                                    onChange={(event) => form.setData('keep_days', Number(event.target.value))}
                                />
                            </Field>
                            <Field
                                label="Keep failed jobs for"
                                error={form.errors.failed_keep_days}
                                hint="Days, before they can't be retried."
                            >
                                <Input
                                    type="number"
                                    min={1}
                                    value={form.data.failed_keep_days}
                                    onChange={(event) => form.setData('failed_keep_days', Number(event.target.value))}
                                />
                            </Field>
                        </div>
                        <p className="text-xs text-muted-foreground">
                            Automation runs follow AUTOMATIONS_KEEP_DAYS and agent runs follow AGENTS_KEEP_DAYS.
                        </p>
                        <div className="space-y-3 border-t border-border pt-4">
                            <div className="text-sm">
                                <p className="font-medium text-foreground">Urgent alerts</p>
                                <p className="text-muted-foreground">
                                    A failed backup or a backed-up queue also pages your phone through Pushover, with an
                                    alarm that rings through Do Not Disturb until you acknowledge it.{' '}
                                    {paging.connected ? (
                                        <>Pushover is connected.</>
                                    ) : (
                                        <>
                                            Connect Pushover under{' '}
                                            <Link href="/settings/integrations" className="underline">
                                                Settings, Integrations
                                            </Link>{' '}
                                            to turn this on.
                                        </>
                                    )}
                                </p>
                            </div>
                            <Field
                                label="Watchdog check-in address"
                                error={form.errors.check_in_url}
                                hint={
                                    'Optional. Tradehall requests this address after every check, every five minutes. ' +
                                    'Point it at a watchdog such as Healthchecks.io, which alerts you when the check-ins ' +
                                    'stop because the server, database or scheduler is down. ' +
                                    (paging.checked_in_at
                                        ? 'Last check-in ' + new Date(paging.checked_in_at).toLocaleString() + '.'
                                        : '')
                                }
                            >
                                <Input
                                    type="url"
                                    placeholder="https://hc-ping.com/…"
                                    value={form.data.check_in_url}
                                    onChange={(event) => form.setData('check_in_url', event.target.value)}
                                />
                            </Field>
                        </div>
                        <Button type="submit" disabled={form.processing}>
                            Save
                        </Button>
                    </form>
                </Panel>
                <Panel title="Health and metrics endpoints">
                    {endpoints.enabled ? (
                        <div className="space-y-3 text-sm">
                            <p className="text-muted-foreground">
                                Send the token from TRADEHALL_METRICS_TOKEN as a bearer token, or as{' '}
                                <code>?token=</code> for uptime checkers that can't set headers.
                            </p>
                            <dl className="space-y-2">
                                <div>
                                    <dt className="font-medium text-foreground">Health, JSON, 503 when failing</dt>
                                    <dd>
                                        <code className="break-all text-muted-foreground">{endpoints.health}</code>
                                    </dd>
                                </div>
                                <div>
                                    <dt className="font-medium text-foreground">Prometheus metrics</dt>
                                    <dd>
                                        <code className="break-all text-muted-foreground">{endpoints.metrics}</code>
                                    </dd>
                                </div>
                            </dl>
                        </div>
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            Off. Set TRADEHALL_METRICS_TOKEN to a long random value to turn on /health and /metrics for
                            uptime checks and Prometheus.
                        </p>
                    )}
                </Panel>
            </div>
        </SettingsLayout>
    );
}
