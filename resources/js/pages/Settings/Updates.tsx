import { router, useForm } from '@inertiajs/react';
import { useEffect, useRef, useState, type ReactNode } from 'react';

import Markdown from '@/components/Markdown';
import { Badge, Button, Field, Panel, Select } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDate, formatDateTime } from '@/lib/format';

interface Release {
    version: string;
    name: string;
    url: string;
    published_at: string | null;
    prerelease: boolean;
    notes: string;
}

interface Props {
    running: {
        version: string;
        commit: string;
        build: 'release' | 'edge' | 'custom';
    };
    install: 'compose' | 'kubernetes' | 'hosted' | 'other';
    image: string;
    checks_enabled: boolean;
    channel: string;
    status: {
        checked_at: string | null;
        latest: Release | null;
        error: string | null;
    };
    /** The newest release's notes, rendered from Markdown. */
    notes_html: string;
    available: boolean;
    min_upgrade_from: string;
    modules: { id: string; name: string; version: string; description: string }[];
    method: '' | 'updater' | 'hook';
    updater: { version: string; systemd: boolean; installed_at: string } | null;
    progress: Progress | null;
    hook_run: HookRun | null;
    auto: { mode: AutoMode; hour: number };
}

type AutoMode = 'off' | 'patch' | 'minor';

interface Progress {
    id: string;
    state: string;
    from: string;
    to: string;
    requested_by: string;
    started_at: string | null;
    finished_at: string | null;
    message: string;
    backup: string;
    log: string[];
    stuck: boolean;
}

interface HookRun {
    version: string;
    at: string;
    requested_by: string;
    status: number;
    error: string | null;
}

const states: Record<string, string> = {
    waiting: 'Waiting for the server to start',
    starting: 'Starting',
    pulling: 'Downloading the new version',
    backing_up: 'Backing up the database',
    restarting: 'Restarting Tradehall on the new version',
    checking: 'Checking that it started',
    rolling_back: 'Going back to the previous version',
    done: 'Updated',
    failed: 'Failed',
    rolled_back: 'Rolled back',
};

const finished = ['done', 'failed', 'rolled_back'];

const autoModes: Record<AutoMode, string> = {
    off: 'Off',
    patch: 'Bug-fix releases only (such as 0.4.1 to 0.4.2)',
    minor: 'Every release except a new major version',
};

const builds = {
    release: 'Official release image',
    edge: 'Built from the latest main branch',
    custom: 'Custom build',
};

const installs = {
    compose: 'Docker Compose',
    kubernetes: 'Kubernetes',
    hosted: 'Hosting platform',
    other: 'Other',
};

