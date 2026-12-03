import { Form, Link } from '@inertiajs/react';

import { Badge, Button, ButtonLink, Cell, Field, PageHeader, Panel, Table, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { startsOn } from './Index';
import { type Agent, type AgentRun, runTone } from './types';

interface ToolRow {
    name: string;
    title: string;
    effect: 'read' | 'write' | null;
    approval: boolean;
    allowed: boolean;
}

interface Props {
    agent: Agent;
    role: string | null;
    tools: ToolRow[];
    runs: AgentRun[];
    intake_url: string | null;
    configured: boolean;
}

export default function AgentShow({ agent, role, tools, runs, intake_url, configured }: Props) {
    return (
        <AppLayout title={agent.name}>
            <PageHeader
                title={agent.name}
                description={agent.description ?? undefined}
                actions={
                    <ButtonLink variant="secondary" href={`/agents/${agent.id}/edit`}>
                        Edit
                    </ButtonLink>
                }
            />
            <div className="grid gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    <Panel title="Run it now">
                        <Form action={`/agents/${agent.id}/runs`} method="post" className="space-y-3">
                            {({ errors, processing }) => (
                                <>
                                    <Field label="Task" error={errors.input}>
                                        <textarea
                                            name="input"
                                            rows={3}
                                            className={inputClass}
                                            placeholder="Summarize every overdue invoice and draft a friendly reminder for each client."
                                        />
                                    </Field>
                                    <Button type="submit" disabled={processing || !configured}>
                                        Start run
                                    </Button>
                                </>
                            )}
                        </Form>
                    </Panel>
                    <Panel title="Runs">
                        <Table
                            headers={['Run', 'Started by', 'Tokens', 'Status']}
                            hideOnPhones={[2, 3]}
                            empty="No runs yet."
                        >
                            {runs.map((run) => (
                                <tr key={run.id}>
                                    <Cell>
                                        <Link
                                            className="text-amber-800 hover:underline"
                                            href={`/agents/runs/${run.id}`}
                                        >
                                            #{run.id}
                                        </Link>
                                    </Cell>
                                    <Cell>{run.signal_key ?? run.trigger}</Cell>
                                    <Cell>{(run.input_tokens + run.output_tokens).toLocaleString()}</Cell>
                                    <Cell>
                                        <Badge tone={runTone[run.status]}>{run.status}</Badge>
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                    <Panel title="Instructions">
                        <p className="text-sm whitespace-pre-wrap text-stone-700">{agent.instructions}</p>
                    </Panel>
                </div>
                <div className="space-y-6">
                    <Panel title="Settings">
                        <dl className="space-y-2 text-sm">
                            <Row label="Status">{agent.active ? 'Active' : 'Paused'}</Row>
                            <Row label="Works as role">{role ?? 'No role'}</Row>
                            <Row label="Model">
                                {agent.model}, {agent.effort} effort
                            </Row>
                            <Row label="Starts on">{startsOn(agent)}</Row>
                        </dl>
                    </Panel>
                    {intake_url && (
                        <Panel title="Intake address">
                            <code className="block rounded bg-stone-100 px-2 py-1 text-xs break-all">{intake_url}</code>
                            <p className="mt-2 text-xs text-stone-500">
                                POST name, email, phone, company, and message as JSON or a form. Limited to 10 a minute.
                            </p>
                        </Panel>
                    )}
                    <Panel title="Tools">
                        <ul className="space-y-2 text-sm">
                            {tools.map((tool) => (
                                <li key={tool.name} className="flex items-center justify-between gap-2">
                                    <span className={tool.allowed ? '' : 'text-stone-400 line-through'}>
                                        {tool.title}
                                    </span>
                                    {!tool.allowed ? (
                                        <Badge tone="bad">Role can't</Badge>
                                    ) : tool.approval ? (
                                        <Badge tone="warn">Needs approval</Badge>
                                    ) : tool.effect === 'write' ? (
                                        <Badge>Acts</Badge>
                                    ) : null}
                                </li>
                            ))}
                        </ul>
                    </Panel>
                </div>
            </div>
        </AppLayout>
    );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-stone-500">{label}</dt>
            <dd>{children}</dd>
        </div>
    );
}
