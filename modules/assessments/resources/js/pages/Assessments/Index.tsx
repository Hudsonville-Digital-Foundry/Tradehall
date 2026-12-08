import { Link, router } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { type AssessmentRow, FindingCounts, ProgressBar, StatusBadge } from './shared';

interface Props {
    assessments: AssessmentRow[];
    status: string;
    can_manage: boolean;
}

const tabs = [
    { value: 'all', label: 'All' },
    { value: 'in_progress', label: 'Underway' },
    { value: 'completed', label: 'Finished' },
];

export default function AssessmentsIndex({ assessments, status, can_manage }: Props) {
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
            <div className="mb-4 flex flex-wrap gap-2" role="tablist" aria-label="Status">
                {tabs.map((tab) => (
                    <button
                        key={tab.value}
                        type="button"
                        role="tab"
                        aria-selected={status === tab.value}
                        onClick={() => router.get('/checkups', { status: tab.value }, { preserveState: true })}
                        className={`rounded-full border px-3 py-1 text-sm ${
                            status === tab.value
                                ? 'border-primary bg-primary text-primary-foreground'
                                : 'border-border bg-card text-foreground hover:bg-accent'
                        }`}
                    >
                        {tab.label}
                    </button>
                ))}
            </div>
            <Panel>
                <Table
                    headers={['Business', 'Date', 'Progress', 'Findings']}
                    hideOnPhones={[2, 3]}
                    empty="No checkups yet. Start one when you're on site, or before, to walk through the questions."
                >
                    {assessments.map((assessment) => (
                        <tr key={assessment.id}>
                            <Cell>
                                <Link
                                    href={`/checkups/${assessment.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {assessment.company}
                                </Link>
                                <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                                    {assessment.name} <StatusBadge status={assessment.status} />
                                </div>
                            </Cell>
                            <Cell>{formatDate(assessment.performed_on)}</Cell>
                            <Cell>
                                <ProgressBar answered={assessment.answered} total={assessment.total} />
                            </Cell>
                            <Cell>
                                <FindingCounts counts={assessment.counts} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
