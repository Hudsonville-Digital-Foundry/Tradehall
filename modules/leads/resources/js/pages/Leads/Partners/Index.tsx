import { Link } from '@inertiajs/react';
import { Eye, Pencil, Plus } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { ListState } from '@/types';

import { type Partner, type PartnerStats, kindLabel } from '../types';

type Row = Partner & { stats: PartnerStats };

interface Props {
    partners: Row[];
    list: ListState;
    can_manage: boolean;
}

export default function PartnersIndex({ partners, list, can_manage }: Props) {
    const columns: Column<Row>[] = [
        {
            key: 'name',
            header: 'Partner',
            sort: 'name',
            cell: (partner) => (
                <div>
                    <Link
                        href={`/referral-partners/${partner.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {partner.name}
                    </Link>
                    {partner.company && <div className="text-xs text-muted-foreground">{partner.company}</div>}
                </div>
            ),
        },
        { key: 'kind', header: 'Kind', hideOnPhones: true, cell: (partner) => kindLabel(partner.kind) },
        {
            key: 'referred',
            header: 'Referred',
            sort: 'referred',
            sortFirst: 'desc',
            align: 'right',
            cell: (partner) => partner.stats.referred,
        },
        { key: 'open', header: 'Open', align: 'right', hideOnPhones: true, cell: (partner) => partner.stats.open },
        { key: 'won', header: 'Won', align: 'right', cell: (partner) => partner.stats.won },
        {
            key: 'last',
            header: 'Last referral',
            sort: 'last',
            sortFirst: 'desc',
            hideOnPhones: true,
            cell: (partner) =>
                partner.stats.last_referred_at ? (
                    <span className="whitespace-nowrap">{formatDate(partner.stats.last_referred_at)}</span>
                ) : (
                    <span className="text-muted-foreground">Never</span>
                ),
        },
    ];

    return (
        <AppLayout title="Referral partners">
            <PageHeader
                title="Referral partners"
                description="The people who send you work, and how much of it turns into clients."
                actions={can_manage && <ButtonLink href="/referral-partners/create">New partner</ButtonLink>}
            />
            <DataTable
                list={list}
                rows={partners}
                columns={columns}
                rowKey={(partner) => partner.id}
                empty="No referral partners yet. Add the insurance agents and accountants you know."
                rowActions={(partner) => [
                    { label: 'Open', icon: Eye, href: `/referral-partners/${partner.id}` },
                    can_manage && { label: 'Edit', icon: Pencil, href: `/referral-partners/${partner.id}/edit` },
                    can_manage && { label: 'Add a referral', icon: Plus, href: `/leads/create?partner=${partner.id}` },
                ]}
            />
        </AppLayout>
    );
}
