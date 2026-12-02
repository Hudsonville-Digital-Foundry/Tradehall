import { router } from '@inertiajs/react';

import { Badge, Button } from '@/components/ui';

import type { AgentAction } from './types';

const tone = { pending: 'warn', done: 'good', rejected: 'neutral', failed: 'bad' } as const;

export default function ActionList({ actions, showAgent = false }: { actions: AgentAction[]; showAgent?: boolean }) {
    if (actions.length === 0) {
        return <p className="py-4 text-center text-sm text-stone-500">Nothing is waiting for approval.</p>;
    }

    const decide = (action: AgentAction, approve: boolean) =>
        router.post(`/agents/actions/${action.id}/decision`, { approve }, { preserveScroll: true });

    return (
        <ul className="divide-y divide-stone-100">
            {actions.map((action) => (
                <li key={action.id} className="space-y-2 py-3">
                    <div className="flex items-center justify-between gap-3">
                        <div className="text-sm">
                            <span className="font-medium">{action.tool}</span>
                            {showAgent && action.agent && (
                                <span className="text-stone-500"> from {action.agent.name}</span>
                            )}
                            {' · '}
                            <a className="text-amber-800 hover:underline" href={`/agents/runs/${action.agent_run_id}`}>
                                run #{action.agent_run_id}
                            </a>
                        </div>
                        {action.status === 'pending' ? (
                            <div className="flex gap-2">
                                <Button onClick={() => decide(action, true)}>Approve</Button>
                                <Button variant="secondary" onClick={() => decide(action, false)}>
                                    Reject
                                </Button>
                            </div>
                        ) : (
                            <Badge tone={tone[action.status]}>{action.status}</Badge>
                        )}
                    </div>
                    <pre className="overflow-x-auto rounded bg-stone-50 p-2 text-xs whitespace-pre-wrap text-stone-700">
                        {JSON.stringify(action.arguments, null, 2)}
                    </pre>
                    {action.result != null && (
                        <pre className="overflow-x-auto rounded bg-stone-50 p-2 text-xs whitespace-pre-wrap text-stone-500">
                            {JSON.stringify(action.result, null, 2)}
                        </pre>
                    )}
                </li>
            ))}
        </ul>
    );
}
