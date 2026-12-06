import { Link, router } from '@inertiajs/react';

import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { Client } from '@/types';

import LinesTable from '../LinesTable';
import type { InvoiceLine } from '../types';
import QuoteBadge from './QuoteBadge';
import type { Quote } from './types';

interface Props {
    quote: Quote;
    client: Client;
    lines: InvoiceLine[];
    can_manage: boolean;
    today: string;
}

const linkClass =
    'rounded-md border border-stone-300 bg-white px-3 py-2 text-sm font-medium text-stone-700 hover:bg-stone-50';

export default function QuotesShow({ quote, client, lines, can_manage, today }: Props) {
    return (
        <AppLayout title={quote.number}>
            <PageHeader
                title={quote.number}
                description={
                    <>
                        <Link href={`/clients/${client.id}/invoices`} className="text-amber-800 hover:underline">
                            {client.name}
                        </Link>{' '}
                        · Issued {formatDate(quote.issued_on)} · Valid until {formatDate(quote.expires_on)}
                    </>
                }
                actions={
                    <>
                        <a href={`/quotes/${quote.id}/print`} target="_blank" rel="noreferrer" className={linkClass}>
                            Print
                        </a>
                        {quote.invoice_id && (
                            <Link href={`/invoices/${quote.invoice_id}`} className={linkClass}>
                                View invoice
                            </Link>
                        )}
                        {can_manage && quote.status === 'sent' && (
                            <Button variant="secondary" onClick={() => router.post(`/quotes/${quote.id}/withdraw`)}>
                                Withdraw
                            </Button>
                        )}
                    </>
                }
            />
            <Panel title="Line items" actions={<QuoteBadge quote={quote} today={today} />}>
                <LinesTable invoice={quote} lines={lines} />
                {quote.notes && <p className="mt-4 text-sm whitespace-pre-line text-stone-600">{quote.notes}</p>}
                <p className="mt-4 text-sm text-stone-600">
                    {quote.status === 'sent'
                        ? `Once accepted, the invoice is due ${quote.due_days} days after it's issued.`
                        : quote.answered_at && `Answered ${formatDate(quote.answered_at)}.`}
                </p>
            </Panel>
        </AppLayout>
    );
}
