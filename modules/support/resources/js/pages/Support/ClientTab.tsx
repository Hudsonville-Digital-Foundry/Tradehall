import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDateTime } from '@/lib/format';
import type { Client } from '@/types';

import { PriorityBadge, StatusBadge } from './Badges';
import { type Ticket, statusLabels } from './types';

export default function ClientTickets({
    client,
    tickets,
    can_create,
}: {
    client: Client;
    tickets: Ticket[];
    can_create: boolean;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Tickets"
                actions={
                    can_create && (
                        <ButtonLink href={`/tickets/create?client=${client.id}`} variant="outline">
                            New ticket
                        </ButtonLink>
                    )
                }
            >
                <Table headers={['Subject', 'Status', 'Priority', 'Opened']} hideOnPhones={[4]} empty="No tickets yet.">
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
                            <Cell>
                                <StatusBadge status={ticket.status} label={statusLabels[ticket.status]} />
                            </Cell>
                            <Cell>
                                <PriorityBadge priority={ticket.priority} />
                            </Cell>
                            <Cell className="text-muted-foreground">{formatDateTime(ticket.created_at)}</Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