export default function Updates({
    running,
    install,
    image,
    checks_enabled,
    channel,
    status,
    notes_html,
    available,
    min_upgrade_from,
    modules,
    method,
    updater,
    progress,
    hook_run,
    auto,
}: Props) {
    const latest = status.latest;
    const target = available && latest ? latest.version : running.version;

    return (
        <SettingsLayout title="About and updates" description="Which version is running and how to move to a new one.">
            <div className="space-y-6">
                <Panel title="This installation">
                    <dl className="grid grid-cols-1 gap-x-6 gap-y-3 text-sm sm:grid-cols-[10rem_1fr]">
                        <Row label="Version">Tradehall {running.version}</Row>
                        <Row label="Build">{builds[running.build]}</Row>
                        {running.commit && (
                            <Row label="Commit">
                                <code className="text-xs">{running.commit}</code>
                            </Row>
                        )}
                        <Row label="Installed with">{installs[install]}</Row>
                    </dl>
                </Panel>

                <Panel
                    title="New releases"
                    actions={
                        checks_enabled && (
                            <Button
                                type="button"
                                variant="outline"
                                onClick={() => router.post('/settings/updates/check', {}, { preserveScroll: true })}
                            >
                                Check now
                            </Button>
                        )
                    }
                >
                    {!checks_enabled ? (
                        <p className="text-sm text-muted-foreground">
                            Update checks are turned off. Remove <code>TRADEHALL_UPDATE_CHECK=false</code> from the
                            environment to hear about new releases here.
                        </p>
                    ) : (
                        <div className="space-y-4 text-sm">
                            {available && latest ? (
                                <div className="flex flex-wrap items-center gap-2">
                                    <Badge tone="warn">Update available</Badge>
                                    <span className="font-medium">{latest.name}</span>
                                    {latest.published_at && (
                                        <span className="text-muted-foreground">
                                            released {formatDate(latest.published_at)}
                                        </span>
                                    )}
                                </div>
                            ) : (
                                status.checked_at &&
                                !status.error && (
                                    <div className="flex items-center gap-2">
                                        <Badge tone="good">Up to date</Badge>
                                        <span className="text-muted-foreground">
                                            {latest
                                                ? `The newest ${channel === 'prerelease' ? '' : 'stable '}release is ${latest.version}.`
                                                : 'No releases have been published yet.'}
                                        </span>
                                    </div>
                                )
                            )}

                            {status.error && (
                                <p className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-destructive">
                                    The last check failed: {status.error}
                                </p>
                            )}

                            {available && notes_html && (
                                <div className="max-h-96 overflow-y-auto rounded-md border border-border bg-muted/40 p-4">
                                    <Markdown html={notes_html} />
                                </div>
                            )}

                            {available && latest?.url && (
                                <a
                                    href={latest.url}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="text-primary underline"
                                >
                                    Read the full release notes
                                </a>
                            )}

                            <p className="text-xs text-muted-foreground">
                                {status.checked_at
                                    ? `Last checked ${formatDateTime(status.checked_at)}. Tradehall checks once a day.`
                                    : 'Not checked yet. Tradehall checks once a day.'}
                            </p>
                        </div>
                    )}
                </Panel>

                {method && (
                    <Panel
                        title="Install updates"
                        description={
                            method === 'updater'
                                ? "The updater on this server backs up the database, restarts Tradehall on the new version, and goes back to the old one if it doesn't start."
                                : 'Tradehall asks your hosting platform to deploy the new version through its deploy hook.'
                        }
                    >
                        {method === 'updater' ? (
                            <UpdaterPanel
                                available={available ? latest : null}
                                progress={progress}
                                running={running.version}
                                updater={updater}
                            />
                        ) : (
                            <HookPanel available={available ? latest : null} run={hook_run} />
                        )}
                    </Panel>
                )}

                {method && <AutoUpdates auto={auto} />}

                <Panel title={method ? 'Update by hand' : 'How to update'}>
                    <div className="space-y-3 text-sm text-foreground">
                        <Steps
                            install={install}
                            build={running.build}
                            image={image}
                            version={target}
                            updater={method === 'updater'}
                        />
                        <p>
                            Back up the database before you update. Tradehall runs new migrations when the app starts,
                            and the queue worker and scheduler wait for them before they start. Updates from{' '}
                            {min_upgrade_from} or later are supported; release notes say when you need to stop at a
                            particular version on the way.
                        </p>
                    </div>
                </Panel>
                <Panel title="Installed modules">
                    <ul className="divide-y text-sm">
                        {modules.map((module) => (
                            <li key={module.id} className="flex items-baseline justify-between gap-4 py-2">
                                <div className="min-w-0">
                                    <div className="font-medium text-foreground">{module.name}</div>
                                    <div className="text-xs text-muted-foreground">{module.description}</div>
                                </div>
                                <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                                    {module.version}
                                </span>
                            </li>
                        ))}
                    </ul>
                </Panel>
            </div>
        </SettingsLayout>
    );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
    return (
        <>
            <dt className="font-medium text-muted-foreground">{label}</dt>
            <dd className="text-foreground">{children}</dd>
        </>
    );
}

function Steps({
    install,
    build,
    image,
    version,
    updater,
}: {
    install: Props['install'];
    build: Props['running']['build'];
    image: string;
    version: string;
    updater: boolean;
}) {
    if (build === 'custom') {
        return (
            <p>
                This is a custom build, such as one with extra modules compiled in. Update your copy of the source to
                the <Code>v{version}</Code> tag, rebuild the image, and restart Tradehall with it.
            </p>
        );
    }

    if (install === 'kubernetes') {
        return (
            <p>
                Set the image on the Tradehall deployment to <Code>{`${image}:${version}`}</Code>. If Flux or Argo CD
                manages the cluster, make that change in Git, or let Renovate open the pull request for you.
            </p>
        );
    }

    if (install === 'hosted') {
        return (
            <p>
                In your hosting platform's dashboard, set the Tradehall service's image to{' '}
                <Code>{`${image}:${version}`}</Code> and deploy it. A service on <Code>{`${image}:latest`}</Code> only
                needs a redeploy, which pulls the new release.
            </p>
        );
    }

    if (install === 'compose' && updater) {
        return (
            <>
                <p>On the server, run the updater yourself. It does the same as the button above:</p>
                <pre className="overflow-x-auto rounded-md bg-foreground px-3 py-2 text-xs text-background">
                    sudo /opt/tradehall/update.sh {version}
                </pre>
                <p>
                    <Code>sudo /opt/tradehall/update.sh --rollback</Code> goes back to the version that ran before the
                    last update.
                </p>
            </>
        );
    }

    if (install === 'compose') {
        return (
            <>
                <p>
                    Set the image in your compose file to <Code>{`${image}:${version}`}</Code>, or to{' '}
                    <Code>{`${image}:latest`}</Code> to always take the newest release, then run:
                </p>
                <pre className="overflow-x-auto rounded-md bg-foreground px-3 py-2 text-xs text-background">
                    docker compose pull{'\n'}docker compose up -d
                </pre>
            </>
        );
    }

    return (
        <p>
            Run the <Code>{`${image}:${version}`}</Code> image in place of the current one, with the same environment
            and storage volume.
        </p>
    );
}

