import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type Lead, type Partner, type Source, sources } from './types';

interface Props {
    lead: Lead | null;
    partners: Partner[];
    partner_id: number | null;
}

export default function LeadForm({ lead, partners, partner_id }: Props) {
    const form = useForm({
        company: lead?.company ?? '',
        contact_name: lead?.contact_name ?? '',
        email: lead?.email ?? '',
        phone: lead?.phone ?? '',
        source: (lead?.source ?? 'referral') as Source,
        partner_id: partner_id ? String(partner_id) : '',
        follow_up_on: lead?.follow_up_on ?? '',
        notes: lead?.notes ?? '',
    });
    const heading = lead ? `Edit ${lead.company}` : 'New lead';
    const blank = (value: string) => (value.trim() === '' ? null : value.trim());

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            contact_name: blank(data.contact_name),
            email: blank(data.email),
            phone: blank(data.phone),
            notes: blank(data.notes),
            follow_up_on: data.follow_up_on || null,
            partner_id: data.partner_id ? Number(data.partner_id) : null,
        }));
        if (lead) {
            form.put(`/leads/${lead.id}`);
        } else {
            form.post('/leads');
        }
    }

    return (
        <AppLayout title={heading}>
            <PageHeader title={heading} description="A business that might become a client." />
            <form onSubmit={submit} className="space-y-6">
                <Panel>
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                        <Field label="Business" error={form.errors.company}>
                            <input
                                value={form.data.company}
                                onChange={(e) => form.setData('company', e.target.value)}
                                className={inputClass}
                                autoFocus
                            />
                        </Field>
                        <Field label="Contact" error={form.errors.contact_name}>
                            <input
                                value={form.data.contact_name}
                                onChange={(e) => form.setData('contact_name', e.target.value)}
                                className={inputClass}
                            />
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
                </Panel>
                <Panel title="Where they came from">
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                        <Field label="Source" error={form.errors.source}>
                            <select
                                value={form.data.source}
                                onChange={(e) => form.setData('source', e.target.value as Source)}
                                className={inputClass}
                            >
                                {sources.map((s) => (
                                    <option key={s.value} value={s.value}>
                                        {s.label}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <Field
                            label="Referred by"
                            error={form.errors.partner_id}
                            hint={partners.length === 0 ? 'Add referral partners to pick one here.' : undefined}
                        >
                            <select
                                value={form.data.partner_id}
                                onChange={(e) =>
                                    form.setData((d) => ({
                                        ...d,
                                        partner_id: e.target.value,
                                        source: e.target.value ? 'referral' : d.source,
                                    }))
                                }
                                className={inputClass}
                            >
                                <option value="">No one</option>
                                {partners.map((p) => (
                                    <option key={p.id} value={p.id}>
                                        {p.name}
                                        {p.company ? ` (${p.company})` : ''}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <Field label="Follow up on" error={form.errors.follow_up_on}>
                            <input
                                type="date"
                                value={form.data.follow_up_on}
                                onChange={(e) => form.setData('follow_up_on', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                    </div>
                    <div className="mt-4">
                        <Field
                            label="What they need"
                            error={form.errors.notes}
                            hint="In their words where you can: what's worrying them, what their insurer asked for."
                        >
                            <textarea
                                rows={5}
                                value={form.data.notes}
                                onChange={(e) => form.setData('notes', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                    </div>
                </Panel>
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing}>
                        {lead ? 'Save lead' : 'Add lead'}
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
