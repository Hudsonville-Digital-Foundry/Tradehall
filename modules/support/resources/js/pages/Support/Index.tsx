import { Link } from '@inertiajs/react';

import { CustomFieldFilters, type CustomFieldList, listColumns } from '@/components/CustomFields';
import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import { PriorityBadge } from './Badges';
import { type Status, type Ticket, statusLabels } from './types';

export default function TicketsIndex({
    tickets,
    status,
    inbound_email,
    custom_fields,
    can_create,
}: {
    can_create: boolean;
    tickets: Ticket[];
    status: Status;
    inbound_email: boolean;
    custom_fields: CustomFieldList;
}) {
    const columns = listColumns(custom_fields);
    return (
        <AppLayout title="Tickets">
            <PageHeader
                title="Tickets"
                actions={
                    <>
                        {inbound_email && (
                            <ButtonLink href="/support/inbound-email" variant="outline">
                                Email log
                            </ButtonLink>
                        )}
                        {can_create && <ButtonLink href="/tickets/create">New ticket</ButtonLink>}
                    </>
                }
            />
            <nav className="mb-4 flex gap-2">
                {(Object.keys(statusLabels) as Status[]).map((key) => (
                    <Link
                        key={key}
                        href={`/tickets?status=${key}`}
                        className={`rounded-full px-3 py-1 text-sm ${key === status ? 'bg-foreground text-background' : 'bg-card text-muted-foreground ring-1 ring-border hover:bg-accent'}`}
                    >
                        {statusLabels[key]}
                    </Link>
                ))}
            </nav>
            <CustomFieldFilters list={custom_fields} />
            <Panel>
                <Table
                    headers={['Subject', 'Client', 'Priority', 'Updated', ...columns.headers]}
                    hideOnPhones={[4]}
                    empty="No tickets here."
                >
                    {tickets.map((ticket) => (
                        <tr key={ticket.id}>
                            <Cell>
                                <Link
                                    href={`/tickets/${ticket.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {ticket.subject}
                                </Link>
                            </Cell>
                            <Cell>{ticket.client?.name}</Cell>
                            <Cell>
                                <PriorityBadge priority={ticket.priority} />
                            </Cell>
                            <Cell className="text-muted-foreground">{formatDateTime(ticket.updated_at)}</Cell>
                            {columns.cells(ticket.id)}
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
