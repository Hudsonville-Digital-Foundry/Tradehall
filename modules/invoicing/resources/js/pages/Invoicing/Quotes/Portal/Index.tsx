import { Link } from '@inertiajs/react';

import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import QuoteBadge from '../QuoteBadge';
import type { Quote } from '../types';

export default function PortalQuotes({ quotes, today }: { quotes: Quote[]; today: string }) {
    return (
        <AppLayout title="Quotes">
            <PageHeader title="Quotes" />
            <Panel>
                <Table
                    headers={['Number', 'Issued', 'Valid until', 'Status', 'Total']}
                    hideOnPhones={[1]}
                    empty="No quotes yet."
                >
                    {quotes.map((quote) => (
                        <tr key={quote.id}>
                            <Cell>
                                <Link
                                    href={`/portal/quotes/${quote.id}`}
                                    className="font-medium whitespace-nowrap text-amber-800 hover:underline"
                                >
                                    {quote.number}
                                </Link>
                            </Cell>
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
