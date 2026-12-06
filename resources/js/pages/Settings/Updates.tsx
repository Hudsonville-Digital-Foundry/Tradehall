import { router } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { Badge, Button, Panel } from '@/components/ui';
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
    running: { version: string; commit: string; build: 'release' | 'edge' | 'custom' };
    install: 'compose' | 'kubernetes' | 'hosted' | 'other';
    image: string;
    checks_enabled: boolean;
    channel: string;
    status: { checked_at: string | null; latest: Release | null; error: string | null };
    available: boolean;
    min_upgrade_from: string;
    modules: { id: string; name: string; version: string; description: string }[];
}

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
    available,
    min_upgrade_from,
    modules,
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

                            {available && latest && latest.notes && (
                                <div className="max-h-96 overflow-y-auto rounded-md border border-border bg-muted p-3 text-xs leading-relaxed whitespace-pre-wrap text-foreground">
                                    {latest.notes}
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

                <Panel title="How to update">
                    <div className="space-y-3 text-sm text-foreground">
                        <Steps install={install} build={running.build} image={image} version={target} />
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
}: {
    install: Props['install'];
    build: Props['running']['build'];
    image: string;
    version: string;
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
