import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';
import type { Client } from '@/types';

interface Props {
    clients: Client[];
    client_id: number | null;
    issued_on: string;
    due_on: string;
}

const blankLine = { description: '', quantity: '1', unit_price: '' };

export default function InvoicesCreate({ clients, client_id, issued_on, due_on }: Props) {
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        issued_on,
        due_on,
        notes: '',
        lines: [{ ...blankLine }],
    });
    const errors = form.errors as Record<string, string | undefined>;
    const total = form.data.lines.reduce((sum, line) => sum + Number(line.quantity) * Number(line.unit_price || 0), 0);

    function setLine(index: number, field: keyof typeof blankLine, value: string) {
        form.setData(
            'lines',
            form.data.lines.map((line, i) => (i === index ? { ...line, [field]: value } : line)),
        );
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/invoices');
    }

    return (
        <AppLayout title="New invoice">
            <PageHeader title="New invoice" />
            <Panel>
                <form onSubmit={submit} className="space-y-6">
                    <div className="grid gap-4 md:grid-cols-3">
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

                    <div className="space-y-2">
                        <div className="grid grid-cols-[1fr_6rem_8rem_2rem] gap-2 text-xs font-medium tracking-wide text-stone-500 uppercase">
                            <span>Description</span>
                            <span>Qty</span>
                            <span>Price</span>
                        </div>
                        {form.data.lines.map((line, index) => (
                            <div key={index} className="grid grid-cols-[1fr_6rem_8rem_2rem] items-start gap-2">
                                <Field label="" error={errors[`lines.${index}.description`]}>
                                    <input
                                        value={line.description}
                                        onChange={(e) => setLine(index, 'description', e.target.value)}
                                        className={inputClass}
                                    />
                                </Field>
                                <Field label="" error={errors[`lines.${index}.quantity`]}>
                                    <input
                                        value={line.quantity}
                                        inputMode="decimal"
                                        onChange={(e) => setLine(index, 'quantity', e.target.value)}
                                        className={inputClass}
                                    />
                                </Field>
                                <Field label="" error={errors[`lines.${index}.unit_price`]}>
                                    <input
                                        value={line.unit_price}
                                        inputMode="decimal"
                                        placeholder="0.00"
                                        onChange={(e) => setLine(index, 'unit_price', e.target.value)}
                                        className={inputClass}
                                    />
                                </Field>
                                <button
                                    type="button"
                                    aria-label="Remove line"
                                    className="mt-7 text-stone-400 hover:text-red-700 disabled:invisible"
                                    disabled={form.data.lines.length === 1}
                                    onClick={() =>
                                        form.setData(
                                            'lines',
                                            form.data.lines.filter((_, i) => i !== index),
                                        )
                                    }
                                >
                                    ×
                                </button>
                            </div>
                        ))}
                        {errors.lines && <p className="text-sm text-red-700">{errors.lines}</p>}
                        <Button
                            type="button"
                            variant="secondary"
                            onClick={() => form.setData('lines', [...form.data.lines, { ...blankLine }])}
                        >
                            Add line
                        </Button>
                    </div>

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
