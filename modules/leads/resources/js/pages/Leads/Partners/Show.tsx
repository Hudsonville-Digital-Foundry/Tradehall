import { Link, router } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import { Button, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import StageBadge from '../StageBadge';
import { type Lead, type Partner, type PartnerStats, kindLabel } from '../types';

interface Props {
    partner: Partner;
    /** The partner's notes, rendered from Markdown. */
    notes_html: string;
    stats: PartnerStats;
    leads: Lead[];
    can_manage: boolean;
}

export default function PartnerShow({ partner, notes_html, stats, leads, can_manage }: Props) {
    const remove = () => {
        if (confirm(`Delete ${partner.name}? Their leads stay, without the referral.`)) {
            router.delete(`/referral-partners/${partner.id}`);
        }
    };

    return (
        <AppLayout title={partner.name}>
            <PageHeader
                title={partner.name}
                description={[partner.company, kindLabel(partner.kind)].filter(Boolean).join(' · ')}
                actions={
                    can_manage && (
                        <>
                            <Button variant="ghost" onClick={remove}>
                                Delete
                            </Button>
                            <ButtonLink href={`/referral-partners/${partner.id}/edit`} variant="outline">
                                Edit
                            </ButtonLink>
                            <ButtonLink href={`/leads/create?partner=${partner.id}`}>New referral</ButtonLink>
                        </>
                    )
                }
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_20rem]">
                <Panel title="Referrals">
                    <Table headers={['Lead', 'Stage', 'Referred']} empty="No referrals yet.">
                        {leads.map((lead) => (
                            <tr key={lead.id}>
                                <Cell>
                                    <Link
                                        href={`/leads/${lead.id}`}
                                        className="font-medium text-primary hover:underline"
                                    >
                                        {lead.company}
                                    </Link>
                                </Cell>
                                <Cell>
                                    <StageBadge stage={lead.stage} />
                                </Cell>
                                <Cell>{formatDate(lead.created_at)}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <div className="space-y-6">
                    <Panel title="Results">
                        <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1.5 text-sm">
                            <dt className="text-muted-foreground">Referred</dt>
                            <dd>{stats.referred}</dd>
                            <dt className="text-muted-foreground">Open</dt>
                            <dd>{stats.open}</dd>
                            <dt className="text-muted-foreground">Became clients</dt>
                            <dd>{stats.won}</dd>
                        </dl>
                    </Panel>
                    <Panel title="Contact">
                        <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1.5 text-sm">
                            <dt className="text-muted-foreground">Email</dt>
                            <dd>
                                {partner.email ? (
                                    <a href={`mailto:${partner.email}`} className="text-primary hover:underline">
                                        {partner.email}
                                    </a>
                                ) : (
                                    'Not set'
                                )}
                            </dd>
                            <dt className="text-muted-foreground">Phone</dt>
                            <dd>
                                {partner.phone ? (
                                    <a href={`tel:${partner.phone}`} className="text-primary hover:underline">
                                        {partner.phone}
                                    </a>
                                ) : (
                                    'Not set'
                                )}
                            </dd>
                        </dl>
                        {notes_html && <Markdown html={notes_html} className="mt-3" />}
                    </Panel>
                </div>
            </div>
        </AppLayout>
    );
}
