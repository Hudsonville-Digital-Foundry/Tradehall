import { Link, router, useForm } from '@inertiajs/react';
import type { FormEvent, ReactNode } from 'react';

import { Choice, Code, Notice } from '@/components/SettingsParts';
import { Badge, Button, Cell, Checkbox, Field, Input, Panel, Select, Table } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';

type Location = 'local' | 'bucket';
type Frequency = '6h' | '12h' | 'daily' | 'weekly';

interface Backup {
    name: string;
    location: Location;
    size: number;
    created_at: string;
    version: string;
    pre_restore: boolean;
}

interface Run {
    id: number;
    trigger: 'scheduled' | 'manual' | 'command' | 'before_restore';
    location: Location;
    status: 'running' | 'succeeded' | 'failed';
    name: string | null;
    size: number | null;
    error: string | null;
    started_at: string;
    finished_at: string | null;
}

interface Props {
    schedule: { enabled: boolean; frequency: Frequency; hour: number; keep: number; location: Location };
    frequencies: Frequency[];
    bucket_configured: boolean;
    backups: Backup[];
    bucket_error: string | null;
    runs: Run[];
    health: { problem: string; last_good_at: string | null };
}

const frequencyLabels: Record<Frequency, string> = {
    '6h': 'Every 6 hours',
    '12h': 'Every 12 hours',
    daily: 'Every day',
    weekly: 'Every week, on Sunday',
};

const triggers: Record<Run['trigger'], string> = {
    scheduled: 'Scheduled',
    manual: 'Back up now',
    command: 'Command',
    before_restore: 'Before a restore',
};

