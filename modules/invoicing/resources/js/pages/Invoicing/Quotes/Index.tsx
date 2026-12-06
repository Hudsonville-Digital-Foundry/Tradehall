import { Link } from '@inertiajs/react';

import { CustomFieldFilters, type CustomFieldList, listColumns } from '@/components/CustomFields';
import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import QuoteBadge from './QuoteBadge';
import type { Quote } from './types';

export default function QuotesIndex({
    quotes,
    can_create,
    today,
    custom_fields,
}: {
    quotes: Quote[];
    can_create: boolean;
    today: string;
    custom_fields: CustomFieldList;
}) {
    const columns = listColumns(custom_fields);
    return (
        <AppLayout title="Quotes">
            <PageHeader
                title="Quotes"
                actions={can_create && <ButtonLink href="/quotes/create">New quote</ButtonLink>}
            />
            <CustomFieldFilters list={custom_fields} />
            <Panel>
                <Table
                    headers={['Number', 'Client', 'Issued', 'Valid until', 'Status', 'Total', ...columns.headers]}
                    hideOnPhones={[2, 3]}
                    empty="No quotes yet."
                >
                    {quotes.map((quote) => (
                        <tr key={quote.id}>
                            <Cell>
                                <Link
                                    href={`/quotes/${quote.id}`}
                                    className="font-medium whitespace-nowrap text-primary hover:underline"
                                >
                                    {quote.number}
                                </Link>
                            </Cell>
                            <Cell>{quote.client?.name}</Cell>
                            <Cell>{formatDate(quote.issued_on)}</Cell>
                            <Cell>{formatDate(quote.expires_on)}</Cell>
                            <Cell>
                                <QuoteBadge quote={quote} today={today} />
                            </Cell>
                            <Cell className="text-right">{formatMoney(quote.total)}</Cell>
                            {columns.cells(quote.id)}
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
