import { Link, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import Markdown from '@/components/Markdown';
import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import { Badge, Button, ButtonLink, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import { cn } from '@/lib/utils';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime } from '@/lib/format';
import type { Client } from '@/types';

import StageBadge from './StageBadge';
import { type Lead, type LeadActivity, type Stage, isDue, isOpen, openStages, sourceLabel, stageLabel } from './types';

interface Props {
    lead: Lead;
    /** The lead's notes, rendered from Markdown. */
    notes_html: string;
    history: LeadActivity[];
    clients: Client[];
    can_manage: boolean;
    custom_fields: CustomFieldPanel;
    today: string;
}

export default function LeadShow({ lead, notes_html, history, clients, can_manage, custom_fields, today }: Props) {
    const open = isOpen(lead);
    const remove = () => {
        if (confirm(`Delete ${lead.company} and its history?`)) {
            router.delete(`/leads/${lead.id}`);
        }
    };

    return (
        <AppLayout title={lead.company}>
            <PageHeader
                title={lead.company}
                description={
                    <span className="inline-flex flex-wrap items-center gap-2">
                        <StageBadge stage={lead.stage} />
                        {lead.partner ? (
                            <span>
                                Referred by{' '}
                                <Link
                                    href={`/referral-partners/${lead.partner.id}`}
                                    className="text-primary hover:underline"
                                >
                                    {lead.partner.name}
                                </Link>
                            </span>
                        ) : (
                            <span>{sourceLabel(lead.source)}</span>
                        )}
                        {lead.client && (
                            <span>
                                · Client:{' '}
                                <Link href={`/clients/${lead.client.id}`} className="text-primary hover:underline">
                                    {lead.client.name}
                                </Link>
                            </span>
                        )}
                    </span>
                }
                actions={
                    can_manage && (
                        <>
                            {lead.stage !== 'won' && (
                                <Button variant="ghost" onClick={remove}>
                                    Delete
                                </Button>
                            )}
                            <ButtonLink href={`/leads/${lead.id}/edit`} variant="outline">
                                Edit
                            </ButtonLink>
                        </>
                    )
                }
            />
            <CustomFieldsPanel panel={custom_fields} className="mb-6" />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_20rem]">
                <div className="min-w-0 space-y-6">
                    <Panel title="Details">
                        <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1.5 text-sm">
                            <dt className="text-muted-foreground">Contact</dt>
                            <dd>{lead.contact_name ?? 'Not set'}</dd>
                            <dt className="text-muted-foreground">Email</dt>
                            <dd>
                                {lead.email ? (
                                    <a href={`mailto:${lead.email}`} className="text-primary hover:underline">
                                        {lead.email}
                                    </a>
                                ) : (
                                    'Not set'
                                )}
                            </dd>
                            <dt className="text-muted-foreground">Phone</dt>
                            <dd>
                                {lead.phone ? (
                                    <a href={`tel:${lead.phone}`} className="text-primary hover:underline">
                                        {lead.phone}
                                    </a>
                                ) : (
                                    'Not set'
                                )}
                            </dd>
                            <dt className="text-muted-foreground">Added</dt>
                            <dd>{formatDateTime(lead.created_at)}</dd>
                        </dl>
                        {notes_html && <Markdown html={notes_html} className="mt-4" />}
                        {lead.lost_reason && (
                            <p className="mt-4 text-sm text-muted-foreground">Lost: {lead.lost_reason}</p>
                        )}
                    </Panel>
                    {can_manage && <NoteForm lead={lead} />}
                    <Panel title="History">
                        <ol className="space-y-4">
                            {history.map((entry) => (
                                <li key={entry.id} className="text-sm">
                                    <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                                        <span>{formatDateTime(entry.created_at)}</span>
                                        {entry.user && <span>· {entry.user.name}</span>}
                                        {entry.to_stage && <span>· {stageLabel(entry.to_stage)}</span>}
                                    </div>
                                    {entry.body_html ? (
                                        <Markdown html={entry.body_html} className="mt-0.5" />
                                    ) : (
                                        <p className="mt-0.5 whitespace-pre-line">{entry.body}</p>
                                    )}
                                </li>
                            ))}
                        </ol>
                    </Panel>
                </div>
                <div className="space-y-6">
                    <Panel title="Follow up" actions={isDue(lead, today) && <Badge tone="warn">Due</Badge>}>
                        <p className="text-sm">{lead.follow_up_on ? formatDate(lead.follow_up_on) : 'No date set.'}</p>
                        {open && can_manage && (
                            <p className="mt-1 text-xs text-muted-foreground">Set it when you add a note.</p>
                        )}
                    </Panel>
                    {open && can_manage && <StageForm lead={lead} />}
                    {open && can_manage && <ConvertForm lead={lead} clients={clients} />}
                </div>
            </div>
        </AppLayout>
    );
}

