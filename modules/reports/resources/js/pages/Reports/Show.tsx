import { Link, router, useForm, usePage } from '@inertiajs/react';

import { Button, Field, PageHeader, Panel, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import { type ReportDetail, ReportBody, StatusBadge } from './shared';

interface Props {
    report: ReportDetail;
    can_manage: boolean;
    recipients: string[];
}

export default function ReportShow({ report, can_manage, recipients }: Props) {
    const errors = usePage().props.errors as Record<string, string | undefined>;
    const draft = report.status === 'draft';
    const form = useForm({ note: report.note ?? '' });

    const send = () => {
        if (confirm(`Email the ${report.label} report to ${recipients.join(', ')}?`)) {
            router.post(`/reports/${report.id}/sends`, {}, { preserveScroll: true });
        }
    };
    const regenerate = () =>
        router.post('/reports', { client_id: report.client_id, month: report.month }, { preserveScroll: true });
    const remove = () => {
        const warning = draft ? '' : " The client won't see it in their portal any more.";
        if (confirm(`Remove the ${report.label} report?${warning}`)) {
            router.delete(`/reports/${report.id}`);
        }
    };

    return (
        <AppLayout title={`${report.client?.name} · ${report.label}`}>
            <PageHeader
                title={`${report.label} report`}
                description={
                    <>
                        <Link href={`/clients/${report.client_id}/reports`} className="text-primary hover:underline">
                            {report.client?.name}
                        </Link>{' '}
                        · <StatusBadge report={report} />
                        {report.sent_at
                            ? ` · Sent ${formatDateTime(report.sent_at)}`
                            : ` · Figures from ${formatDateTime(report.generated_at)}`}
                    </>
                }
                actions={
                    can_manage && (
                        <div className="flex gap-2">
                            <Button variant="outline" onClick={remove}>
                                Remove
                            </Button>
                            {draft && (
                                <>
                                    <Button variant="outline" onClick={regenerate}>
                                        Refresh figures
                                    </Button>
                                    <Button onClick={send} disabled={recipients.length === 0}>
                                        Send to client
                                    </Button>
                                </>
                            )}
                        </div>
                    )
                }
            />
            <div className="space-y-6">
                {(errors.send || errors.month) && (
                    <p className="text-sm text-destructive">{errors.send ?? errors.month}</p>
                )}
                {can_manage && draft && (
                    <Panel
                        title="Your note"
                        description={
                            recipients.length > 0
                                ? `Goes at the top. Sending emails ${recipients.join(', ')}.`
                                : 'Goes at the top. The client has nobody to email yet: add a contact first.'
                        }
                    >
                        <form
                            onSubmit={(event) => {
                                event.preventDefault();
                                form.put(`/reports/${report.id}`, { preserveScroll: true });
                            }}
                            className="space-y-3"
                        >
                            <Field
                                label="Note"
                                error={form.errors.note}
                                hint="Markdown. Such as a summary of the month and what's next."
                            >
                                <Textarea
                                    rows={5}
                                    value={form.data.note}
                                    onChange={(event) => form.setData('note', event.target.value)}
                                />
                            </Field>
                            <div className="flex justify-end">
                                <Button type="submit" variant="outline" disabled={form.processing}>
                                    Save note
                                </Button>
                            </div>
                        </form>
                    </Panel>
                )}
                <div>
                    <h2 className="mb-3 text-sm font-medium text-muted-foreground">What the client sees</h2>
                    <ReportBody report={report} />
                </div>
            </div>
        </AppLayout>
    );
}
