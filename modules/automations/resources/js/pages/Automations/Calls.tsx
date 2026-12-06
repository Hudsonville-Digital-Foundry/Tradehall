import { Badge } from '@/components/ui';

import type { Call, DryRun } from './types';

const kinds = { http: 'HTTP', mail: 'Email', tool: 'Tool' } as const;

/** Calls lists what a script did, or in a dry run, what it would have done. */
export function Calls({ calls, dry }: { calls: Call[]; dry: boolean }) {
    if (calls.length === 0) {
        return <p className="text-sm text-stone-500">{dry ? 'It would have done nothing.' : 'It did nothing.'}</p>;
    }

    return (
        <ul className="space-y-2 text-sm">
            {calls.map((call, i) => (
                <li key={i} className="flex flex-wrap items-start gap-2">
                    <Badge tone={call.error ? 'bad' : 'neutral'}>{kinds[call.kind]}</Badge>
                    <span className="min-w-0 flex-1 break-words">
                        {call.summary}
                        {call.secret && <span className="text-stone-500"> using secret {call.secret}</span>}
                        {call.error && <span className="block text-red-700">{call.error}</span>}
                    </span>
                    {!call.performed && !call.error && <Badge tone="warn">{dry ? 'Would do' : 'Not done'}</Badge>}
                </li>
            ))}
        </ul>
    );
}

export function Logs({ logs }: { logs: string[] }) {
    if (logs.length === 0) {
        return null;
    }

    return (
        <pre className="mt-3 overflow-x-auto rounded bg-stone-100 p-2 text-xs whitespace-pre-wrap text-stone-700">
            {logs.join('\n')}
        </pre>
    );
}

/** DryRunResult is a replay against sample events, for reviewing a draft before it goes live. */
export function DryRunResult({ result }: { result: DryRun }) {
    return (
        <div className="space-y-4">
            <dl className="grid gap-3 text-sm sm:grid-cols-3">
                <div>
                    <dt className="text-xs text-stone-500">Outside services</dt>
                    <dd>{result.domains.length > 0 ? result.domains.join(', ') : 'None'}</dd>
                </div>
                <div>
                    <dt className="text-xs text-stone-500">Secrets used</dt>
                    <dd>{result.secrets.length > 0 ? result.secrets.join(', ') : 'None'}</dd>
                </div>
                <div>
                    <dt className="text-xs text-stone-500">Failed samples</dt>
                    <dd>
                        {result.failures} of {result.samples.length}
                    </dd>
                </div>
            </dl>
            {result.missing_secrets.length > 0 && (
                <p className="rounded bg-amber-50 px-3 py-2 text-sm text-amber-900">
                    Add {result.missing_secrets.join(', ')} under Settings, Automation secrets, before this runs for
                    real.
                </p>
            )}
            {result.samples.map((sample, i) => (
                <div key={i} className="border-t border-stone-100 pt-3">
                    <p className="mb-2 text-xs font-medium text-stone-500">{sample.label}</p>
                    <Calls calls={sample.calls} dry />
                    {sample.error && <p className="mt-2 text-sm text-red-700">Failed: {sample.error}</p>}
                    <Logs logs={sample.logs} />
                </div>
            ))}
        </div>
    );
}
