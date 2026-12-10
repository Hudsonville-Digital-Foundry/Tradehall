import { Link, router } from '@inertiajs/react';

import { Button, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import type { Client } from '@/types';

import { type ReportRow, StatusBadge } from './shared';

export default function ClientReports({
    client,
    reports,
    can_manage,
    last_month,
}: {
    client: Client;
    reports: ReportRow[];
    can_manage: boolean;
    last_month: string;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Monthly reports"
                actions={
                    can_manage && (
                        <Button
                            variant="outline"
                            onClick={() => router.post('/reports', { client_id: client.id, month: last_month })}
                        >
                            Generate last month's
                        </Button>
                    )
                }
            >
                <Table headers={['Month', 'Status']} empty="No reports yet.">
                    {reports.map((report) => (
                        <tr key={report.id}>
                            <Cell>
                                <Link
                                    href={`/reports/${report.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {report.label}
                                </Link>
                            </Cell>
                            <Cell>
                                <StatusBadge report={report} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
