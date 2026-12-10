import { Link } from '@inertiajs/react';
import { Building2, Eye, FileText, Trash2, UserRound } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { ListState } from '@/types';

import { type AssessmentRow, FindingCounts, ProgressBar, StatusBadge } from './shared';

interface Props {
    assessments: AssessmentRow[];
    list: ListState;
    can_manage: boolean;
}

export default function AssessmentsIndex({ assessments, list, can_manage }: Props) {
    const columns: Column<AssessmentRow>[] = [
        {
            key: 'company',
            header: 'Business',
            sort: 'company',
            cell: (assessment) => (
                <div>
                    <Link
                        href={`/checkups/${assessment.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {assessment.company}
                    </Link>
                    <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                        {assessment.name} <StatusBadge status={assessment.status} />
                    </div>
                </div>
            ),
        },
        {
            key: 'performed',
            header: 'Date',
            sort: 'performed',
            sortFirst: 'desc',
            cell: (assessment) => (
                <div>
                    <div className="whitespace-nowrap">{formatDate(assessment.performed_on)}</div>
                    {assessment.by && <div className="text-xs text-muted-foreground">{assessment.by}</div>}
                </div>
            ),
        },
        {
            key: 'progress',
            header: 'Progress',
            hideOnPhones: true,
            cell: (assessment) => <ProgressBar answered={assessment.answered} total={assessment.total} />,
        },
        {
            key: 'findings',
            header: 'Findings',
            hideOnPhones: true,
            cell: (assessment) => <FindingCounts counts={assessment.counts} />,
        },
    ];

    return (
        <AppLayout title="Checkups">
            <PageHeader
                title="Checkups"
                description="Tech Checkups at leads' and clients' businesses, with what each one found."
                actions={
                    can_manage && (
                        <>
                            <ButtonLink variant="outline" href="/settings/checkups">
                                Checklists
                            </ButtonLink>
                            <ButtonLink href="/checkups/create">Start a checkup</ButtonLink>
                        </>
                    )
                }
            />
            <DataTable
                list={list}
                rows={assessments}
                columns={columns}
                rowKey={(assessment) => assessment.id}
                empty="No checkups yet. Start one when you're on site, or before, to walk through the questions."
                rowActions={(assessment) => [
                    { label: 'Open', icon: Eye, href: `/checkups/${assessment.id}` },
                    assessment.status === 'completed' && {
                        label: 'View the report',
                        icon: FileText,
                        href: `/checkups/${assessment.id}/report`,
                        newTab: true,
                    },
                    assessment.client_id
                        ? { label: 'Go to client', icon: Building2, href: `/clients/${assessment.client_id}` }
                        : assessment.lead_id && {
                              label: 'Go to lead',
                              icon: UserRound,
                              href: `/leads/${assessment.lead_id}`,
                          },
                    '-',
                    can_manage && {
                        label: 'Delete',
                        icon: Trash2,
                        method: 'delete',
                        href: `/checkups/${assessment.id}`,
                        destructive: true,
                        confirm: {
                            title: `Delete the checkup at ${assessment.company}?`,
                            description: 'Its answers, photos, and findings are deleted too. This cannot be undone.',
                        },
                    },
                ]}
            />
        </AppLayout>
    );
}
