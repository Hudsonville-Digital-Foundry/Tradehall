import { Link } from '@inertiajs/react';
import { Ban, Eye, Printer } from 'lucide-react';

import type { CustomFieldList } from '@/components/CustomFields';
import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';
import type { ListState } from '@/types';

import QuoteBadge from './QuoteBadge';
import type { Quote } from './types';

export default function QuotesIndex({
    quotes,
    list,
    can_create,
    today,
    custom_fields,
}: {
    quotes: Quote[];
    list: ListState;
    can_create: boolean;
    today: string;
    custom_fields: CustomFieldList;
}) {
    const columns: Column<Quote>[] = [
        {
            key: 'number',
            header: 'Number',
            sort: 'number',
            sortFirst: 'desc',
            cell: (quote) => (
                <div>
                    <Link
                        href={`/quotes/${quote.id}`}
                        className="font-medium whitespace-nowrap text-foreground hover:text-primary hover:underline"
                    >
                        {quote.number}
                    </Link>
                    <div className="mt-0.5 text-xs text-muted-foreground sm:hidden">{quote.client?.name}</div>
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (quote) =>
                quote.client && (
                    <Link href={`/clients/${quote.client.id}`} className="hover:underline">
                        {quote.client.name}
                    </Link>
                ),
        },
        {
            key: 'issued',
            header: 'Issued',
            sort: 'issued',
            sortFirst: 'desc',
            hideOnPhones: true,
            cell: (quote) => <span className="whitespace-nowrap">{formatDate(quote.issued_on)}</span>,
        },
        {
            key: 'expires',
            header: 'Valid until',
            sort: 'expires',
            hideOnPhones: true,
            cell: (quote) => <span className="whitespace-nowrap">{formatDate(quote.expires_on)}</span>,
        },
        { key: 'status', header: 'Status', cell: (quote) => <QuoteBadge quote={quote} today={today} /> },
        {
            key: 'total',
            header: 'Total',
            sort: 'total',
            sortFirst: 'desc',
            align: 'right',
            cell: (quote) => formatMoney(quote.total),
        },
    ];

    return (
        <AppLayout title="Quotes">
            <PageHeader
                title="Quotes"
                actions={can_create && <ButtonLink href="/quotes/create">New quote</ButtonLink>}
            />
            <DataTable
                list={list}
                rows={quotes}
                columns={columns}
                rowKey={(quote) => quote.id}
                customFields={custom_fields}
                empty="No quotes yet."
                rowActions={(quote) => [
                    { label: 'Open', icon: Eye, href: `/quotes/${quote.id}` },
                    { label: 'Print or save as PDF', icon: Printer, href: `/quotes/${quote.id}/print`, newTab: true },
                    '-',
                    can_create &&
                        quote.status === 'sent' && {
                            label: 'Withdraw',
                            icon: Ban,
                            destructive: true,
                            method: 'post',
                            href: `/quotes/${quote.id}/withdraw`,
                            confirm: {
                                title: `Withdraw quote ${quote.number}?`,
                                description: 'The client can no longer accept it. It stays in the list as withdrawn.',
                            },
                        },
                ]}
            />
        </AppLayout>
    );
}