export default function Backups({
    schedule,
    frequencies,
    bucket_configured,
    backups,
    bucket_error,
    runs,
    health,
}: Props) {
    const form = useForm(schedule);
    const { data, setData, errors, processing } = form;
    const running = runs.some((run) => run.status === 'running');

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/settings/backups/schedule', { preserveScroll: true });
    }

    return (
        <SettingsLayout
            title="Backups"
            description="Copies of the database, made on a schedule, to restore if something goes wrong."
        >
            <div className="space-y-6">
                {health.problem && (
                    <Notice tone="error">
                        {health.problem}.{' '}
                        {runs[0]?.error
                            ? 'The reason is under Recent backups below.'
                            : 'Check the queue worker and scheduler are running.'}
                    </Notice>
                )}

                <form onSubmit={submit}>
                    <Panel title="Schedule">
                        <div className="max-w-xl space-y-4">
                            <label className="flex items-start gap-3 text-sm">
                                <Checkbox
                                    checked={data.enabled}
                                    onChange={(e) => setData('enabled', e.target.checked)}
                                    className="mt-0.5"
                                />
                                <span>
                                    <span className="font-medium text-foreground">Back up automatically</span>
                                    <span className="block text-muted-foreground">
                                        The scheduler starts each backup and the queue worker makes it.
                                    </span>
                                </span>
                            </label>

                            <div className="grid gap-4 sm:grid-cols-2">
                                <Field label="How often" error={errors.frequency}>
                                    <Select
                                        value={data.frequency}
                                        onChange={(e) => setData('frequency', e.target.value as Frequency)}
                                        disabled={!data.enabled}
                                    >
                                        {frequencies.map((f) => (
                                            <option key={f} value={f}>
                                                {frequencyLabels[f]}
                                            </option>
                                        ))}
                                    </Select>
                                </Field>
                                <Field
                                    label={data.frequency === '6h' || data.frequency === '12h' ? 'Starting at' : 'At'}
                                    error={errors.hour}
                                    hint="Your local time."
                                >
                                    <Select
                                        value={data.hour}
                                        onChange={(e) => setData('hour', Number(e.target.value))}
                                        disabled={!data.enabled}
                                    >
                                        {Array.from({ length: 24 }, (_, utcHour) => utcHour)
                                            .sort((a, b) => localHour(a) - localHour(b))
                                            .map((utcHour) => (
                                                <option key={utcHour} value={utcHour}>
                                                    {hourLabel(utcHour)}
                                                </option>
                                            ))}
                                    </Select>
                                </Field>
                            </div>

                            <Field
                                label="Backups to keep"
                                error={errors.keep}
                                hint="After each backup, the oldest beyond this number are deleted."
                            >
                                <Input
                                    type="number"
                                    min={1}
                                    max={365}
                                    value={data.keep}
                                    onChange={(e) => setData('keep', Number(e.target.value))}
                                    className="max-w-32"
                                />
                            </Field>

                            <fieldset className="space-y-2">
                                <legend className="mb-1.5 text-sm font-medium text-foreground">Keep backups in</legend>
                                <Choice
                                    name="location"
                                    checked={data.location === 'local'}
                                    onChange={() => setData('location', 'local')}
                                    title="Storage volume"
                                    detail="Quick to restore, but lost with the server. Fine for undoing a mistake."
                                />
                                <Choice
                                    name="location"
                                    checked={data.location === 'bucket'}
                                    onChange={() => setData('location', 'bucket')}
                                    disabled={!bucket_configured}
                                    title="Bucket"
                                    detail={
                                        bucket_configured
                                            ? 'Survives losing the server. Recommended.'
                                            : 'Set up a bucket on the File storage page to use this.'
                                    }
                                />
                                {errors.location && <p className="text-sm text-destructive">{errors.location}</p>}
                            </fieldset>

                            <div className="flex flex-wrap justify-end gap-2">
                                <Button type="submit" disabled={processing}>
                                    Save schedule
                                </Button>
                            </div>
                        </div>
                    </Panel>
                </form>

                <Panel
                    title="Backups"
                    description={
                        health.last_good_at
                            ? `Last successful backup ${formatDateTime(health.last_good_at)}.`
                            : 'No backup has been made yet.'
                    }
                    actions={
                        <Button
                            type="button"
                            variant="outline"
                            disabled={running}
                            onClick={() => router.post('/settings/backups', {}, { preserveScroll: true })}
                        >
                            {running ? 'Backing up...' : 'Back up now'}
                        </Button>
                    }
                >
                    {bucket_error && (
                        <div className="mb-3">
                            <Notice tone="error">Couldn't list the bucket's backups: {bucket_error}</Notice>
                        </div>
                    )}
                    <Table headers={['Made', 'Where', 'Size', '']} hideOnPhones={[2]} empty="No backups yet.">
                        {backups.map((backup) => (
                            <tr key={`${backup.location}/${backup.name}`}>
                                <Cell>
                                    <span className="block text-foreground">{formatDateTime(backup.created_at)}</span>
                                    <span className="block text-xs text-muted-foreground">
                                        {backup.pre_restore
                                            ? 'Taken before a restore'
                                            : backup.version && `Tradehall ${backup.version}`}
                                    </span>
                                </Cell>
                                <Cell>{backup.location === 'bucket' ? 'Bucket' : 'Storage volume'}</Cell>
                                <Cell className="whitespace-nowrap">{formatSize(backup.size)}</Cell>
                                <Cell className="text-right whitespace-nowrap">
                                    <a
                                        href={`/settings/backups/${backup.location}/${backup.name}`}
                                        className="text-primary underline"
                                    >
                                        Download
                                    </a>
                                    <Link
                                        as="button"
                                        method="delete"
                                        href={`/settings/backups/${backup.location}/${backup.name}`}
                                        preserveScroll
                                        onBefore={() => confirm('Delete this backup? It cannot be recovered.')}
                                        className="ml-3 text-muted-foreground underline hover:text-destructive"
                                    >
                                        Delete
                                    </Link>
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>

                <Panel title="Recent backups" description="The last ten attempts, including failures.">
                    <Table headers={['Started', 'How', 'Result']} hideOnPhones={[2]} empty="Nothing has run yet.">
                        {runs.map((run) => (
                            <tr key={run.id}>
                                <Cell className="whitespace-nowrap">{formatDateTime(run.started_at)}</Cell>
                                <Cell>{triggers[run.trigger]}</Cell>
                                <Cell>
                                    <Status run={run} />
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>

                <Panel title="Restoring a backup">
                    <div className="space-y-3 text-sm text-foreground">
                        <p>
                            Restoring replaces every record, so it's a command rather than a button. Stop the queue
                            worker and scheduler, then run this where Tradehall runs, with the backup's file name from
                            the list above:
                        </p>
                        <Pre>tradehall backup:restore tradehall-2026-01-31-080000-v0.1.0.dump</Pre>
                        <p>
                            With Docker Compose, that's <Code>docker compose stop worker scheduler</Code>, then{' '}
                            <Code>docker compose exec app tradehall backup:restore NAME</Code>, then{' '}
                            <Code>docker compose restart</Code>. Tradehall saves a copy of the current database first,
                            and if anything goes wrong the database is left as it was.
                        </p>
                        <p>
                            On a new server, start Tradehall with the same <Code>APP_KEY</Code>, and with the bucket set
                            in the environment (<Code>TRADEHALL_S3_*</Code>) if the backup is in a bucket. A downloaded
                            backup restores with <Code>--file</Code>. The deploying guide has the details.
                        </p>
                    </div>
                </Panel>
            </div>
        </SettingsLayout>
    );
}

function Status({ run }: { run: Run }) {
    if (run.status === 'running') {
        return <Badge tone="warn">Running</Badge>;
    }
    if (run.status === 'failed') {
        return (
            <div className="space-y-1">
                <Badge tone="bad">Failed</Badge>
                {run.error && <p className="text-xs [overflow-wrap:anywhere] text-destructive">{run.error}</p>}
            </div>
        );
    }

    return (
        <div className="flex flex-wrap items-center gap-2">
            <Badge tone="good">Done</Badge>
            {run.size !== null && <span className="text-xs text-muted-foreground">{formatSize(run.size)}</span>}
        </div>
    );
}

function Pre({ children }: { children: ReactNode }) {
    return <pre className="overflow-x-auto rounded-md bg-foreground px-3 py-2 text-xs text-background">{children}</pre>;
}

function localHour(utcHour: number): number {
    const date = new Date();
    date.setUTCHours(utcHour, 0, 0, 0);

    return date.getHours();
}

function hourLabel(utcHour: number): string {
    const date = new Date();
    date.setUTCHours(utcHour, 0, 0, 0);

    return date.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
}

function formatSize(bytes: number): string {
    const units = ['bytes', 'KB', 'MB', 'GB', 'TB'];
    let size = bytes;
    let unit = 0;
    while (size >= 1024 && unit < units.length - 1) {
        size /= 1024;
        unit++;
    }

    return unit === 0 ? `${bytes} bytes` : `${size.toFixed(1).replace(/\.0$/, '')} ${units[unit]}`;
}
