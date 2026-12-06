import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';
import type { Client } from '@/types';

import LineEditor, { blankLine, linesTotal } from './LineEditor';

interface Props {
    clients: Client[];
    client_id: number | null;
    issued_on: string;
    due_on: string;
}

export default function InvoicesCreate({ clients, client_id, issued_on, due_on }: Props) {
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        issued_on,
        due_on,
        notes: '',
        lines: [{ ...blankLine }],
    });
    const errors = form.errors as Record<string, string | undefined>;
    const total = linesTotal(form.data.lines);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/invoices');
    }

    return (
        <AppLayout title="New invoice">
            <PageHeader title="New invoice" />
            <Panel>
                <form onSubmit={submit} className="space-y-6">
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                        <Field label="Client" error={errors.client_id}>
                            <select
                                value={form.data.client_id}
                                onChange={(e) => form.setData('client_id', e.target.value)}
                                className={inputClass}
                            >
                                <option value="">Choose a client</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.name}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <Field label="Issued" error={errors.issued_on}>
                            <input
                                type="date"
                                value={form.data.issued_on}
                                onChange={(e) => form.setData('issued_on', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Due" error={errors.due_on}>
                            <input
                                type="date"
                                value={form.data.due_on}
                                onChange={(e) => form.setData('due_on', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                    </div>

                    <LineEditor
                        lines={form.data.lines}
                        errors={errors}
                        onChange={(lines) => form.setData('lines', lines)}
                    />

                    <Field label="Notes" error={errors.notes}>
                        <textarea
                            rows={3}
                            value={form.data.notes}
                            onChange={(e) => form.setData('notes', e.target.value)}
                            className={inputClass}
                        />
                    </Field>

                    <div className="flex items-center justify-between">
                        <span className="text-base font-semibold">Total {formatMoney(total)}</span>
                        <Button type="submit" disabled={form.processing}>
                            Issue invoice
                        </Button>
                    </div>
                </form>
            </Panel>
        </AppLayout>
    );
}
