import { Link } from '@inertiajs/react';

import { Badge, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime, statusLabel } from '@/lib/format';

import { Calls, Logs } from './Calls';
import { type Run, runTone } from './types';

export default function AutomationRun({ run }: { run: Run }) {
    return (
        <AppLayout title={`Run #${run.id}`}>
            <PageHeader
                title={`${run.dry_run ? 'Test run' : 'Run'} #${run.id}`}
                description={
                    <>
                        <Link className="text-primary hover:underline" href={`/automations/${run.automation_id}`}>
                            {run.automation?.name}
                        </Link>
                        , version {run.version?.number}, {formatDateTime(run.created_at)}
                    </>
                }
                actions={<Badge tone={runTone[run.status]}>{statusLabel(run.status)}</Badge>}
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    {run.error && (
                        <p className="rounded-lg bg-destructive/10 px-4 py-3 text-sm text-destructive">{run.error}</p>
                    )}
                    <Panel title={run.dry_run ? 'What it would have done' : 'What it did'}>
                        <Calls calls={run.calls} dry={run.dry_run} />
                        <Logs logs={run.logs} />
                    </Panel>
                </div>
                <div className="space-y-6">
                    <Panel title="Details">
                        <dl className="space-y-2 text-sm">
                            <div>
                                <dt className="text-xs text-muted-foreground">Attempts</dt>
                                <dd>{run.attempts}</dd>
                            </div>
                            <div>
                                <dt className="text-xs text-muted-foreground">Took</dt>
                                <dd>{run.duration_ms} ms</dd>
                            </div>
                        </dl>
                    </Panel>
                    <Panel title="Event">
                        <pre className="overflow-x-auto text-xs">
                            {run.event ? JSON.stringify(run.event.payload, null, 2) : "The event's example"}
                        </pre>
                    </Panel>
                </div>
            </div>
        </AppLayout>
    );
}
