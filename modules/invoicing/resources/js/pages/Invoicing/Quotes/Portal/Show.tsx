import { Link, router } from '@inertiajs/react';

import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import LinesTable from '../../LinesTable';
import type { InvoiceLine } from '../../types';
import QuoteBadge from '../QuoteBadge';
import type { Quote } from '../types';

interface Props {
    custom_fields: CustomFieldPanel;
    quote: Quote;
    lines: InvoiceLine[];
    can_answer: boolean;
    today: string;
}

const linkClass =
    'rounded-md border border-input bg-card px-3 py-2 text-sm font-medium text-foreground hover:bg-accent';

export default function PortalQuote({ custom_fields, quote, lines, can_answer, today }: Props) {
    return (
        <AppLayout title={quote.number}>
            <PageHeader
                title={quote.number}
                description={`Issued ${formatDate(quote.issued_on)} · Valid until ${formatDate(quote.expires_on)}`}
                actions={
                    <>
                        {can_answer && (
                            <>
                                <Button
                                    variant="outline"
                                    onClick={() => router.post(`/portal/quotes/${quote.id}/decline`)}
                                >
                                    Decline
                                </Button>
                                <Button onClick={() => router.post(`/portal/quotes/${quote.id}/accept`)}>
                                    Accept quote
                                </Button>
                            </>
                        )}
                        {quote.answer_url && quote.status === 'sent' && (
                            <Link href={quote.answer_url} className={linkClass}>
                                Answer in the proposal
                            </Link>
                        )}
                        {quote.invoice_id && (
                            <Link href={`/portal/invoices/${quote.invoice_id}`} className={linkClass}>
                                View invoice
                            </Link>
                        )}
                        <a href={`/quotes/${quote.id}/print`} target="_blank" rel="noreferrer" className={linkClass}>
                            Print or download
                        </a>
                    </>
                }
            />
            <PortalCustomFields panel={custom_fields} className="mb-6" />
            <Panel title="Line items" actions={<QuoteBadge quote={quote} today={today} />}>
                <LinesTable invoice={quote} lines={lines} />
                {quote.notes && <p className="mt-4 text-sm whitespace-pre-line text-muted-foreground">{quote.notes}</p>}
                {can_answer && (
                    <p className="mt-4 text-sm text-muted-foreground">
                        Accepting issues an invoice for this total, due {quote.due_days} days later.
                    </p>
                )}
            </Panel>
        </AppLayout>
    );
}