function Code({ children }: { children: ReactNode }) {
    return <code className="rounded bg-muted px-1 py-0.5 text-xs [overflow-wrap:anywhere]">{children}</code>;
}

function UpdaterPanel({
    available,
    progress: initial,
    running,
    updater,
}: {
    available: Release | null;
    progress: Progress | null;
    running: string;
    updater: Props['updater'];
}) {
    const [progress, setProgress] = useState(initial);
    const [unreachable, setUnreachable] = useState(false);
    const busy = progress !== null && !finished.includes(progress.state) && !progress.stuck;

    useEffect(() => setProgress(initial), [initial]);

    // Tradehall restarts partway through, so failed polls are expected until the new version answers.
    useEffect(() => {
        if (!busy) return;
        const timer = window.setInterval(async () => {
            try {
                const response = await fetch('/settings/updates/progress', {
                    headers: { Accept: 'application/json' },
                    credentials: 'same-origin',
                });
                if (!response.ok) throw new Error(String(response.status));
                const body = (await response.json()) as {
                    running: { version: string };
                    progress: Progress | null;
                };
                setUnreachable(false);
                setProgress(body.progress);
                if (body.progress && finished.includes(body.progress.state)) {
                    window.clearInterval(timer);
                    window.location.reload();
                }
            } catch {
                setUnreachable(true);
            }
        }, 3000);

        return () => window.clearInterval(timer);
    }, [busy]);

    const start = () => {
        if (!available) return;
        if (
            !window.confirm(
                `Update to Tradehall ${available.version}? Tradehall is unavailable for a minute or two while it restarts.`,
            )
        )
            return;
        router.post('/settings/updates/run', {}, { preserveScroll: true });
    };

    return (
        <div className="space-y-4 text-sm">
            {progress && <ProgressView progress={progress} running={running} unreachable={busy && unreachable} />}

            {available && !busy && (
                <div className="flex flex-wrap items-center gap-3">
                    <Button type="button" onClick={start}>
                        Update to {available.version}
                    </Button>
                    <span className="text-muted-foreground">Takes a minute or two, plus the backup.</span>
                </div>
            )}

            {!available && !progress && <p className="text-muted-foreground">Nothing to install right now.</p>}

            {updater && (
                <p className="text-xs text-muted-foreground">
                    Updater {updater.version}
                    {updater.systemd ? ', started by systemd' : ', started by cron'}. Run the install script again to
                    update it.
                </p>
            )}
        </div>
    );
}

