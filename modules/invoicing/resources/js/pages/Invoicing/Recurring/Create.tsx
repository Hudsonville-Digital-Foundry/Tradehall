import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, Panel, inputClass } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatMoney } from '@/lib/format';
import type { Client } from '@/types';

import LineEditor, { blankLine, linesTotal } from '../LineEditor';

const periods: Record<string, string> = { monthly: 'month', quarterly: 'quarter', yearly: 'year' };

export default function RecurringCreate({ client, starts_on }: { client: Client; starts_on: string }) {
    const form = useForm({
        interval: 'monthly',
        starts_on,
        ends_on: '',
        due_days: '30',
        notes: '',
        lines: [{ ...blankLine }],
    });
    const errors = form.errors as Record<string, string | undefined>;

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ ...data, ends_on: data.ends_on || null }));
        form.post(`/clients/${client.id}/recurring`);
    }

    return (
        <ClientLayout client={client}>
            <Panel title="New recurring invoice">
                <form onSubmit={submit} className="space-y-6">
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-4">
                        <Field label="Every" error={errors.interval}>
                            <select
                                value={form.data.interval}
                                onChange={(e) => form.setData('interval', e.target.value)}
                                className={inputClass}
                            >
                                <option value="monthly">Month</option>
                                <option value="quarterly">Quarter</option>
                                <option value="yearly">Year</option>
                            </select>
                        </Field>
                        <Field label="First invoice" error={errors.starts_on}>
                            <input
                                type="date"
                                value={form.data.starts_on}
                                onChange={(e) => form.setData('starts_on', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Ends (optional)" error={errors.ends_on}>
                            <input
                                type="date"
                                value={form.data.ends_on}
                                onChange={(e) => form.setData('ends_on', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Due after (days)" error={errors.due_days}>
                            <input
                                value={form.data.due_days}
                                inputMode="numeric"
                                onChange={(e) => form.setData('due_days', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                    </div>

                    <LineEditor
                        lines={form.data.lines}
                        errors={errors}
                        onChange={(lines) => form.setData('lines', lines)}
                    />

                    <Field label="Notes on each invoice" error={errors.notes}>
                        <textarea
                            rows={2}
                            value={form.data.notes}
                            onChange={(e) => form.setData('notes', e.target.value)}
                            className={inputClass}
                        />
                    </Field>

                    <div className="flex items-center justify-between">
                        <span className="text-base font-semibold">
                            {formatMoney(linesTotal(form.data.lines))} per {periods[form.data.interval]}
                        </span>
                        <Button type="submit" disabled={form.processing}>
                            Schedule
                        </Button>
                    </div>
                </form>
            </Panel>
        </ClientLayout>
    );
}
