import { Link, useForm } from '@inertiajs/react';
import { Eye, Pencil } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { useLiveHighlight } from '@/lib/live-highlight';
import { statusLabel } from '@/lib/format';
import type { ListState } from '@/types';

import { Badge, Button, ButtonLink, Cell, Field, PageHeader, Panel, Table, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import ActionList from './ActionList';
import { type Agent, type AgentAction, type AgentRun, type MonthUsage, runTone } from './types';
import IntegrationsLink from '@/components/IntegrationsLink';

interface Props {
    agents: Agent[];
    list: ListState;
    pending: AgentAction[];
    runs: AgentRun[];
    configured: boolean;
    usage: MonthUsage;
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

export default function AgentsIndex({ agents, list, pending, runs, configured, usage }: Props) {
    const highlight = useLiveHighlight(runs, (run) => run.id);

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
                            Agents are off until Claude is connected under <IntegrationsLink hash="#anthropic" />. You
                            can still set them up.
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
                <SpendPanel usage={usage} />
                <Panel title="Recent runs">
                    <Table headers={['Run', 'Agent', 'Started by', 'Status']} hideOnPhones={[3]} empty="No runs yet.">
                        {runs.map((run) => (
                            <tr key={run.id} className={highlight(run)}>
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

function SpendPanel({ usage }: { usage: MonthUsage }) {
    const form = useForm({ dollars: usage.budget_cents > 0 ? String(usage.budget_cents / 100) : '' });
    const save = (event: React.FormEvent) => {
        event.preventDefault();
        form.transform((values) => ({ dollars: values.dollars.trim() === '' ? 0 : Number(values.dollars) }));
        form.put('/agents/budget', { preserveScroll: true });
    };
    const rows = [
        ...usage.agents.map((agent) => ({
            key: `agent-${agent.agent_id}`,
            name: agent.name,
            detail: `${agent.runs} ${agent.runs === 1 ? 'run' : 'runs'}${agent.budget ? `, own budget ${agent.budget}` : ''}`,
            spent: agent.spent,
        })),
        ...usage.other.map((other) => ({
            key: `other-${other.purpose}`,
            name: other.purpose,
            detail: `${other.calls} ${other.calls === 1 ? 'call' : 'calls'}`,
            spent: other.spent,
        })),
    ];

    return (
        <Panel title={`Claude spend in ${usage.month}`}>
            <div className="space-y-4">
                <p className="text-sm">
                    <span className="text-2xl font-semibold">{usage.spent}</span>{' '}
                    <span className="text-muted-foreground">
                        of {usage.budget === 'No limit' ? 'no set budget' : `a ${usage.budget} budget`}
                    </span>
                </p>
                {rows.length > 0 && (
                    <Table headers={['Used by', 'Activity', 'Spent']} hideOnPhones={[1]}>
                        {rows.map((row) => (
                            <tr key={row.key}>
                                <Cell>{row.name}</Cell>
                                <Cell>{row.detail}</Cell>
                                <Cell>{row.spent}</Cell>
                            </tr>
                        ))}
                    </Table>
                )}
                <form onSubmit={save} className="flex flex-wrap items-end gap-3">
                    <Field
                        label="Monthly budget (USD)"
                        error={form.errors.dollars}
                        hint="Covers agents, chat, and AI features such as the phone attendant. At 80% you get an email; at 100% AI pauses until the 1st. Empty means no limit."
                    >
                        <input
                            type="number"
                            min="0"
                            step="1"
                            inputMode="decimal"
                            placeholder="No limit"
                            value={form.data.dollars}
                            onChange={(event) => form.setData('dollars', event.target.value)}
                            className={`${inputClass} w-40`}
                        />
                    </Field>
                    <Button type="submit" disabled={form.processing}>
                        Save budget
                    </Button>
                </form>
                <p className="text-xs text-muted-foreground">
                    Estimated from Anthropic's list prices. The Claude Console has the actual bill.
                </p>
            </div>
        </Panel>
    );
}
