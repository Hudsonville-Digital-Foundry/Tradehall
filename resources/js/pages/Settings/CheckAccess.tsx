import { router } from '@inertiajs/react';
import { useState } from 'react';

import { Badge, Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Person {
    id: number;
    name: string;
    kind: 'staff' | 'agent' | 'contact';
    client: string | null;
}

interface Group {
    name: string;
    permissions: { key: string; label: string }[];
}

interface Reason {
    permission: string;
    effect: 'allow' | 'deny';
    from: string;
    says: string;
    outcome: 'holds' | 'fails' | 'per_record';
    decides: boolean;
}

interface Answer {
    allowed: boolean;
    active: boolean;
    reasons: Reason[];
}

interface Props {
    people: Person[];
    clients: { id: number; name: string; parent_id: number | null }[];
    groups: Group[];
    question: { user_id: number; permission: string; client_id: number };
    answer: Answer | null;
}

const sources: Record<string, string> = {
    role: 'Their role',
    person: 'Their own grant',
    portal: 'Portal access',
    assigned_clients_only: 'Kept to assigned clients',
};

const outcomes: Record<Reason['outcome'], string> = {
    holds: 'Applies',
    fails: "Doesn't apply",
    per_record: 'Depends on the record',
};

const toneOf = (reason: Reason) => {
    if (reason.outcome === 'fails') {
        return 'neutral';
    }
    if (reason.outcome === 'per_record') {
        return 'warn';
    }

    return reason.effect === 'deny' ? 'bad' : 'good';
};

const kinds: Record<Person['kind'], string> = { staff: 'Staff', agent: 'Agents', contact: 'Client contacts' };

export default function CheckAccess({ people, clients, groups, question, answer }: Props) {
    const [userID, setUserID] = useState(question.user_id || 0);
    const [permission, setPermission] = useState(question.permission || '');
    const [clientID, setClientID] = useState(question.client_id || 0);

    const check = (event: React.FormEvent) => {
        event.preventDefault();
        const query: Record<string, string | number> = { user_id: userID, permission };
        if (clientID) {
            query.client_id = clientID;
        }
        router.get('/settings/check-access', query, { preserveState: true, preserveScroll: true });
    };

    const label = (key: string) =>
        groups.flatMap((group) => group.permissions).find((item) => item.key === key)?.label ?? key;

    return (
        <SettingsLayout
            title="Check access"
            description="See whether someone can use a permission, at all or on one client's records, and which grant decides it. Deny grants win over allow grants."
        >
            <form onSubmit={check} className="space-y-6">
                <Panel title="Question">
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                        <Field label="Who">
                            <select
                                value={userID}
                                onChange={(event) => setUserID(Number(event.target.value))}
                                className={inputClass}
                            >
                                <option value={0}>Pick someone</option>
                                {(Object.keys(kinds) as Person['kind'][]).map((kind) => (
                                    <optgroup key={kind} label={kinds[kind]}>
                                        {people
                                            .filter((person) => person.kind === kind)
                                            .map((person) => (
                                                <option key={person.id} value={person.id}>
                                                    {person.client ? `${person.name} (${person.client})` : person.name}
                                                </option>
                                            ))}
                                    </optgroup>
                                ))}
                            </select>
                        </Field>
                        <Field label="Can they">
                            <select
                                value={permission}
                                onChange={(event) => setPermission(event.target.value)}
                                className={inputClass}
                            >
                                <option value="">Pick a permission</option>
                                {groups.map((group) => (
                                    <optgroup key={group.name} label={group.name}>
                                        {group.permissions.map((item) => (
                                            <option key={item.key} value={item.key}>
                                                {item.label}
                                            </option>
                                        ))}
                                    </optgroup>
                                ))}
                            </select>
                        </Field>
                        <Field label="For">
                            <select
                                value={clientID}
                                onChange={(event) => setClientID(Number(event.target.value))}
                                className={inputClass}
                            >
                                <option value={0}>Any record</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.parent_id ? `  ${client.name}` : client.name}
                                    </option>
                                ))}
                            </select>
                        </Field>
                    </div>
                    <div className="mt-4">
                        <Button type="submit" disabled={!userID || !permission}>
                            Check
                        </Button>
                    </div>
                </Panel>
            </form>

            {answer && (
                <Panel title="Answer" className="mt-6">
                    <div className="space-y-4 text-sm">
                        <p className="flex flex-wrap items-center gap-2">
                            <Badge tone={answer.allowed ? 'good' : 'bad'}>
                                {answer.allowed ? 'Allowed' : 'Not allowed'}
                            </Badge>
                            <span>
                                {label(question.permission)}
                                {question.client_id
                                    ? ` for ${clients.find((client) => client.id === question.client_id)?.name ?? 'that client'}`
                                    : ', at least for some records'}
                            </span>
                        </p>
                        {!answer.active && (
                            <p className="text-muted-foreground">Their account is deactivated, so they hold nothing.</p>
                        )}
                        {answer.active && answer.reasons.length === 0 && (
                            <p className="text-muted-foreground">No grant covers this permission for them.</p>
                        )}
                        {answer.reasons.length > 0 && (
                            <ul className="divide-y divide-border rounded-md border border-border">
                                {answer.reasons.map((reason, index) => (
                                    <li key={index} className="flex flex-wrap items-start justify-between gap-3 p-3">
                                        <div>
                                            <div className="font-medium">
                                                {reason.effect === 'deny' ? 'Denies' : 'Allows'}{' '}
                                                {reason.permission === '*' ? 'every permission' : 'it'}
                                                {reason.says ? ` ${reason.says}` : ''}
                                            </div>
                                            <div className="text-xs text-muted-foreground">
                                                {sources[reason.from] ?? reason.from}
                                            </div>
                                        </div>
                                        <div className="flex items-center gap-2">
                                            {reason.decides && <Badge tone="neutral">Decides</Badge>}
                                            <Badge tone={toneOf(reason)}>{outcomes[reason.outcome]}</Badge>
                                        </div>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </div>
                </Panel>
            )}
        </SettingsLayout>
    );
}
