import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import type { Client } from '@/types';

import { SyncCell, type CustomerRow } from './shared';

export default function ClientWorkspace({
    client,
    customers,
    can_manage,
}: {
    client: Client;
    customers: CustomerRow[];
    can_manage: boolean;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Google Workspace"
                actions={
                    can_manage && <ButtonLink href={`/workspace/create?client=${client.id}`}>New account</ButtonLink>
                }
            >
                <Table
                    headers={['Account', 'Seats', 'Unused', 'Google sync']}
                    hideOnPhones={[3, 4]}
                    empty="No accounts yet."
                >
                    {customers.map((customer) => (
                        <tr key={customer.id}>
                            <Cell>
                                <Link
                                    href={`/workspace/${customer.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {customer.name}
                                </Link>
                                <div className="text-xs text-muted-foreground">{customer.domain}</div>
                            </Cell>
                            <Cell>{customer.seats}</Cell>
                            <Cell>{customer.unused}</Cell>
                            <Cell>
                                <SyncCell customer={customer} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
