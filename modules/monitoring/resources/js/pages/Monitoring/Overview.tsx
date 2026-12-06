import { Link } from '@inertiajs/react';

import { PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import {
    type Backlog,
    type FailedJob,
    type Run,
    type Shared,
    FailedJobList,
    MonitoringTabs,
    RunList,
    StatCard,
    ago,
} from './shared';

interface Props extends Shared {
    backlog: Backlog;
    backlog_minutes: number;
    failed_jobs: FailedJob[];
    failed_count: number;
    failures_24h: number;
    problems: Run[];
    recent: Run[];
    scheduler_last_ran: string | null;
}

const minute = 60_000;

export default function Overview(props: Props) {
    const { backlog, failed_jobs, failed_count, failures_24h, problems, recent, scheduler_last_ran } = props;
    const waited = backlog.oldest_pending ? Date.now() - new Date(backlog.oldest_pending).getTime() : 0;
    const backedUp = waited >= props.backlog_minutes * minute;
    const schedulerLate = !scheduler_last_ran || Date.now() - new Date(scheduler_last_ran).getTime() > 11 * minute;
    const attention = failed_jobs.length + problems.length;

    return (
        <AppLayout title="Monitoring">
            <PageHeader
                title="Monitoring"
                description="Background jobs, scheduled tasks, automations, and agents in one place."
            />
            <MonitoringTabs />
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
                <StatCard
                    label="Waiting in the queue"
                    value={backlog.supported ? backlog.pending : '–'}
                    detail={
                        backlog.supported
                            ? backedUp
                                ? `Oldest waiting ${ago(backlog.oldest_pending).replace(' ago', '')}`
                                : `${backlog.running} running, ${backlog.delayed} delayed`
                            : `The ${backlog.driver} driver doesn't count jobs`
                    }
                    tone={backedUp ? 'attention' : 'neutral'}
                    href="/monitoring/queue"
                />
                <StatCard
                    label="Failed jobs"
                    value={failed_count}
                    detail={failed_count > 0 ? 'Waiting for retry' : 'None waiting'}
                    tone={failed_count > 0 ? 'attention' : 'neutral'}
                    href="/monitoring/queue"
                />
                <StatCard
                    label="Failures, last 24 hours"
                    value={failures_24h}
                    detail="Jobs, tasks, and runs"
                    tone={failures_24h > 0 ? 'attention' : 'neutral'}
                    href="/monitoring/history?status=failed"
                />
                <StatCard
                    label="Scheduler"
                    value={schedulerLate ? 'Late' : 'Running'}
                    detail={`Last ran ${ago(scheduler_last_ran)}`}
                    tone={schedulerLate ? 'attention' : 'good'}
                    href="/monitoring/schedule"
                />
            </div>
            <div className="mt-6 grid gap-6 lg:grid-cols-2">
                <Panel
                    title="Needs attention"
                    description={attention > 0 ? 'Failed jobs, and runs that failed in the last day.' : undefined}
                >
                    {attention === 0 ? (
                        <p className="py-6 text-center text-sm text-muted-foreground">
                            Nothing needs attention. Everything in the last day ran.
                        </p>
                    ) : (
                        <div className="divide-y">
                            {failed_jobs.length > 0 && (
                                <FailedJobList jobs={failed_jobs} canManage={props.can_manage} />
                            )}
                            {problems.length > 0 && (
                                <RunList
                                    runs={problems}
                                    sources={props.sources}
                                    canManage={props.can_manage}
                                    empty=""
                                />
                            )}
                        </div>
                    )}
                </Panel>
                <Panel
                    title="Recent activity"
                    actions={
                        <Link href="/monitoring/history" className="text-sm text-primary hover:underline">
                            All history
                        </Link>
                    }
                >
                    <RunList
                        runs={recent}
                        sources={props.sources}
                        canManage={props.can_manage}
                        empty="Nothing has run yet."
                    />
                </Panel>
            </div>
        </AppLayout>
    );
}