function ProgressView({
    progress,
    running,
    unreachable,
}: {
    progress: Progress;
    running: string;
    unreachable: boolean;
}) {
    const done = finished.includes(progress.state);
    const log = useRef<HTMLPreElement>(null);

    // Newest lines matter most, so keep the log scrolled to its end.
    useEffect(() => {
        if (log.current) log.current.scrollTop = log.current.scrollHeight;
    }, [progress.log.length]);

    const tone = progress.state === 'done' ? 'good' : done ? 'bad' : 'warn';

    return (
        <div className="space-y-3">
            <div className="flex flex-wrap items-center gap-2">
                <Badge tone={tone}>{states[progress.state] ?? progress.state}</Badge>
                <span className="font-medium">
                    {progress.from ? `${progress.from} to ${progress.to}` : `To ${progress.to}`}
                </span>
                <span className="text-muted-foreground">
                    {progress.requested_by && `asked by ${progress.requested_by}`}
                    {progress.finished_at
                        ? `, finished ${formatDateTime(progress.finished_at)}`
                        : progress.started_at
                          ? `, started ${formatDateTime(progress.started_at)}`
                          : ''}
                </span>
            </div>

            {progress.stuck && (
                <p className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-foreground">
                    The server hasn't picked up this update. Check the updater with{' '}
                    <Code>systemctl status tradehall-update.path</Code>, or run{' '}
                    <Code>sudo /opt/tradehall/update.sh --pending</Code>.
                </p>
            )}

            {unreachable && (
                <p className="text-muted-foreground">
                    Tradehall is restarting. This page picks up again when it's back.
                </p>
            )}

            {progress.message && (
                <p className={done && progress.state !== 'done' ? 'text-destructive' : 'text-foreground'}>
                    {progress.message}
                </p>
            )}

            {progress.state === 'done' && progress.to !== running && (
                <p className="text-muted-foreground">Reload the page if it still shows the old version.</p>
            )}

            {progress.backup && (
                <p className="text-xs text-muted-foreground">
                    Backup made before the update: <Code>{progress.backup}</Code>
                </p>
            )}

            {progress.log.length > 0 && (
                <details open={!done || progress.state !== 'done'}>
                    <summary className="cursor-pointer text-xs text-muted-foreground">Updater log</summary>
                    <pre
                        ref={log}
                        className="mt-2 max-h-72 overflow-auto rounded-md bg-foreground px-3 py-2 text-xs leading-relaxed text-background"
                    >
                        {progress.log.join('\n')}
                    </pre>
                </details>
            )}
        </div>
    );
}

function HookPanel({ available, run }: { available: Release | null; run: HookRun | null }) {
    const start = () => {
        if (!available) return;
        if (!window.confirm(`Ask your hosting platform to deploy Tradehall ${available.version}?`)) return;
        router.post('/settings/updates/run', {}, { preserveScroll: true });
    };

    return (
        <div className="space-y-4 text-sm">
            {run && (
                <div className="flex flex-wrap items-center gap-2">
                    <Badge tone={run.error ? 'bad' : 'good'}>
                        {run.error ? 'Deploy hook failed' : 'Deploy requested'}
                    </Badge>
                    <span>
                        {run.version}, {formatDateTime(run.at)}
                        {run.requested_by && `, by ${run.requested_by}`}
                    </span>
                    {run.error && <span className="text-destructive">{run.error}</span>}
                </div>
            )}
            {available ? (
                <div className="flex flex-wrap items-center gap-3">
                    <Button type="button" onClick={start}>
                        Deploy {available.version}
                    </Button>
                    <span className="text-muted-foreground">
                        Your platform shows how the deploy is going. It swaps over once the new version is healthy.
                    </span>
                </div>
            ) : (
                <p className="text-muted-foreground">Nothing to install right now.</p>
            )}
        </div>
    );
}

function AutoUpdates({ auto }: { auto: Props['auto'] }) {
    const { data, setData, put, processing, errors } = useForm(auto);

    return (
        <Panel
            title="Automatic updates"
            description="Install new releases by themselves at a quiet hour. Each release is tried once: if it doesn't start, Tradehall goes back and waits for you."
        >
            <form
                className="grid grid-cols-1 gap-4 sm:grid-cols-[1fr_12rem_auto] sm:items-start"
                onSubmit={(e) => {
                    e.preventDefault();
                    put('/settings/updates/auto', { preserveScroll: true });
                }}
            >
                <Field label="Install" error={errors.mode}>
                    <Select value={data.mode} onChange={(e) => setData('mode', e.target.value as AutoMode)}>
                        {(Object.keys(autoModes) as AutoMode[]).map((mode) => (
                            <option key={mode} value={mode}>
                                {autoModes[mode]}
                            </option>
                        ))}
                    </Select>
                </Field>
                <Field label="At" error={errors.hour} hint="Your local time.">
                    <Select
                        value={data.hour}
                        onChange={(e) => setData('hour', Number(e.target.value))}
                        disabled={data.mode === 'off'}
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
                <Button type="submit" disabled={processing} className="sm:field-offset">
                    Save
                </Button>
            </form>
        </Panel>
    );
}

function localHour(utcHour: number): number {
    const date = new Date();
    date.setUTCHours(utcHour, 0, 0, 0);

    return date.getHours();
}

function hourLabel(utcHour: number): string {
    const date = new Date();
    date.setUTCHours(utcHour, 0, 0, 0);

    return date.toLocaleTimeString('en-US', {
        hour: 'numeric',
        minute: '2-digit',
    });
}
