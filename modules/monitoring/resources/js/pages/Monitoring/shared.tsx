import { Link, router, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { Badge, Button, Card } from '@/components/ui';
import { formatDateTime, statusLabel } from '@/lib/format';
import { cn } from '@/lib/utils';

export type Status = 'queued' | 'running' | 'succeeded' | 'failed' | 'cancelled' | 'skipped';

export interface Run {
    source: string;
    id: number;
    name: string;
    detail: string;
    status: Status;
    error: string | null;
    attempts: number;
    duration_ms: number | null;
    queued_at: string;
    started_at: string | null;
    finished_at: string | null;
    href: string;
    can_retry: boolean;
    can_cancel: boolean;
}

export interface SourceInfo {
    key: string;
    label: string;
}

export interface Backlog {
    supported: boolean;
    driver: string;
    pending: number;
    delayed: number;
    running: number;
    oldest_pending: string | null;
}

export interface FailedJob {
    id: string;
    name: string;
    connection: string;
    queue: string;
    error: string;
    failed_at: string;
}

export interface Shared {
    sources: SourceInfo[];
    can_manage: boolean;
}

export const statusTone = {
    queued: 'neutral',
    running: 'warn',
    succeeded: 'good',
    failed: 'bad',
    cancelled: 'neutral',
    skipped: 'neutral',
} as const;

export function StatusBadge({ status }: { status: Status }) {
    return <Badge tone={statusTone[status] ?? 'neutral'}>{statusLabel(status)}</Badge>;
}

const tabs = [
    { label: 'Overview', href: '/monitoring' },
    { label: 'Queue', href: '/monitoring/queue' },
    { label: 'Schedule', href: '/monitoring/schedule' },
    { label: 'History', href: '/monitoring/history' },
];

export function MonitoringTabs() {
    const path = usePage().url.split('?')[0];

    return (
        <nav aria-label="Monitoring" className="-mx-4 mb-6 flex gap-1 overflow-x-auto border-b px-4 md:mx-0 md:px-0">
            {tabs.map((tab) => (
                <Link
                    key={tab.href}
                    href={tab.href}
                    aria-current={path === tab.href ? 'page' : undefined}
                    className={cn(
                        '-mb-px shrink-0 border-b-2 px-3 py-2 text-sm whitespace-nowrap',
                        path === tab.href
                            ? 'border-primary font-medium text-foreground'
                            : 'border-transparent text-muted-foreground hover:text-foreground',
                    )}
                >
                    {tab.label}
                </Link>
            ))}
        </nav>
    );
}

export function StatCard({
    label,
    value,
    detail,
    tone = 'neutral',
    href,
}: {
    label: string;
    value: ReactNode;
    detail?: ReactNode;
    tone?: 'neutral' | 'attention' | 'good';
    href?: string;
}) {
    const body = (
        <Card
            className={cn(
                'h-full gap-1 rounded-lg p-4',
                tone === 'attention' && 'border-destructive/40',
                href && 'transition-colors hover:bg-muted/50',
            )}
        >
            <p className="text-xs font-medium text-muted-foreground">{label}</p>
            <p
                className={cn(
                    'text-2xl font-semibold tracking-tight text-foreground tabular-nums',
                    tone === 'attention' && 'text-destructive',
                    tone === 'good' && 'text-success',
                )}
            >
                {value}
            </p>
            {detail && <p className="text-xs text-muted-foreground">{detail}</p>}
        </Card>
    );

    return href ? <Link href={href}>{body}</Link> : body;
}

export function duration(ms: number | null): string {
    if (ms === null) return '';
    if (ms < 1000) return `${ms} ms`;
    if (ms < 60_000) return `${(ms / 1000).toFixed(1)} s`;
    const minutes = Math.floor(ms / 60_000);

    return `${minutes} min ${Math.round((ms % 60_000) / 1000)} s`;
}

export function ago(value: string | null): string {
    if (!value) return 'never';
    const seconds = Math.round((Date.now() - new Date(value).getTime()) / 1000);
    if (seconds < 0) return `in ${until(value)}`;
    if (seconds < 60) return 'just now';
    if (seconds < 3600) return `${Math.floor(seconds / 60)} min ago`;
    if (seconds < 86_400) return `${Math.floor(seconds / 3600)} h ago`;

    return formatDateTime(value);
}

export function until(value: string): string {
    const seconds = Math.round((new Date(value).getTime() - Date.now()) / 1000);
    if (seconds < 60) return 'under a minute';
    if (seconds < 3600) return `${Math.round(seconds / 60)} min`;
    if (seconds < 86_400) return `${Math.round(seconds / 3600)} h`;

    return `${Math.round(seconds / 86_400)} days`;
}

/** An error message folded under a summary of its first line. */
export function ErrorDetails({ error }: { error: string | null }) {
    if (!error) return null;
    const [first, ...rest] = error.trim().split('\n');

    if (rest.length === 0 && first.length <= 160) {
        return <p className="mt-1 text-xs break-words text-destructive">{first}</p>;
    }

    return (
        <details className="mt-1 text-xs">
            <summary className="cursor-pointer break-words text-destructive">
                {first.length > 160 ? `${first.slice(0, 160)}…` : first}
            </summary>
            <pre className="mt-2 max-h-64 overflow-auto rounded-md border bg-muted p-2 font-mono text-[11px] leading-4 whitespace-pre-wrap text-foreground">
                {error}
            </pre>
        </details>
    );
}

function sourceLabel(sources: SourceInfo[], key: string): string {
    return sources.find((source) => source.key === key)?.label ?? key;
}

/** Runs from every source as one list that reads well on a phone. */
export function RunList({
    runs,
    sources,
    canManage,
    empty,
}: {
    runs: Run[];
    sources: SourceInfo[];
    canManage: boolean;
    empty: string;
}) {
    if (runs.length === 0) {
        return <p className="py-6 text-center text-sm text-muted-foreground">{empty}</p>;
    }

    return (
        <ul className="-mx-4 divide-y">
            {runs.map((run) => (
                <li key={`${run.source}-${run.id}`} className="flex flex-wrap items-start gap-x-3 gap-y-2 px-4 py-3">
                    <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                            <StatusBadge status={run.status} />
                            {run.href ? (
                                <Link href={run.href} className="font-medium break-all text-primary hover:underline">
                                    {run.name}
                                </Link>
                            ) : (
                                <span className="font-medium break-all text-foreground">{run.name}</span>
                            )}
                        </div>
                        <p className="mt-1 text-xs text-muted-foreground">
                            {[
                                sourceLabel(sources, run.source),
                                run.detail,
                                ago(run.finished_at ?? run.started_at ?? run.queued_at),
                                duration(run.duration_ms),
                                run.attempts > 1 ? `attempt ${run.attempts}` : '',
                            ]
                                .filter(Boolean)
                                .join(' · ')}
                        </p>
                        <ErrorDetails error={run.error} />
                    </div>
                    {canManage && (run.can_retry || run.can_cancel) && <RunActions run={run} />}
                </li>
            ))}
        </ul>
    );
}

export function RunActions({ run }: { run: Run }) {
    const base = `/monitoring/runs/${run.source}/${run.id}`;

    return (
        <div className="flex shrink-0 gap-2">
            {run.can_retry && (
                <Button
                    size="sm"
                    variant="outline"
                    onClick={() => router.post(`${base}/retries`, {}, { preserveScroll: true })}
                >
                    Retry
                </Button>
            )}
            {run.can_cancel && (
                <Button
                    size="sm"
                    variant="outline"
                    onClick={() => router.post(`${base}/cancellation`, {}, { preserveScroll: true })}
                >
                    Cancel
                </Button>
            )}
        </div>
    );
}

export function FailedJobList({ jobs, canManage }: { jobs: FailedJob[]; canManage: boolean }) {
    if (jobs.length === 0) {
        return <p className="py-6 text-center text-sm text-muted-foreground">No failed jobs.</p>;
    }

    return (
        <ul className="-mx-4 divide-y">
            {jobs.map((job) => (
                <li key={job.id} className="flex flex-wrap items-start gap-x-3 gap-y-2 px-4 py-3">
                    <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                            <StatusBadge status="failed" />
                            <span className="font-medium break-all text-foreground">{shortName(job.name)}</span>
                        </div>
                        <p className="mt-1 text-xs text-muted-foreground">
                            Queue {job.queue} · failed {ago(job.failed_at)}
                        </p>
                        <ErrorDetails error={job.error} />
                    </div>
                    {canManage && (
                        <div className="flex shrink-0 gap-2">
                            <Button
                                size="sm"
                                variant="outline"
                                onClick={() =>
                                    router.post(
                                        `/monitoring/failed-jobs/${job.id}/retries`,
                                        {},
                                        { preserveScroll: true },
                                    )
                                }
                            >
                                Retry
                            </Button>
                            <Button
                                size="sm"
                                variant="ghost"
                                onClick={() =>
                                    router.delete(`/monitoring/failed-jobs/${job.id}`, { preserveScroll: true })
                                }
                            >
                                Dismiss
                            </Button>
                        </div>
                    )}
                </li>
            ))}
        </ul>
    );
}

export function shortName(name: string): string {
    return name.slice(name.lastIndexOf('/') + 1);
}
