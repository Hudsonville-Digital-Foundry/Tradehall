import { Badge, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import { type Run, type Shared, ErrorDetails, MonitoringTabs, StatusBadge, ago, duration, until } from './shared';

interface ScheduledTask {
    name: string;
    expression: string;
    schedule: string;
    next: string | null;
    locked: boolean;
    last_run: Run | null;
    last_success: string | null;
}

interface Props extends Shared {
    tasks: ScheduledTask[];
    scheduler_last_ran: string | null;
}

export default function Schedule({ tasks, scheduler_last_ran }: Props) {
    const late = !scheduler_last_ran || Date.now() - new Date(scheduler_last_ran).getTime() > 11 * 60_000;

    return (
        <AppLayout title="Schedule">
            <PageHeader
                title="Monitoring"
                description="Background jobs, scheduled tasks, automations, and agents in one place."
            />
            <MonitoringTabs />
            <Panel
                title="Scheduled tasks"
                description={
                    late
                        ? `The scheduler last ran ${ago(scheduler_last_ran)}. Check that the scheduler process is running.`
                        : `The scheduler last ran ${ago(scheduler_last_ran)}. Times are in your time zone.`
                }
            >
                <Table
                    headers={['Task', 'Runs', 'Next run', 'Last run']}
                    hideOnPhones={[2, 3]}
                    empty="Nothing is scheduled."
                >
                    {tasks.map((task) => (
                        <tr key={task.name} className="align-top">
                            <Cell className="align-top">
                                <span className="font-medium break-all text-foreground">{task.name}</span>
                                {task.locked && (
                                    <Badge tone="warn" className="ml-2">
                                        running
                                    </Badge>
                                )}
                                <span className="block text-xs text-muted-foreground sm:hidden">{task.schedule}</span>
                            </Cell>
                            <Cell className="align-top">
                                {task.schedule}
                                {task.schedule !== task.expression && (
                                    <code className="block text-xs text-muted-foreground">{task.expression}</code>
                                )}
                            </Cell>
                            <Cell className="align-top">
                                {task.next ? (
                                    <>
                                        {formatDateTime(task.next)}
                                        <span className="block text-xs text-muted-foreground">
                                            in {until(task.next)}
                                        </span>
                                    </>
                                ) : (
                                    'Not within four years'
                                )}
                            </Cell>
                            <Cell className="align-top">
                                {task.last_run ? (
                                    <>
                                        <div className="flex flex-wrap items-center gap-2">
                                            <StatusBadge status={task.last_run.status} />
                                            <span className="text-xs text-muted-foreground">
                                                {ago(task.last_run.started_at ?? task.last_run.queued_at)}
                                                {task.last_run.duration_ms !== null &&
                                                    ` · ${duration(task.last_run.duration_ms)}`}
                                            </span>
                                        </div>
                                        <ErrorDetails error={task.last_run.error} />
                                        {task.last_run.status === 'failed' && (
                                            <span className="mt-1 block text-xs text-muted-foreground">
                                                Last succeeded {ago(task.last_success)}
                                            </span>
                                        )}
                                    </>
                                ) : (
                                    <span className="text-muted-foreground">Not yet</span>
                                )}
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
