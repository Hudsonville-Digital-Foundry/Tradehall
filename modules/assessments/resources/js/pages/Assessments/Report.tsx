import { Head, Link, usePage } from '@inertiajs/react';

import BrandLogo from '@/components/BrandLogo';
import { Button } from '@/components/ui';
import type { SharedProps } from '@/types';

import { type Report, ReportView } from './shared';

export default function AssessmentReport({ report, back }: { report: Report; back: string }) {
    const { brand } = usePage<SharedProps>().props;

    return (
        <div className="min-h-screen bg-muted px-4 py-8 print:bg-white print:p-0">
            <Head title={`${report.company}: ${report.name}`} />
            <div className="mx-auto mb-4 flex max-w-3xl items-center justify-between gap-3 print:hidden">
                <Link href={back} className="text-sm text-primary hover:underline">
                    Back
                </Link>
                <Button onClick={() => window.print()}>Print or save as PDF</Button>
            </div>
            <div className="mx-auto max-w-3xl rounded-xl border bg-card p-6 sm:p-10 print:max-w-none print:border-0 print:p-0">
                {brand?.logo_url || brand?.logo_dark_url ? (
                    <BrandLogo brand={brand} className="mb-6 max-h-12 max-w-48" />
                ) : (
                    brand?.name && <p className="mb-6 text-sm font-medium text-muted-foreground">{brand.name}</p>
                )}
                <ReportView report={report} />
            </div>
        </div>
    );
}
