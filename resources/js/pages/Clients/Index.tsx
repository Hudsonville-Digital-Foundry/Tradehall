import { Link } from '@inertiajs/react';

import { CustomFieldFilters, type CustomFieldList, listColumns } from '@/components/CustomFields';
import { ButtonLink, Cell, PageHeader, Panel, Table, buttonVariants } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { Client } from '@/types';

export default function ClientsIndex({
    clients,
    custom_fields,
    can_create,
}: {
    clients: Client[];
    custom_fields: CustomFieldList;
    can_create: boolean;
}) {
    const columns = listColumns(custom_fields);
    const exportHref = `/clients/export${typeof window === 'undefined' ? '' : window.location.search}`;

    return (
        <AppLayout title="Clients">
            <PageHeader
                title="Clients"
                actions={
                    <>
                        <a href={exportHref} className={buttonVariants({ variant: 'outline' })}>
                            Export CSV
                        </a>
                        {can_create && <ButtonLink href="/clients/create">New client</ButtonLink>}
                    </>
                }
            />
            <CustomFieldFilters list={custom_fields} />
            <Panel>
                <Table
                    headers={['Name', 'Email', 'Phone', ...columns.headers]}
                    hideOnPhones={[2, 3]}
                    empty="No clients here."
                >
                    {clients.map((client) => (
                        <tr key={client.id}>
                            <Cell>
                                <Link
                                    href={`/clients/${client.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {client.name}
                                </Link>
                            </Cell>
                            <Cell>{client.email}</Cell>
                            <Cell>{client.phone}</Cell>
                            {columns.cells(client.id)}
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
