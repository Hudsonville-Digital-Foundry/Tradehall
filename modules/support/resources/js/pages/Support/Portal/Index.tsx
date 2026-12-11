import { Link } from '@inertiajs/react';

import { useLiveHighlight } from '@/lib/live-highlight';
import BrandName, { useBrandName } from '@/components/BrandName';
import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import { StatusBadge } from '../Badges';
import type { Status, Ticket } from '../types';

const portalLabels: Record<Status, string> = {
    open: 'Waiting on us',
    waiting: 'Waiting on you',
    closed: 'Closed',
};

export default function PortalTickets({ tickets }: { tickets: Ticket[] }) {
    const highlight = useLiveHighlight(tickets, (ticket) => ticket.id);
    const brandName = useBrandName(tickets);
    return (
        <AppLayout title="Support">
            <PageHeader title="Support" actions={<ButtonLink href="/portal/tickets/create">New request</ButtonLink>} />
            <Panel>
                <Table headers={['Subject', 'Status', 'Opened']} empty="No requests yet.">
                    {tickets.map((ticket) => (
                        <tr key={ticket.id} className={highlight(ticket)}>
                            <Cell>
                                <Link
                                    href={`/portal/tickets/${ticket.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {ticket.subject}
                                </Link>
                                <BrandName name={brandName(ticket.client_id)} />
                            </Cell>
                            <Cell>
                                <StatusBadge status={ticket.status} label={portalLabels[ticket.status]} />
                            </Cell>
                            <Cell className="text-muted-foreground">{formatDateTime(ticket.created_at)}</Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
