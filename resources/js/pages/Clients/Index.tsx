import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { Client } from '@/types';

export default function ClientsIndex({ clients, can_create }: { clients: Client[]; can_create: boolean }) {
    return (
        <AppLayout title="Clients">
            <PageHeader
                title="Clients"
                actions={can_create && <ButtonLink href="/clients/create">New client</ButtonLink>}
            />
            <Panel>
                <Table headers={['Name', 'Email', 'Phone']} hideOnPhones={[3]} empty="No clients yet.">
                    {clients.map((client) => (
                        <tr key={client.id}>
                            <Cell>
                                <Link
                                    href={`/clients/${client.id}`}
                                    className="font-medium text-amber-800 hover:underline"
                                >
                                    {client.name}
                                </Link>
                            </Cell>
                            <Cell>{client.email}</Cell>
                            <Cell>{client.phone}</Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
