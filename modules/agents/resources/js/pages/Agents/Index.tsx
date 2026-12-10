import { Link } from '@inertiajs/react';
import { Eye, Pencil } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { statusLabel } from '@/lib/format';
import type { ListState } from '@/types';

import { Badge, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import ActionList from './ActionList';
import { type Agent, type AgentAction, type AgentRun, runTone } from './types';

interface Props {
    agents: Agent[];
    list: ListState;
    pending: AgentAction[];
    runs: AgentRun[];
    configured: boolean;
}

const columns: Column<Agent>[] = [
    {
        key: 'name',
        header: 'Name',
        sort: 'name',
        cell: (agent) => (
            <div>
                <Link
                    className="font-medium text-foreground hover:text-primary hover:underline"
                    href={`/agents/${agent.id}`}
                >
                    {agent.name}
                </Link>
                {agent.description && <div className="text-xs text-muted-foreground">{agent.description}</div>}
            </div>
        ),
    },
    { key: 'starts', header: 'Starts on', cell: (agent) => startsOn(agent) },
    { key: 'tools', header: 'Tools', hideOnPhones: true, cell: (agent) => agent.tools.length },
    {
        key: 'status',
        header: '',
        align: 'right',
        cell: (agent) => !agent.active && <Badge>Paused</Badge>,
    },
];

export default function AgentsIndex({ agents, list, pending, runs, configured }: Props) {
    return (
        <AppLayout title="Agents">
            <PageHeader
                title="Agents"
                description="AI agents that work in Tradehall with their own account and the tools you give them."
                actions={<ButtonLink href="/agents/create">New agent</ButtonLink>}
            />
            <div className="space-y-6">
                {!configured && (
                    <Panel>
                        <p className="text-sm text-primary">
                            Agents are off until Claude is connected under{' '}
                            <a href="/settings/integrations#anthropic" className="underline">
                                Settings &gt; Integrations
                            </a>
                            . You can still set them up.
                        </p>
                    </Panel>
                )}
                <Panel title={`Waiting for approval (${pending.length})`}>
                    <ActionList actions={pending} showAgent />
                </Panel>
                <section className="space-y-3">
                    <h2 className="text-base font-semibold text-foreground">Agents</h2>
                    <DataTable
                        list={list}
                        rows={agents}
                        columns={columns}
                        rowKey={(agent) => agent.id}
                        empty="No agents yet."
                        rowActions={(agent) => [
                            { label: 'Open', icon: Eye, href: `/agents/${agent.id}` },
                            { label: 'Edit', icon: Pencil, href: `/agents/${agent.id}/edit` },
                        ]}
                    />
                </section>
                <Panel title="Recent runs">
                    <Table headers={['Run', 'Agent', 'Started by', 'Status']} hideOnPhones={[3]} empty="No runs yet.">
                        {runs.map((run) => (
                            <tr key={run.id}>
                                <Cell>
                                    <Link className="text-primary hover:underline" href={`/agent-runs/${run.id}`}>
                                        #{run.id}
                                    </Link>
                                </Cell>
                                <Cell>{run.agent?.name}</Cell>
                                <Cell>{run.signal_key ?? run.trigger}</Cell>
                                <Cell>
                                    <Badge tone={runTone[run.status]}>{statusLabel(run.status)}</Badge>
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
        </AppLayout>
    );
}

export function startsOn(agent: Agent): string {
    const starts = [...agent.signals];

    if (agent.intake_key) {
        starts.push('intake form');
    }

    return starts.length > 0 ? starts.join(', ') : 'by hand';
}
