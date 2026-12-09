import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import type { Client } from '@/types';

import { AccessCell, type TenantRow } from './shared';

export default function ClientM365({
    client,
    tenants,
    can_manage,
}: {
    client: Client;
    tenants: TenantRow[];
    can_manage: boolean;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Microsoft 365"
                actions={can_manage && <ButtonLink href={`/m365/create?client=${client.id}`}>New tenant</ButtonLink>}
            >
                <Table
                    headers={['Tenant', 'Seats', 'Unused', 'Admin access']}
                    hideOnPhones={[3, 4]}
                    empty="No tenants yet."
                >
                    {tenants.map((tenant) => (
                        <tr key={tenant.id}>
                            <Cell>
                                <Link href={`/m365/${tenant.id}`} className="font-medium text-primary hover:underline">
                                    {tenant.name}
                                </Link>
                                <div className="text-xs text-muted-foreground">{tenant.domain}</div>
                            </Cell>
                            <Cell>{tenant.seats}</Cell>
                            <Cell>{tenant.unused}</Cell>
                            <Cell>
                                <AccessCell tenant={tenant} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
