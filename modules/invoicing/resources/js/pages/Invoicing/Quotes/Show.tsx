import { Link, router } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import EmailActivityPanel from '@/components/EmailActivity';
import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { Client, EmailActivity } from '@/types';

import LinesTable from '../LinesTable';
import type { InvoiceLine } from '../types';
import QuoteBadge from './QuoteBadge';
import type { Quote } from './types';

interface Props {
    custom_fields: CustomFieldPanel;
    emails: EmailActivity;
    quote: Quote;
    /** The quote's notes, rendered from Markdown. */
    notes_html: string;
    client: Client;
    lines: InvoiceLine[];
    can_manage: boolean;
    today: string;
}

const linkClass =
    'rounded-md border border-input bg-card px-3 py-2 text-sm font-medium text-foreground hover:bg-accent';

export default function QuotesShow({
    custom_fields,
    emails,
    quote,
    notes_html,
    client,
    lines,
    can_manage,
    today,
}: Props) {
    return (
        <AppLayout title={quote.number}>
            <PageHeader
                title={quote.number}
                description={
                    <>
                        <Link href={`/clients/${client.id}/invoices`} className="text-primary hover:underline">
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
                            <Button variant="outline" onClick={() => router.post(`/quotes/${quote.id}/withdraw`)}>
                                Withdraw
                            </Button>
                        )}
                    </>
                }
            />
            <CustomFieldsPanel panel={custom_fields} className="mb-6" />
            <EmailActivityPanel activity={emails} className="mb-6" />
            <Panel title="Line items" actions={<QuoteBadge quote={quote} today={today} />}>
                <LinesTable invoice={quote} lines={lines} />
                {notes_html && <Markdown html={notes_html} className="mt-4 text-muted-foreground" />}
                {quote.answer_url && (
                    <p className="mt-4 text-sm text-muted-foreground">
                        This quote prices a proposal, so the client accepts or declines it there.
                    </p>
                )}
                <p className="mt-4 text-sm text-muted-foreground">
                    {quote.status === 'sent'
                        ? `Once accepted, the invoice is due ${quote.due_days} days after it's issued.`
                        : quote.answered_at && `Answered ${formatDate(quote.answered_at)}.`}
                </p>
            </Panel>
        </AppLayout>
    );
}
