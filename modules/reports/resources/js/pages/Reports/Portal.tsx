import { Link } from '@inertiajs/react';

import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import type { ReportRow } from './shared';

export default function PortalReports({ reports }: { reports: ReportRow[] }) {
    return (
        <AppLayout title="Reports">
            <PageHeader title="Reports" description="A monthly summary of the work we did for you." />
            <Panel>
                <Table headers={['Month']} empty="No reports yet.">
                    {reports.map((report) => (
                        <tr key={report.id}>
                            <Cell>
                                <Link
                                    href={`/portal/reports/${report.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {report.label}
                                </Link>
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
