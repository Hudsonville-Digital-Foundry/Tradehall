import { Link } from '@inertiajs/react';
import { CheckCircle2, Eye, RotateCcw, UserCheck } from 'lucide-react';

import type { CustomFieldList } from '@/components/CustomFields';
import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';
import type { ListState } from '@/types';

import { PriorityBadge, StatusBadge } from './Badges';
import { type Ticket, statusLabels } from './types';

type Row = Ticket & { assignee?: { id: number; name: string } };

export default function TicketsIndex({
    tickets,
    list,
    inbound_email,
    custom_fields,
    can_create,
    can_manage,
    user_id,
}: {
    tickets: Row[];
    list: ListState;
    inbound_email: boolean;
    custom_fields: CustomFieldList;
    can_create: boolean;
    can_manage: boolean;
    user_id: number;
}) {
    const columns: Column<Row>[] = [
        {
            key: 'subject',
            header: 'Subject',
            sort: 'subject',
            cell: (ticket) => (
                <div className="min-w-48">
                    <Link
                        href={`/tickets/${ticket.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {ticket.subject}
                    </Link>
                    <div className="mt-0.5 text-xs text-muted-foreground sm:hidden">{ticket.client?.name}</div>
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (ticket) =>
                ticket.client && (
                    <Link href={`/clients/${ticket.client.id}`} className="hover:underline">
                        {ticket.client.name}
                    </Link>
                ),
        },
        {
            key: 'status',
            header: 'Status',
            hideOnPhones: list.filters.status !== '',
            cell: (ticket) => <StatusBadge status={ticket.status} label={statusLabels[ticket.status]} />,
        },
        {
            key: 'priority',
            header: 'Priority',
            sort: 'priority',
            sortFirst: 'desc',
            cell: (ticket) => <PriorityBadge priority={ticket.priority} />,
        },
        {
            key: 'assignee',
            header: 'Assigned to',
            hideOnPhones: true,
            cell: (ticket) => ticket.assignee?.name ?? <span className="text-muted-foreground">Nobody</span>,
        },
        {
            key: 'updated',
            header: 'Updated',
            sort: 'updated',
            sortFirst: 'desc',
            hideOnPhones: true,
            cell: (ticket) => (
                <span className="whitespace-nowrap text-muted-foreground">{formatDateTime(ticket.updated_at)}</span>
            ),
        },
    ];

    const change = (ticket: Row, values: Partial<Pick<Row, 'status' | 'assignee_id'>>) => ({
        status: ticket.status,
        priority: ticket.priority,
        assignee_id: ticket.assignee_id,
        ...values,
    });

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
            <DataTable
                list={list}
                rows={tickets}
                columns={columns}
                rowKey={(ticket) => ticket.id}
                customFields={custom_fields}
                empty="No tickets yet."
                rowActions={(ticket) => [
                    { label: 'Open', icon: Eye, href: `/tickets/${ticket.id}` },
                    can_manage &&
                        ticket.assignee_id !== user_id && {
                            label: 'Assign to me',
                            icon: UserCheck,
                            method: 'patch',
                            href: `/tickets/${ticket.id}`,
                            data: change(ticket, { assignee_id: user_id }),
                        },
                    '-',
                    can_manage &&
                        (ticket.status === 'closed'
                            ? {
                                  label: 'Reopen',
                                  icon: RotateCcw,
                                  method: 'patch',
                                  href: `/tickets/${ticket.id}`,
                                  data: change(ticket, { status: 'open' }),
                              }
                            : {
                                  label: 'Close',
                                  icon: CheckCircle2,
                                  method: 'patch',
                                  href: `/tickets/${ticket.id}`,
                                  data: change(ticket, { status: 'closed' }),
                              }),
                ]}
            />
        </AppLayout>
    );
}
