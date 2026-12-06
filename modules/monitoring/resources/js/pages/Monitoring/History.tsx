import { router } from '@inertiajs/react';

import { PageHeader, Panel, Select } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { titleCase } from '@/lib/format';

import { type Run, type Shared, type Status, MonitoringTabs, RunList } from './shared';

interface Props extends Shared {
    runs: Run[];
    filters: { source: string; status: string };
    statuses: Status[];
}

export default function History({ runs, filters, statuses, sources, can_manage }: Props) {
    const filter = (changed: Partial<Props['filters']>) => {
        const next = { ...filters, ...changed };
        const query = Object.fromEntries(Object.entries(next).filter(([, value]) => value !== ''));
        router.get('/monitoring/history', query, { preserveState: true, preserveScroll: true });
    };

    return (
        <AppLayout title="History">
            <PageHeader
                title="Monitoring"
                description="Background jobs, scheduled tasks, automations, and agents in one place."
            />
            <MonitoringTabs />
            <Panel
                title="History"
                description="The latest 100 runs, newest first."
                actions={
                    <div className="flex flex-wrap gap-2">
                        <Select
                            aria-label="Source"
                            value={filters.source}
                            onChange={(event) => filter({ source: event.target.value })}
                            className="w-auto"
                        >
                            <option value="">Everything</option>
                            {sources.map((source) => (
                                <option key={source.key} value={source.key}>
                                    {source.label}
                                </option>
                            ))}
                        </Select>
                        <Select
                            aria-label="Status"
                            value={filters.status}
                            onChange={(event) => filter({ status: event.target.value })}
                            className="w-auto"
                        >
                            <option value="">Any status</option>
                            {statuses.map((status) => (
                                <option key={status} value={status}>
                                    {titleCase(status)}
                                </option>
                            ))}
                        </Select>
                    </div>
                }
            >
                <RunList runs={runs} sources={sources} canManage={can_manage} empty="No runs match." />
            </Panel>
        </AppLayout>
    );
}
