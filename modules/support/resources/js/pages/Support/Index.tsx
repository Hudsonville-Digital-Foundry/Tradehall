import { Link } from '@inertiajs/react';

import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import { PriorityBadge } from './Badges';
import { type Status, type Ticket, statusLabels } from './types';

export default function TicketsIndex({ tickets, status }: { tickets: Ticket[]; status: Status }) {
    return (
        <AppLayout title="Tickets">
            <PageHeader title="Tickets" />
            <nav className="mb-4 flex gap-2">
                {(Object.keys(statusLabels) as Status[]).map((key) => (
                    <Link
                        key={key}
                        href={`/tickets?status=${key}`}
                        className={`rounded-full px-3 py-1 text-sm ${key === status ? 'bg-stone-800 text-white' : 'bg-white text-stone-600 ring-1 ring-stone-200 hover:bg-stone-100'}`}
                    >
                        {statusLabels[key]}
                    </Link>
                ))}
            </nav>
            <Panel>
                <Table
                    headers={['Subject', 'Client', 'Priority', 'Updated']}
                    hideOnPhones={[4]}
                    empty="No tickets here."
                >
                    {tickets.map((ticket) => (
                        <tr key={ticket.id}>
                            <Cell>
                                <Link
                                    href={`/tickets/${ticket.id}`}
                                    className="font-medium text-amber-800 hover:underline"
                                >
                                    {ticket.subject}
                                </Link>
                            </Cell>
                            <Cell>{ticket.client?.name}</Cell>
                            <Cell>
                                <PriorityBadge priority={ticket.priority} />
                            </Cell>
                            <Cell className="text-stone-500">{formatDateTime(ticket.updated_at)}</Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
