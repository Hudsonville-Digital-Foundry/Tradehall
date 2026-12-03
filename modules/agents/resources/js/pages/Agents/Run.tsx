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
                        <Link className="text-amber-800 hover:underline" href={`/agents/${run.agent_id}`}>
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
                        <p className="text-sm text-red-700">{run.error}</p>
                    </Panel>
                )}
                {run.output && (
                    <Panel title="Summary">
                        <p className="text-sm whitespace-pre-wrap text-stone-800">{run.output}</p>
                    </Panel>
                )}
                {actions.length > 0 && (
                    <Panel title="Actions for approval">
                        <ActionList actions={actions} />
                    </Panel>
                )}
                <Panel title="Task">
                    <p className="text-sm whitespace-pre-wrap text-stone-700">{run.input}</p>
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
                    {run.transcript.length <= 1 && <p className="text-sm text-stone-500">Nothing yet.</p>}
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
        return <li className="text-sm whitespace-pre-wrap text-stone-800">{block.text}</li>;
    }

    if (block.type === 'tool_use') {
        return (
            <li className="text-sm">
                <div className="font-medium text-stone-700">Used {block.name}</div>
                <pre className="mt-1 overflow-x-auto rounded bg-stone-50 p-2 text-xs whitespace-pre-wrap text-stone-600">
                    {JSON.stringify(block.input, null, 2)}
                </pre>
            </li>
        );
    }

    if (block.type === 'tool_result') {
        const text = typeof block.content === 'string' ? block.content : JSON.stringify(block.content);

        return (
            <li className={`text-xs ${block.is_error ? 'text-red-700' : 'text-stone-500'}`}>
                <details>
                    <summary className="cursor-pointer">{block.is_error ? 'Tool error' : 'Tool result'}</summary>
                    <pre className="mt-1 overflow-x-auto rounded bg-stone-50 p-2 whitespace-pre-wrap">{text}</pre>
                </details>
            </li>
        );
    }

    return null;
}
