import { Link, router } from '@inertiajs/react';

import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import EmailActivityPanel from '@/components/EmailActivity';
import { Button, ButtonLink, PageHeader, Panel } from '@/components/ui';
import Markdown from '@/components/Markdown';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime } from '@/lib/format';
import type { EmailActivity } from '@/types';

import ContractStatus from '../../../../../contracts/resources/js/pages/Contracts/StatusBadge';
import type { Contract } from '../../../../../contracts/resources/js/pages/Contracts/types';
import PricingTable from './PricingTable';
import StatusBadge from './StatusBadge';
import type { Proposal, ProposalLine } from './types';

interface Props {
    custom_fields: CustomFieldPanel;
    emails: EmailActivity;
    proposal: Proposal;
    lines: ProposalLine[];
    body_html: string;
    contract: Contract | null;
    can_manage: boolean;
    today: string;
}

export default function ProposalShow({
    custom_fields,
    emails,
    proposal,
    lines,
    body_html,
    contract,
    can_manage,
    today,
}: Props) {
    const remove = () => {
        if (confirm(`Delete draft ${proposal.number}?`)) {
            router.delete(`/proposals/${proposal.id}`);
        }
    };

    return (
        <AppLayout title={proposal.title}>
            <PageHeader
                title={proposal.title}
                description={
                    <>
                        {proposal.number} ·{' '}
                        <Link href={`/clients/${proposal.client_id}`} className="text-primary hover:underline">
                            {proposal.client?.name}
                        </Link>{' '}
                        · Valid until {formatDate(proposal.expires_on)}
                    </>
                }
                actions={
                    <>
                        {proposal.invoice_id && (
                            <ButtonLink href={`/invoices/${proposal.invoice_id}`} variant="outline">
                                View invoice
                            </ButtonLink>
                        )}
                        {can_manage && proposal.status === 'draft' && (
                            <>
                                <Button variant="ghost" onClick={remove}>
                                    Delete
                                </Button>
                                <ButtonLink href={`/proposals/${proposal.id}/edit`} variant="outline">
                                    Edit
                                </ButtonLink>
                                <Button onClick={() => router.post(`/proposals/${proposal.id}/send`)}>
                                    Send proposal
                                </Button>
                            </>
                        )}
                        {can_manage && proposal.status === 'sent' && (
                            <Button variant="outline" onClick={() => router.post(`/proposals/${proposal.id}/withdraw`)}>
                                Withdraw
                            </Button>
                        )}
                    </>
                }
            />
            <CustomFieldsPanel panel={custom_fields} className="mb-6" />
            <EmailActivityPanel activity={emails} className="mb-6" />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_20rem]">
                <div className="min-w-0 space-y-6">
                    <Panel>
                        <Markdown html={body_html} />
                    </Panel>
                    {lines.length > 0 && (
                        <Panel title="Pricing" description={`Invoice due ${proposal.due_days} days after acceptance.`}>
                            <PricingTable lines={lines} total={proposal.total} />
                        </Panel>
                    )}
                </div>
                <div className="space-y-6">
                    <Panel title="Status" actions={<StatusBadge proposal={proposal} today={today} />}>
                        <dl className="grid grid-cols-[max-content_1fr] gap-x-3 gap-y-1.5 text-sm">
                            {proposal.sent_at && (
                                <>
                                    <dt className="text-muted-foreground">Sent</dt>
                                    <dd>{formatDateTime(proposal.sent_at)}</dd>
                                    <dt className="text-muted-foreground">Opened</dt>
                                    <dd>{proposal.viewed_at ? formatDateTime(proposal.viewed_at) : 'Not yet'}</dd>
                                </>
                            )}
                            {proposal.status === 'accepted' && (
                                <>
                                    <dt className="text-muted-foreground">Accepted</dt>
                                    <dd>{proposal.answered_at && formatDateTime(proposal.answered_at)}</dd>
                                    <dt className="text-muted-foreground">Signed as</dt>
                                    <dd>{proposal.accepted_name}</dd>
                                    <dt className="text-muted-foreground">IP address</dt>
                                    <dd>{proposal.accepted_ip}</dd>
                                </>
                            )}
                            {proposal.status === 'declined' && (
                                <>
                                    <dt className="text-muted-foreground">Declined</dt>
                                    <dd>{proposal.answered_at && formatDateTime(proposal.answered_at)}</dd>
                                </>
                            )}
                        </dl>
                        {proposal.decline_reason && (
                            <p className="mt-3 text-sm text-foreground">“{proposal.decline_reason}”</p>
                        )}
                        {proposal.status === 'draft' && (
                            <p className="text-sm text-muted-foreground">Not sent yet. You can still edit it.</p>
                        )}
                    </Panel>
                    <Panel title="Contract">
                        {contract ? (
                            <div className="flex items-center justify-between gap-3 text-sm">
                                <Link href={`/contracts/${contract.id}`} className="text-primary hover:underline">
                                    {contract.number} · {contract.title}
                                </Link>
                                <ContractStatus status={contract.status} />
                            </div>
                        ) : (
                            <p className="text-sm text-muted-foreground">No contract to sign.</p>
                        )}
                    </Panel>
                    {proposal.quote_id && (
                        <Panel title="Quote">
                            <Link
                                href={`/quotes/${proposal.quote_id}`}
                                className="text-sm text-primary hover:underline"
                            >
                                View the quote for this pricing
                            </Link>
                        </Panel>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}
