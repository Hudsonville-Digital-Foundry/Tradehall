import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { type Partner, type PartnerStats, kindLabel } from '../types';

interface Props {
    partners: (Partner & { stats: PartnerStats })[];
    can_manage: boolean;
}

export default function PartnersIndex({ partners, can_manage }: Props) {
    return (
        <AppLayout title="Referral partners">
            <PageHeader
                title="Referral partners"
                description="The people who send you work, and how much of it turns into clients."
                actions={can_manage && <ButtonLink href="/referral-partners/create">New partner</ButtonLink>}
            />
            <Panel>
                <Table
                    headers={['Partner', 'Kind', 'Referred', 'Open', 'Won', 'Last referral']}
                    hideOnPhones={[2, 4, 6]}
                    empty="No referral partners yet. Add the insurance agents and accountants you know."
                >
                    {partners.map((partner) => (
                        <tr key={partner.id}>
                            <Cell>
                                <Link
                                    href={`/referral-partners/${partner.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {partner.name}
                                </Link>
                                {partner.company && (
                                    <div className="text-xs text-muted-foreground">{partner.company}</div>
                                )}
                            </Cell>
                            <Cell>{kindLabel(partner.kind)}</Cell>
                            <Cell className="text-right">{partner.stats.referred}</Cell>
                            <Cell className="text-right">{partner.stats.open}</Cell>
                            <Cell className="text-right">{partner.stats.won}</Cell>
                            <Cell>
                                {partner.stats.last_referred_at ? formatDate(partner.stats.last_referred_at) : 'Never'}
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