function NoteForm({ lead }: { lead: Lead }) {
    const form = useForm({ body: '', follow_up_on: lead.follow_up_on ?? '', set_follow_up: isOpen(lead) });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ ...data, follow_up_on: data.follow_up_on || null }));
        form.post(`/leads/${lead.id}/notes`, { preserveScroll: true, onSuccess: () => form.reset('body') });
    }

    return (
        <Panel title="Add a note">
            <form onSubmit={submit} className="space-y-3">
                <Field label="Note" error={form.errors.body}>
                    <textarea
                        rows={3}
                        value={form.data.body}
                        onChange={(e) => form.setData('body', e.target.value)}
                        className={inputClass}
                        placeholder="Called Dana. Their renewal is due in March."
                    />
                </Field>
                <div className="flex flex-wrap items-start justify-between gap-3">
                    {isOpen(lead) && (
                        <Field label="Next follow-up">
                            <input
                                type="date"
                                value={form.data.follow_up_on}
                                onChange={(e) => form.setData('follow_up_on', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                    )}
                    <Button type="submit" disabled={form.processing} className={cn(isOpen(lead) && 'field-offset')}>
                        Add note
                    </Button>
                </div>
            </form>
        </Panel>
    );
}

function StageForm({ lead }: { lead: Lead }) {
    const next = openStages[openStages.findIndex((s) => s.value === lead.stage) + 1]?.value ?? 'lost';
    const form = useForm({ stage: next as Stage, note: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`/leads/${lead.id}/stage`, { preserveScroll: true, onSuccess: () => form.reset('note') });
    }

    return (
        <Panel title="Stage">
            <form onSubmit={submit} className="space-y-3">
                <Field label="Move to" error={form.errors.stage}>
                    <select
                        value={form.data.stage}
                        onChange={(e) => form.setData('stage', e.target.value as Stage)}
                        className={inputClass}
                    >
                        {openStages
                            .filter((s) => s.value !== lead.stage)
                            .map((s) => (
                                <option key={s.value} value={s.value}>
                                    {s.label}
                                </option>
                            ))}
                        <option value="lost">Lost</option>
                    </select>
                </Field>
                <Field label={form.data.stage === 'lost' ? 'Why' : 'Note'} error={form.errors.note}>
                    <input
                        value={form.data.note}
                        onChange={(e) => form.setData('note', e.target.value)}
                        className={inputClass}
                        placeholder={form.data.stage === 'lost' ? 'Went with their nephew' : 'Optional'}
                    />
                </Field>
                <Button type="submit" variant="outline" className="w-full" disabled={form.processing}>
                    Move to {stageLabel(form.data.stage)}
                </Button>
            </form>
        </Panel>
    );
}

function ConvertForm({ lead, clients }: { lead: Lead; clients: Client[] }) {
    const form = useForm({ client_id: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        const name = form.data.client_id
            ? clients.find((c) => String(c.id) === form.data.client_id)?.name
            : `a new client named ${lead.company}`;
        if (!confirm(`Mark ${lead.company} won and link it to ${name}?`)) {
            return;
        }
        form.transform((data) => ({ client_id: data.client_id ? Number(data.client_id) : null }));
        form.post(`/leads/${lead.id}/conversion`);
    }

    return (
        <Panel title="Won them over?" description="Makes the lead a client and keeps this history.">
            <form onSubmit={submit} className="space-y-3">
                <Field label="Client" error={form.errors.client_id}>
                    <select
                        value={form.data.client_id}
                        onChange={(e) => form.setData('client_id', e.target.value)}
                        className={inputClass}
                    >
                        <option value="">New client: {lead.company}</option>
                        {clients.map((client) => (
                            <option key={client.id} value={client.id}>
                                {client.name}
                            </option>
                        ))}
                    </select>
                </Field>
                <Button type="submit" className="w-full" disabled={form.processing}>
                    Make a client
                </Button>
            </form>
        </Panel>
    );
}
