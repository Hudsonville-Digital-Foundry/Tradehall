import { Link } from '@inertiajs/react';

import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { FindingCounts, type Risk } from '../shared';

interface Row {
    id: number;
    name: string;
    performed_on: string;
    counts: Partial<Record<Risk, number>>;
    insurance_ready: number;
    insurance_total: number;
}

export default function PortalCheckups({ checkups }: { checkups: Row[] }) {
    return (
        <AppLayout title="Checkups">
            <PageHeader title="Checkups" description="What we found when we looked over your technology." />
            <Panel>
                <Table
                    headers={['Checkup', 'Findings', 'Insurance controls']}
                    hideOnPhones={[3]}
                    empty="No reports yet."
                >
                    {checkups.map((checkup) => (
                        <tr key={checkup.id}>
                            <Cell>
                                <Link
                                    href={`/portal/checkups/${checkup.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {checkup.name}
                                </Link>
                                <div className="mt-1 text-xs text-muted-foreground">
                                    {formatDate(checkup.performed_on)}
                                </div>
                            </Cell>
                            <Cell>
                                <FindingCounts counts={checkup.counts} />
                            </Cell>
                            <Cell>
                                {checkup.insurance_total > 0
                                    ? `${checkup.insurance_ready} of ${checkup.insurance_total} in place`
                                    : 'None asked'}
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
