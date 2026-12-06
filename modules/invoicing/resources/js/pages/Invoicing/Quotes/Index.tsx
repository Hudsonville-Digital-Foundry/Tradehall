import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import QuoteBadge from './QuoteBadge';
import type { Quote } from './types';

export default function QuotesIndex({
    quotes,
    can_create,
    today,
}: {
    quotes: Quote[];
    can_create: boolean;
    today: string;
}) {
    return (
        <AppLayout title="Quotes">
            <PageHeader
                title="Quotes"
                actions={can_create && <ButtonLink href="/quotes/create">New quote</ButtonLink>}
            />
            <Panel>
                <Table
                    headers={['Number', 'Client', 'Issued', 'Valid until', 'Status', 'Total']}
                    hideOnPhones={[2, 3]}
                    empty="No quotes yet."
                >
                    {quotes.map((quote) => (
                        <tr key={quote.id}>
                            <Cell>
                                <Link
                                    href={`/quotes/${quote.id}`}
                                    className="font-medium whitespace-nowrap text-amber-800 hover:underline"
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
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
