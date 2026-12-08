import { Link } from '@inertiajs/react';
import { CornerDownRight } from 'lucide-react';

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
    const rows = nested(clients);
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
                    {rows.map(({ client, nestedUnder }) => (
                        <tr key={client.id}>
                            <Cell>
                                <span className={nestedUnder ? 'flex items-center gap-1.5 pl-4' : undefined}>
                                    {nestedUnder && (
                                        <CornerDownRight
                                            className="size-3.5 shrink-0 text-muted-foreground"
                                            aria-label={`Sub-brand of ${nestedUnder}`}
                                        />
                                    )}
                                    <Link
                                        href={`/clients/${client.id}`}
                                        className="font-medium text-primary hover:underline"
                                    >
                                        {client.name}
                                    </Link>
                                </span>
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

/** Puts each sub-brand right under its parent, keeping the list's order otherwise. */
function nested(clients: Client[]): { client: Client; nestedUnder?: string }[] {
    const listed = new Map(clients.map((client) => [client.id, client]));
    const rows: { client: Client; nestedUnder?: string }[] = [];
    for (const client of clients) {
        if (client.parent_id && listed.has(client.parent_id)) continue;
        rows.push({ client });
        for (const child of clients) {
            if (child.parent_id === client.id) rows.push({ client: child, nestedUnder: client.name });
        }
    }

    return rows;
}
