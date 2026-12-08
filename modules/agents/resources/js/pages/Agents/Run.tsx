import { Link } from '@inertiajs/react';
import { statusLabel } from '@/lib/format';

import Markdown from '@/components/Markdown';
import { Badge, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import ActionList from './ActionList';
import { type AgentAction, type AgentRun, type RunStep, runTone } from './types';

interface Props {
    run: AgentRun;
    output_html: string | null;
    steps: RunStep[];
    actions: AgentAction[];
}

export default function AgentRunPage({ run, output_html, steps, actions }: Props) {
    return (
        <AppLayout title={`Run #${run.id}`}>
            <PageHeader
                title={`Run #${run.id}`}
                description={
                    <>
                        <Link className="text-primary hover:underline" href={`/agents/${run.agent_id}`}>
                            {run.agent?.name}
                        </Link>
                        {', started by '}
                        {run.signal_key ?? run.trigger}
                        {run.client && `, for ${run.client.name}`}
                        {`, ${(run.input_tokens + run.output_tokens).toLocaleString()} tokens`}
                    </>
                }
                actions={<Badge tone={runTone[run.status]}>{statusLabel(run.status)}</Badge>}
            />
            <div className="space-y-6">
                {run.error && (
                    <Panel>
                        <p className="text-sm text-destructive">{run.error}</p>
                    </Panel>
                )}
                {output_html && (
                    <Panel title="Summary">
                        <Markdown html={output_html} />
                    </Panel>
                )}
                {actions.length > 0 && (
                    <Panel title="Actions for approval">
                        <ActionList actions={actions} />
                    </Panel>
                )}
                <Panel title="Task">
                    <p className="text-sm whitespace-pre-wrap text-foreground">{run.input}</p>
                </Panel>
                <Panel title="What it did">
                    <ol className="space-y-3">
                        {steps.map((step, index) => (
                            <Step key={index} step={step} />
                        ))}
                    </ol>
                    {steps.length === 0 && (
                        <p className="text-sm text-muted-foreground">
                            {run.transcript.length > 1 ? 'Nothing besides the summary above.' : 'Nothing yet.'}
                        </p>
                    )}
                </Panel>
            </div>
        </AppLayout>
    );
}

function Step({ step }: { step: RunStep }) {
    if (step.type === 'text' && step.html) {
        return (
            <li>
                <Markdown html={step.html} />
            </li>
        );
    }

    if (step.type === 'tool_use') {
        return (
            <li className="min-w-0 text-sm">
                <div className="font-medium break-words text-foreground">Used {step.name}</div>
                <pre className="mt-1 overflow-x-auto rounded bg-muted p-2 text-xs whitespace-pre-wrap text-muted-foreground">
                    {JSON.stringify(step.input, null, 2)}
                </pre>
            </li>
        );
    }

    if (step.type === 'tool_result') {
        const text = typeof step.content === 'string' ? step.content : JSON.stringify(step.content);

        return (
            <li className={`min-w-0 text-xs ${step.is_error ? 'text-destructive' : 'text-muted-foreground'}`}>
                <details>
                    <summary className="cursor-pointer">{step.is_error ? 'Tool error' : 'Tool result'}</summary>
                    <pre className="mt-1 overflow-x-auto rounded bg-muted p-2 whitespace-pre-wrap">{text}</pre>
                </details>
            </li>
        );
    }

    return null;
}
