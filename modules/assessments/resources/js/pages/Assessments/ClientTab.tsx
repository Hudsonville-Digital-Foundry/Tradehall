import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDate } from '@/lib/format';
import type { Client } from '@/types';

import { type AssessmentRow, FindingCounts, ProgressBar, StatusBadge } from './shared';

export default function ClientCheckups({
    client,
    assessments,
    can_manage,
}: {
    client: Client;
    assessments: AssessmentRow[];
    can_manage: boolean;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Checkups"
                actions={
                    can_manage && <ButtonLink href={`/checkups/create?client=${client.id}`}>Start a checkup</ButtonLink>
                }
            >
                <Table
                    headers={['Checkup', 'Date', 'Progress', 'Findings']}
                    hideOnPhones={[2, 3]}
                    empty="No checkups yet."
                >
                    {assessments.map((assessment) => (
                        <tr key={assessment.id}>
                            <Cell>
                                <Link
                                    href={`/checkups/${assessment.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {assessment.name}
                                </Link>
                                <div className="mt-1">
                                    <StatusBadge status={assessment.status} />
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
        </ClientLayout>
    );
}
