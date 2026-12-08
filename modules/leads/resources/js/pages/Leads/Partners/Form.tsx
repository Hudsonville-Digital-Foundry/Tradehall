import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type Partner, partnerKinds } from '../types';

export default function PartnerForm({ partner }: { partner: Partner | null }) {
    const form = useForm({
        name: partner?.name ?? '',
        company: partner?.company ?? '',
        kind: partner?.kind ?? 'insurance',
        email: partner?.email ?? '',
        phone: partner?.phone ?? '',
        notes: partner?.notes ?? '',
    });
    const heading = partner ? `Edit ${partner.name}` : 'New referral partner';
    const blank = (value: string) => (value.trim() === '' ? null : value.trim());

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            company: blank(data.company),
            email: blank(data.email),
            phone: blank(data.phone),
            notes: blank(data.notes),
        }));
        if (partner) {
            form.put(`/referral-partners/${partner.id}`);
        } else {
            form.post('/referral-partners');
        }
    }

    return (
        <AppLayout title={heading}>
            <PageHeader title={heading} description="Someone who sends you work, such as an insurance agent." />
            <form onSubmit={submit} className="space-y-6">
                <Panel>
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                        <Field label="Name" error={form.errors.name}>
                            <input
                                value={form.data.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                                className={inputClass}
                                autoFocus
                            />
                        </Field>
                        <Field label="Company" error={form.errors.company}>
                            <input
                                value={form.data.company}
                                onChange={(e) => form.setData('company', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Kind" error={form.errors.kind}>
                            <select
                                value={form.data.kind}
                                onChange={(e) => form.setData('kind', e.target.value)}
                                className={inputClass}
                            >
                                {partnerKinds.map((k) => (
                                    <option key={k.value} value={k.value}>
                                        {k.label}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <Field label="Email" error={form.errors.email}>
                            <input
                                type="email"
                                value={form.data.email}
                                onChange={(e) => form.setData('email', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Phone" error={form.errors.phone}>
                            <input
                                type="tel"
                                value={form.data.phone}
                                onChange={(e) => form.setData('phone', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                    </div>
                    <div className="mt-4">
                        <Field
                            label="Notes"
                            error={form.errors.notes}
                            hint="How you know them, how they like to be thanked."
                        >
                            <textarea
                                rows={4}
                                value={form.data.notes}
                                onChange={(e) => form.setData('notes', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                    </div>
                </Panel>
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing}>
                        {partner ? 'Save partner' : 'Add partner'}
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
