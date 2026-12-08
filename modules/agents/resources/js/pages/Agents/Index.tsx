import { Link } from '@inertiajs/react';
import { statusLabel } from '@/lib/format';

import { Badge, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import ActionList from './ActionList';
import { type Agent, type AgentAction, type AgentRun, runTone } from './types';

interface Props {
    agents: Agent[];
    pending: AgentAction[];
    runs: AgentRun[];
    configured: boolean;
}

export default function AgentsIndex({ agents, pending, runs, configured }: Props) {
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
                <Panel title="Agents">
                    <Table headers={['Name', 'Starts on', 'Tools', '']} hideOnPhones={[3]} empty="No agents yet.">
                        {agents.map((agent) => (
                            <tr key={agent.id}>
                                <Cell>
                                    <Link
                                        className="font-medium text-primary hover:underline"
                                        href={`/agents/${agent.id}`}
                                    >
                                        {agent.name}
                                    </Link>
                                    {agent.description && (
                                        <div className="text-xs text-muted-foreground">{agent.description}</div>
                                    )}
                                </Cell>
                                <Cell>{startsOn(agent)}</Cell>
                                <Cell>{agent.tools.length}</Cell>
                                <Cell className="text-right">{!agent.active && <Badge>Paused</Badge>}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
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
