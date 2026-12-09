import { Link } from '@inertiajs/react';

import BrandName, { useBrandName } from '@/components/BrandName';
import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import QuoteBadge from '../QuoteBadge';
import type { Quote } from '../types';

export default function PortalQuotes({ quotes, today }: { quotes: Quote[]; today: string }) {
    const brandName = useBrandName(quotes);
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
                                    className="font-medium whitespace-nowrap text-primary hover:underline"
                                >
                                    {quote.number}
                                </Link>
                                <BrandName name={brandName(quote.client_id)} />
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
