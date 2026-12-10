import { PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type ReportDetail, ReportBody } from './shared';

export default function PortalReport({ report }: { report: ReportDetail }) {
    return (
        <AppLayout title={`${report.label} report`}>
            <PageHeader title={`${report.label} report`} description={report.client?.name} />
            <ReportBody report={report} />
        </AppLayout>
    );
}
