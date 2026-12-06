import { Link, router } from '@inertiajs/react';

import { Button, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import {
    type Backlog,
    type FailedJob,
    type Shared,
    FailedJobList,
    MonitoringTabs,
    StatCard,
    ago,
    shortName,
    until,
} from './shared';

interface QueuedJob {
    id: number;
    name: string;
    queue: string;
    state: 'pending' | 'delayed' | 'running';
    attempts: number;
    queued_at: string;
    available_at: string;
    reserved_at: string | null;
    source: string;
}

interface Props extends Shared {
    backlog: Backlog;
    jobs: QueuedJob[];
    failed_jobs: FailedJob[];
    failed_count: number;
}

const stateTone = { pending: 'text-muted-foreground', delayed: 'text-info', running: 'text-warning' } as const;

export default function Queue({ backlog, jobs, failed_jobs, failed_count, sources, can_manage }: Props) {
    return (
        <AppLayout title="Queue">
            <PageHeader
                title="Monitoring"
                description="Background jobs, scheduled tasks, automations, and agents in one place."
            />
            <MonitoringTabs />
            {backlog.supported && (
                <div className="mb-6 grid grid-cols-3 gap-3">
                    <StatCard label="Waiting" value={backlog.pending} />
                    <StatCard label="Running" value={backlog.running} />
                    <StatCard label="Delayed" value={backlog.delayed} />
                </div>
            )}
            <div className="space-y-6">
                <Panel title="Waiting and running" description="Jobs a worker hasn't finished yet, running first.">
                    {backlog.driver !== 'database' ? (
                        <p className="py-6 text-center text-sm text-muted-foreground">
                            Jobs are listed here only with the database queue driver. This installation uses{' '}
                            {backlog.driver}.
                        </p>
                    ) : (
                        <Table
                            headers={['Job', 'Queue', 'State', 'Queued', '']}
                            hideOnPhones={[2, 4]}
                            empty="The queue is empty."
                        >
                            {jobs.map((job) => (
                                <tr key={job.id}>
                                    <Cell>
                                        <span className="font-medium break-all text-foreground">
                                            {shortName(job.name)}
                                        </span>
                                        {job.attempts > 0 && (
                                            <span className="block text-xs text-muted-foreground">
                                                attempt {job.attempts}
                                            </span>
                                        )}
                                    </Cell>
                                    <Cell>{job.queue}</Cell>
                                    <Cell>
                                        <span className={stateTone[job.state]}>
                                            {job.state === 'delayed' ? `in ${until(job.available_at)}` : job.state}
                                        </span>
                                    </Cell>
                                    <Cell>{ago(job.queued_at)}</Cell>
                                    <Cell className="text-right">
                                        {can_manage &&
                                            job.state !== 'running' &&
                                            (job.source ? (
                                                <Link
                                                    href={`/monitoring/history?source=${job.source}&status=queued`}
                                                    className="text-sm whitespace-nowrap text-primary hover:underline"
                                                >
                                                    Cancel in {sources.find((s) => s.key === job.source)?.label}
                                                </Link>
                                            ) : (
                                                <Button
                                                    size="sm"
                                                    variant="outline"
                                                    onClick={() =>
                                                        router.delete(`/monitoring/queued-jobs/${job.id}`, {
                                                            preserveScroll: true,
                                                        })
                                                    }
                                                >
                                                    Cancel
                                                </Button>
                                            ))}
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    )}
                </Panel>
                <Panel
                    title={`Failed jobs${failed_count > 0 ? ` (${failed_count})` : ''}`}
                    description="Jobs that ran out of tries. Retry puts one back on its queue with fresh tries."
                    actions={
                        can_manage &&
                        failed_count > 1 && (
                            <Button
                                size="sm"
                                variant="outline"
                                onClick={() =>
                                    router.post('/monitoring/failed-jobs/retries', {}, { preserveScroll: true })
                                }
                            >
                                Retry all
                            </Button>
                        )
                    }
                >
                    <FailedJobList jobs={failed_jobs} canManage={can_manage} />
                </Panel>
            </div>
        </AppLayout>
    );
}
