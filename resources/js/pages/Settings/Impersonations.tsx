import { Link } from '@inertiajs/react';

import { Badge, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';

interface Person {
    id: number;
    name: string;
}

interface Row {
    id: number;
    reason: string;
    mode: 'view' | 'act';
    act_reason: string | null;
    act_started_at: string | null;
    ended_at: string | null;
    ended_by: 'returned' | 'signed_out' | 'timed_out' | null;
    created_at: string;
    impersonator?: Person;
    user?: Person;
    client?: Person;
    actions: {
        id: number;
        method: string;
        path: string;
        failed: boolean;
        created_at: string;
    }[];
}

const endings = {
    returned: 'returned',
    signed_out: 'signed out',
    timed_out: 'timed out',
};

export default function Impersonations({ impersonations }: { impersonations: Row[] }) {
    return (
        <SettingsLayout
            title="Portal views"
            description="Every time staff viewed the portal as a client contact, why, and anything they changed while acting as them. Newest first."
        >
            <Panel>
                {impersonations.length === 0 ? (
                    <p className="py-6 text-center text-sm text-muted-foreground">
                        Nobody has viewed the portal as a contact yet.
                    </p>
                ) : (
                    <ul className="-my-2 divide-y divide-border">
                        {impersonations.map((row) => (
                            <li key={row.id} className="py-3 text-sm">
                                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                                    <span className="font-medium text-foreground">{row.impersonator?.name}</span>
                                    <span className="text-muted-foreground">as</span>
                                    <span className="font-medium text-foreground">{row.user?.name}</span>
                                    {row.client && (
                                        <Link
                                            href={`/clients/${row.client.id}`}
                                            className="text-primary hover:underline"
                                        >
                                            {row.client.name}
                                        </Link>
                                    )}
                                    <Badge variant={row.mode === 'act' ? 'warning' : 'secondary'}>
                                        {row.mode === 'act' ? 'Acted as' : 'Viewed'}
                                    </Badge>
                                    {!row.ended_at && <Badge variant="info">In progress</Badge>}
                                </div>
                                <p className="mt-1 text-muted-foreground">
                                    {formatDateTime(row.created_at)}
                                    {row.ended_at &&
                                        ` to ${formatDateTime(row.ended_at)}${row.ended_by ? ` (${endings[row.ended_by]})` : ''}`}
                                </p>
                                <p className="mt-1 text-foreground">Why: {row.reason}</p>
                                {row.act_reason && <p className="mt-1 text-foreground">Why acting: {row.act_reason}</p>}
                                {row.actions.length > 0 && (
                                    <ul className="mt-2 space-y-0.5 font-mono text-xs text-muted-foreground">
                                        {row.actions.map((action) => (
                                            <li key={action.id}>
                                                {formatDateTime(action.created_at)} {action.method} {action.path}
                                                {action.failed && ' (refused or failed)'}
                                            </li>
                                        ))}
                                    </ul>
                                )}
                            </li>
                        ))}
                    </ul>
                )}
            </Panel>
        </SettingsLayout>
    );
}
