import { Link } from '@inertiajs/react';

import { Badge, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import ActionList from './ActionList';
import { type AgentAction, type AgentRun, type TranscriptBlock, runTone } from './types';

export default function AgentRunPage({ run, actions }: { run: AgentRun; actions: AgentAction[] }) {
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
                actions={<Badge tone={runTone[run.status]}>{run.status}</Badge>}
            />
            <div className="space-y-6">
                {run.error && (
                    <Panel>
                        <p className="text-sm text-destructive">{run.error}</p>
                    </Panel>
                )}
                {run.output && (
                    <Panel title="Summary">
                        <p className="text-sm whitespace-pre-wrap text-foreground">{run.output}</p>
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
                        {run.transcript
                            .slice(1)
                            .flatMap((message, index) =>
                                blocks(message.content).map((block, position) => (
                                    <Step key={`${index}-${position}`} block={block} />
                                )),
                            )}
                    </ol>
                    {run.transcript.length <= 1 && <p className="text-sm text-muted-foreground">Nothing yet.</p>}
                </Panel>
            </div>
        </AppLayout>
    );
}

function blocks(content: string | TranscriptBlock[]): TranscriptBlock[] {
    return typeof content === 'string' ? [{ type: 'text', text: content }] : content;
}

function Step({ block }: { block: TranscriptBlock }) {
    if (block.type === 'text' && block.text) {
        return <li className="text-sm whitespace-pre-wrap text-foreground">{block.text}</li>;
    }

    if (block.type === 'tool_use') {
        return (
            <li className="text-sm">
                <div className="font-medium text-foreground">Used {block.name}</div>
                <pre className="mt-1 overflow-x-auto rounded bg-muted p-2 text-xs whitespace-pre-wrap text-muted-foreground">
                    {JSON.stringify(block.input, null, 2)}
                </pre>
            </li>
        );
    }

    if (block.type === 'tool_result') {
        const text = typeof block.content === 'string' ? block.content : JSON.stringify(block.content);

        return (
            <li className={`text-xs ${block.is_error ? 'text-destructive' : 'text-muted-foreground'}`}>
                <details>
                    <summary className="cursor-pointer">{block.is_error ? 'Tool error' : 'Tool result'}</summary>
                    <pre className="mt-1 overflow-x-auto rounded bg-muted p-2 whitespace-pre-wrap">{text}</pre>
                </details>
            </li>
        );
    }

    return null;
}
