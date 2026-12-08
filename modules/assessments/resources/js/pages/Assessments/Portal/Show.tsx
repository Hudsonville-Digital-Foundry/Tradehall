import { ButtonLink, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type Report, ReportView } from '../shared';

export default function PortalCheckup({ report }: { report: Report }) {
    return (
        <AppLayout title={report.name}>
            <div className="mb-4 flex justify-end">
                <ButtonLink variant="outline" href={`/portal/checkups/${report.id}/print`}>
                    Print or save as PDF
                </ButtonLink>
            </div>
            <Panel>
                <ReportView report={report} />
            </Panel>
        </AppLayout>
    );
}
