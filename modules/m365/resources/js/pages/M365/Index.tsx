import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { AccessCell, type TenantRow } from './shared';

export default function M365Index({ tenants, can_manage }: { tenants: TenantRow[]; can_manage: boolean }) {
    return (
        <AppLayout title="Microsoft 365">
            <PageHeader
                title="Microsoft 365"
                description="Client tenants, how you reach them, and the licenses they pay for."
                actions={can_manage && <ButtonLink href="/m365/create">New tenant</ButtonLink>}
            />
            <Panel>
                <Table
                    headers={['Tenant', 'Seats', 'Unused', 'Admin access']}
                    hideOnPhones={[3, 4]}
                    empty="No tenants yet. Add a client's Microsoft 365 tenant and its licenses."
                >
                    {tenants.map((tenant) => (
                        <tr key={tenant.id}>
                            <Cell>
                                <Link href={`/m365/${tenant.id}`} className="font-medium text-primary hover:underline">
                                    {tenant.name}
                                </Link>
                                <div className="text-xs text-muted-foreground">
                                    {tenant.client?.name} · {tenant.domain}
                                </div>
                            </Cell>
                            <Cell>
                                {tenant.seats}
                                {tenant.billing_mismatches > 0 && (
                                    <div className="text-xs text-destructive">
                                        {tenant.billing_mismatches === 1
                                            ? "1 subscription doesn't match its agreement"
                                            : `${tenant.billing_mismatches} subscriptions don't match their agreements`}
                                    </div>
                                )}
                            </Cell>
                            <Cell>{tenant.unused}</Cell>
                            <Cell>
                                <AccessCell tenant={tenant} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
