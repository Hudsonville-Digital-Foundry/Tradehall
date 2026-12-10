import { Link } from '@inertiajs/react';
import { ArrowRight, Eye, Pencil, Trash2, XCircle } from 'lucide-react';

import type { CustomFieldList } from '@/components/CustomFields';
import { type Column, DataTable } from '@/components/DataTable';
import { Badge, ButtonLink, PageHeader } from '@/components/ui';
import type { MenuItem } from '@/components/ui/menu';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { ListState } from '@/types';

import StageBadge from './StageBadge';
import { type Lead, isDue, openStages, sourceLabel } from './types';

interface Props {
    leads: Lead[];
    list: ListState;
    custom_fields: CustomFieldList;
    can_manage: boolean;
    today: string;
}

export default function LeadsIndex({ leads, list, custom_fields, can_manage, today }: Props) {
    const columns: Column<Lead>[] = [
        {
            key: 'company',
            header: 'Lead',
            sort: 'company',
            cell: (lead) => (
                <div>
                    <Link
                        href={`/leads/${lead.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {lead.company}
                    </Link>
                    {lead.contact_name && <div className="text-xs text-muted-foreground">{lead.contact_name}</div>}
                </div>
            ),
        },
        {
            key: 'stage',
            header: 'Stage',
            sort: 'stage_changed',
            sortFirst: 'desc',
            cell: (lead) => <StageBadge stage={lead.stage} />,
        },
        {
            key: 'source',
            header: 'Source',
            hideOnPhones: true,
            cell: (lead) =>
                lead.partner ? (
                    <Link href={`/referral-partners/${lead.partner.id}`} className="hover:underline">
                        {lead.partner.name}
                    </Link>
                ) : (
                    sourceLabel(lead.source)
                ),
        },
        {
            key: 'follow_up',
            header: 'Follow up',
            sort: 'follow_up',
            cell: (lead) =>
                lead.follow_up_on ? (
                    isDue(lead, today) ? (
                        <Badge tone="warn">{formatDate(lead.follow_up_on)}</Badge>
                    ) : (
                        <span className="whitespace-nowrap">{formatDate(lead.follow_up_on)}</span>
                    )
                ) : (
                    <span className="text-muted-foreground">None</span>
                ),
        },
        {
            key: 'created',
            header: 'Added',
            sort: 'created',
            sortFirst: 'desc',
            hideOnPhones: true,
            cell: (lead) => (
                <span className="whitespace-nowrap text-muted-foreground">{formatDate(lead.created_at)}</span>
            ),
        },
    ];

    function actions(lead: Lead): MenuItem[] {
        const open = lead.stage !== 'won' && lead.stage !== 'lost';
        const moves: MenuItem[] = can_manage
            ? openStages
                  .filter((stage) => stage.value !== lead.stage)
                  .map((stage) => ({
                      label: `Move to ${stage.label.toLowerCase()}`,
                      icon: ArrowRight,
                      method: 'post' as const,
                      href: `/leads/${lead.id}/stage`,
                      data: { stage: stage.value },
                  }))
            : [];

        return [
            { label: 'Open', icon: Eye, href: `/leads/${lead.id}` },
            can_manage && { label: 'Edit', icon: Pencil, href: `/leads/${lead.id}/edit` },
            '-',
            ...moves,
            can_manage &&
                open && {
                    label: 'Mark lost',
                    icon: XCircle,
                    method: 'post',
                    href: `/leads/${lead.id}/stage`,
                    data: { stage: 'lost' },
                    confirm: {
                        title: `Mark ${lead.company} lost?`,
                        description: 'You can move it back to an open stage later.',
                    },
                },
            '-',
            can_manage && {
                label: 'Delete',
                icon: Trash2,
                destructive: true,
                method: 'delete',
                href: `/leads/${lead.id}`,
                confirm: {
                    title: `Delete ${lead.company}?`,
                    description: 'This removes the lead and its notes for good.',
                },
            },
        ];
    }

    return (
        <AppLayout title="Leads">
            <PageHeader
                title="Leads"
                description="Businesses that might become clients, from first contact to signed plan."
                actions={can_manage && <ButtonLink href="/leads/create">New lead</ButtonLink>}
            />
            <DataTable
                list={list}
                rows={leads}
                columns={columns}
                rowKey={(lead) => lead.id}
                customFields={custom_fields}
                empty="No open leads. Add one when a referral comes in."
                rowActions={actions}
            />
        </AppLayout>
    );
}
