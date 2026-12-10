import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { SyncCell, type CustomerRow } from './shared';

export default function WorkspaceIndex({ customers, can_manage }: { customers: CustomerRow[]; can_manage: boolean }) {
    return (
        <AppLayout title="Google Workspace">
            <PageHeader
                title="Google Workspace"
                description="Client Google Workspace accounts and the licenses they pay for."
                actions={can_manage && <ButtonLink href="/workspace/create">New account</ButtonLink>}
            />
            <Panel>
                <Table
                    headers={['Account', 'Seats', 'Unused', 'Google sync']}
                    hideOnPhones={[3, 4]}
                    empty="No accounts yet. Add a client's Google Workspace account and its licenses."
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
                                <div className="text-xs text-muted-foreground">
                                    {customer.client?.name} · {customer.domain}
                                </div>
                            </Cell>
                            <Cell>
                                {customer.seats}
                                {customer.billing_mismatches > 0 && (
                                    <div className="text-xs text-destructive">
                                        {customer.billing_mismatches === 1
                                            ? "1 subscription doesn't match its agreement"
                                            : `${customer.billing_mismatches} subscriptions don't match their agreements`}
                                    </div>
                                )}
                            </Cell>
                            <Cell>{customer.unused}</Cell>
                            <Cell>
                                <SyncCell customer={customer} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
