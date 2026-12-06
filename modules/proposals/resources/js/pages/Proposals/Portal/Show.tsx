import { Link, router, useForm, usePage } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import Markdown from '@/components/Markdown';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime, formatMoney } from '@/lib/format';
import type { SharedProps } from '@/types';

import SignatureFields from '../../../../../../contracts/resources/js/pages/Contracts/SignatureFields';
import type { Contract } from '../../../../../../contracts/resources/js/pages/Contracts/types';
import PricingTable from '../PricingTable';
import StatusBadge from '../StatusBadge';
import type { Proposal, ProposalLine } from '../types';

interface Props {
    custom_fields: CustomFieldPanel;
    proposal: Proposal;
    lines: ProposalLine[];
    body_html: string;
    contract: Contract | null;
    contract_html: string | null;
    can_answer: boolean;
    signer: string;
    today: string;
}

export default function PortalProposal(props: Props) {
    const { proposal, lines, body_html, contract, contract_html, can_answer, signer, today } = props;
    const { brand } = usePage<SharedProps>().props;
    const form = useForm({ name: signer, agree: false });
    const [declining, setDeclining] = useState(false);
    const [reason, setReason] = useState('');
    const signsContract = contract !== null && contract.status === 'sent';

    function accept(event: FormEvent) {
        event.preventDefault();
        form.post(`/portal/proposals/${proposal.id}/accept`);
    }

    return (
        <AppLayout title={proposal.title}>
            <PageHeader
                title={proposal.title}
                description={`${proposal.number} from ${brand.name} · Valid until ${formatDate(proposal.expires_on)}`}
                actions={<StatusBadge proposal={proposal} today={today} />}
            />
            <PortalCustomFields panel={props.custom_fields} className="mb-6" />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_22rem]">
                <div className="min-w-0 space-y-6">
                    <Panel>
                        <Markdown html={body_html} />
                    </Panel>
                    {lines.length > 0 && (
                        <Panel
                            title="Pricing"
                            description={`Invoiced on acceptance, due ${proposal.due_days} days later.`}
                        >
                            <PricingTable lines={lines} total={proposal.total} />
                        </Panel>
                    )}
                    {contract && contract_html && (
                        <Panel
                            title={`Agreement: ${contract.title}`}
                            description={
                                contract.status === 'signed'
                                    ? `Signed by ${contract.signer_name}`
                                    : 'You sign this when you accept the proposal.'
                            }
                            actions={
                                <a
                                    href={`/contracts/${contract.id}/print`}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="text-sm text-primary hover:underline"
                                >
                                    Print
                                </a>
                            }
                        >
                            <div className="lg:max-h-96 lg:overflow-y-auto lg:pr-2">
                                <Markdown html={contract_html} />
                            </div>
                        </Panel>
                    )}
                </div>

                <div className="space-y-6 lg:sticky lg:top-6 lg:self-start">
                    {can_answer ? (
                        <Panel title={signsContract ? 'Accept and sign' : 'Accept this proposal'}>
                            {lines.length > 0 && (
                                <p className="mb-4 flex justify-between text-base font-semibold text-foreground">
                                    <span>Total</span>
                                    <span>{formatMoney(proposal.total)}</span>
                                </p>
                            )}
                            {declining ? (
                                <div className="space-y-4">
                                    <Field label="Anything we should change? (optional)">
                                        <textarea
                                            rows={4}
                                            value={reason}
                                            onChange={(e) => setReason(e.target.value)}
                                            className={inputClass}
                                        />
                                    </Field>
                                    <div className="flex justify-end gap-2">
                                        <Button variant="ghost" onClick={() => setDeclining(false)}>
                                            Back
                                        </Button>
                                        <Button
                                            variant="destructive"
                                            onClick={() =>
                                                router.post(`/portal/proposals/${proposal.id}/decline`, { reason })
                                            }
                                        >
                                            Decline proposal
                                        </Button>
                                    </div>
                                </div>
                            ) : (
                                <form onSubmit={accept} className="space-y-4">
                                    <SignatureFields
                                        name={form.data.name}
                                        agree={form.data.agree}
                                        errors={form.errors}
                                        business={brand.name}
                                        onName={(name) => form.setData('name', name)}
                                        onAgree={(agree) => form.setData('agree', agree)}
                                    />
                                    {signsContract && (
                                        <p className="text-xs text-muted-foreground">
                                            This also signs {contract.number}, {contract.title}.
                                        </p>
                                    )}
                                    <div className="flex flex-wrap justify-end gap-2">
                                        <Button variant="ghost" onClick={() => setDeclining(true)}>
                                            Decline
                                        </Button>
                                        <Button type="submit" disabled={form.processing}>
                                            {signsContract ? 'Accept and sign' : 'Accept proposal'}
                                        </Button>
                                    </div>
                                </form>
                            )}
                        </Panel>
                    ) : (
                        <Panel title="Status">
                            <div className="space-y-2 text-sm text-muted-foreground">
                                {proposal.status === 'accepted' && (
                                    <p>
                                        Accepted by {proposal.accepted_name}
                                        {proposal.answered_at && ` on ${formatDateTime(proposal.answered_at)}`}.
                                    </p>
                                )}
                                {proposal.status === 'declined' && <p>You declined this proposal.</p>}
                                {proposal.status === 'sent' && (
                                    <p>This proposal has expired. Contact us if you'd like an updated one.</p>
                                )}
                                {proposal.invoice_id && (
                                    <Link
                                        href={`/portal/invoices/${proposal.invoice_id}`}
                                        className="text-primary hover:underline"
                                    >
                                        View the invoice
                                    </Link>
                                )}
                            </div>
                        </Panel>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}
