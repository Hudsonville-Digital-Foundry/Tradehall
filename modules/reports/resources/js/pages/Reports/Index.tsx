import { Link, useForm } from '@inertiajs/react';
import { Building2, Eye, Trash2 } from 'lucide-react';
import type { FormEvent } from 'react';

import { type Column, DataTable } from '@/components/DataTable';
import { Button, Checkbox, Field, Input, PageHeader, Panel, Select } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { ListState } from '@/types';

import { type ReportRow, StatusBadge } from './shared';

interface Props {
    reports: ReportRow[];
    list: ListState;
    can_manage: boolean;
    last_month: string;
    clients: { id: number; name: string }[];
    options: { auto_send: boolean; skip: string[] };
    section_choices: { key: string; title: string }[];
}

export default function ReportsIndex({
    reports,
    list,
    can_manage,
    last_month,
    clients,
    options,
    section_choices,
}: Props) {
    const columns: Column<ReportRow>[] = [
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            cell: (report) => (
                <div>
                    <Link
                        href={`/reports/${report.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {report.client?.name}
                    </Link>
                    <div className="text-xs text-muted-foreground">
                        {report.sections} {report.sections === 1 ? 'section' : 'sections'}
                    </div>
                </div>
            ),
        },
        { key: 'month', header: 'Month', sort: 'month', sortFirst: 'desc', cell: (report) => report.label },
        {
            key: 'status',
            header: 'Status',
            hideOnPhones: true,
            cell: (report) => (
                <div>
                    <StatusBadge report={report} />
                    {report.sent_at && (
                        <div className="mt-1 text-xs text-muted-foreground">Sent {formatDate(report.sent_at)}</div>
                    )}
                </div>
            ),
        },
    ];

    return (
        <AppLayout title="Client reports">
            <PageHeader
                title="Client reports"
                description="Each client's month: tickets, websites, Microsoft 365, equipment, and hours. Drafts are made on the first of the month for you to review and send."
            />
            <div className="space-y-6">
                {can_manage && <GenerateForm clients={clients} lastMonth={last_month} />}
                <DataTable
                    list={list}
                    rows={reports}
                    columns={columns}
                    rowKey={(report) => report.id}
                    empty="No reports yet."
                    rowActions={(report) => [
                        {
                            label: report.status === 'draft' ? 'Review and send' : 'Open',
                            icon: Eye,
                            href: `/reports/${report.id}`,
                        },
                        report.client && {
                            label: 'Go to client',
                            icon: Building2,
                            href: `/clients/${report.client.id}`,
                        },
                        '-',
                        can_manage &&
                            report.status === 'draft' && {
                                label: 'Delete draft',
                                icon: Trash2,
                                method: 'delete',
                                href: `/reports/${report.id}`,
                                destructive: true,
                                confirm: {
                                    title: `Delete the ${report.label} draft for ${report.client?.name ?? 'this client'}?`,
                                    description: 'You can generate it again any time from Generate.',
                                },
                            },
                    ]}
                />
                {can_manage && <OptionsForm options={options} choices={section_choices} />}
            </div>
        </AppLayout>
    );
}

function GenerateForm({ clients, lastMonth }: { clients: { id: number; name: string }[]; lastMonth: string }) {
    const form = useForm({ client_id: '', month: lastMonth });
    const errors = form.errors as Record<string, string | undefined>;

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ ...data, client_id: data.client_id ? Number(data.client_id) : null }));
        form.post('/reports');
    }

    return (
        <Panel
            title="Generate"
            description="Make a draft now instead of waiting for the first of the month. Nothing is sent."
        >
            <form onSubmit={submit} className="grid items-end gap-4 md:grid-cols-[1fr_12rem_auto]">
                <Field label="Client" error={errors.client_id}>
                    <Select
                        value={form.data.client_id}
                        onChange={(event) => form.setData('client_id', event.target.value)}
                    >
                        <option value="">Every client without one</option>
                        {clients.map((client) => (
                            <option key={client.id} value={client.id}>
                                {client.name}
                            </option>
                        ))}
                    </Select>
                </Field>
                <Field label="Month" error={errors.month}>
                    <Input
                        type="month"
                        value={form.data.month}
                        onChange={(event) => form.setData('month', event.target.value)}
                    />
                </Field>
                <Button type="submit" disabled={form.processing}>
                    Generate
                </Button>
            </form>
        </Panel>
    );
}

function OptionsForm({
    options,
    choices,
}: {
    options: { auto_send: boolean; skip: string[] };
    choices: { key: string; title: string }[];
}) {
    const form = useForm({ auto_send: options.auto_send, skip: options.skip });
    const toggle = (key: string, on: boolean) =>
        form.setData('skip', on ? form.data.skip.filter((k) => k !== key) : [...form.data.skip, key]);

    return (
        <Panel title="Options">
            <form
                onSubmit={(event) => {
                    event.preventDefault();
                    form.put('/reports/options', { preserveScroll: true });
                }}
                className="space-y-4"
            >
                <div>
                    <div className="mb-2 text-sm font-medium text-foreground">Sections in every report</div>
                    <div className="flex flex-wrap gap-4">
                        {choices.map((choice) => (
                            <label key={choice.key} className="flex items-center gap-2 text-sm">
                                <Checkbox
                                    checked={!form.data.skip.includes(choice.key)}
                                    onChange={(event) => toggle(choice.key, event.target.checked)}
                                />
                                {choice.title}
                            </label>
                        ))}
                    </div>
                </div>
                <label className="flex items-start gap-3 text-sm">
                    <Checkbox
                        className="mt-0.5"
                        checked={form.data.auto_send}
                        onChange={(event) => form.setData('auto_send', event.target.checked)}
                    />
                    <span>
                        <span className="font-medium text-foreground">Send reports without review</span>
                        <span className="block text-muted-foreground">
                            On the first of the month, email each new report to the client as soon as it's made. Off,
                            they wait here as drafts.
                        </span>
                    </span>
                </label>
                <div className="flex justify-end">
                    <Button type="submit" variant="outline" disabled={form.processing}>
                        Save options
                    </Button>
                </div>
            </form>
        </Panel>
    );
}
