import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent, ReactNode } from 'react';

import Markdown from '@/components/Markdown';
import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime, formatMoney } from '@/lib/format';

import LineEditor, { linesTotal } from '../../../../../../invoicing/resources/js/pages/Invoicing/LineEditor';
import {
    ChangeBadge,
    type ChangeDetail,
    type Entry,
    History,
    hours,
    type PlanHours,
    PlanHoursList,
    type QuoteSummary,
} from './shared';

interface Props {
    change: ChangeDetail;
    history: Entry[];
    plans: PlanHours[];
    quote: QuoteSummary | null;
    can_manage: boolean;
    can_quote: boolean;
    can_log_time: boolean;
    hourly_rate: string;
    today: string;
}

const blank = (value: string) => (value.trim() === '' ? null : value);

function addDays(day: string, days: number): string {
    const date = new Date(`${day}T00:00:00Z`);
    date.setUTCDate(date.getUTCDate() + days);

    return date.toISOString().slice(0, 10);
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-0.5 text-sm break-words text-foreground">{children}</dd>
        </div>
    );
}

function PlanHoursForm({ change, plans }: { change: ChangeDetail; plans: PlanHours[] }) {
    const form = useForm({ estimate_hours: '', note: '' });
    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            estimate_hours: blank(data.estimate_hours),
            note: blank(data.note),
        }));
        form.post(`/website-changes/${change.id}/hours`, { preserveScroll: true });
    }

    return (
        <Panel
            title="Use plan hours"
            description="For a small change. Time you log is covered by the plan's included hours first, and the rest bills at the hourly rate."
        >
            <form onSubmit={submit} className="space-y-3">
                {plans.length > 0 ? (
                    <PlanHoursList plans={plans} />
                ) : (
                    <p className="text-sm text-muted-foreground">
                        This client has no agreement, so every hour bills at the hourly rate.
                    </p>
                )}
                <Field label="Estimate (hours)" error={form.errors.estimate_hours} hint="The client sees this.">
                    <input
                        inputMode="decimal"
                        value={form.data.estimate_hours}
                        onChange={(e) => form.setData('estimate_hours', e.target.value)}
                        className={inputClass}
                    />
                </Field>
                <Field
                    label="Note to the client"
                    error={form.errors.note ?? (form.errors as Record<string, string | undefined>).hours}
                >
                    <textarea
                        rows={2}
                        value={form.data.note}
                        onChange={(e) => form.setData('note', e.target.value)}
                        className={inputClass}
                    />
                </Field>
                <Button type="submit" disabled={form.processing}>
                    Start on plan hours
                </Button>
            </form>
        </Panel>
    );
}

function QuoteForm({ change, rate, today }: { change: ChangeDetail; rate: string; today: string }) {
    const form = useForm({
        expires_on: addDays(today, 30),
        due_days: '30',
        notes: '',
        lines: [
            {
                description: change.title,
                quantity: change.estimate_hours ?? '1',
                unit_price: rate,
            },
        ],
    });
    const errors = form.errors as Record<string, string | undefined>;
    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            due_days: Number(data.due_days),
            notes: blank(data.notes),
        }));
        form.post(`/website-changes/${change.id}/quote`, { preserveScroll: true });
    }

    return (
        <Panel
            title="Send a quote"
            description="For a bigger change. The client accepts it in the portal, which issues its invoice and starts the work."
        >
            <form onSubmit={submit} className="space-y-4">
                <LineEditor
                    lines={form.data.lines}
                    errors={errors}
                    onChange={(lines) => form.setData('lines', lines)}
                />
                <div className="grid grid-cols-2 items-start gap-3">
                    <Field label="Valid until" error={errors.expires_on}>
                        <input
                            type="date"
                            value={form.data.expires_on}
                            onChange={(e) => form.setData('expires_on', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                    <Field label="Invoice due after (days)" error={errors.due_days}>
                        <input
                            inputMode="numeric"
                            value={form.data.due_days}
                            onChange={(e) => form.setData('due_days', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                </div>
                <Field label="Notes" error={errors.notes ?? errors.quote}>
                    <textarea
                        rows={2}
                        value={form.data.notes}
                        onChange={(e) => form.setData('notes', e.target.value)}
                        className={inputClass}
                    />
                </Field>
                <div className="flex items-center justify-between">
                    <span className="font-semibold">Total {formatMoney(linesTotal(form.data.lines))}</span>
                    <Button type="submit" disabled={form.processing}>
                        Send quote
                    </Button>
                </div>
            </form>
        </Panel>
    );
}

function PreviewForm({ change }: { change: ChangeDetail }) {
    const form = useForm({ preview_url: change.preview_url ?? '', note: '' });
    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ ...data, note: blank(data.note) }));
        form.post(`/website-changes/${change.id}/preview`, {
            preserveScroll: true,
            onSuccess: () => form.reset('note'),
        });
    }
    const again = change.status === 'review';

    return (
        <Panel
            title={again ? 'Share a new preview' : 'Share a preview'}
            description="We email the client a link to approve it or ask for changes. Nothing should go live before they approve."
        >
            <form onSubmit={submit} className="space-y-3">
                <Field label="Preview link" error={form.errors.preview_url}>
                    <input
                        value={form.data.preview_url}
                        onChange={(e) => form.setData('preview_url', e.target.value)}
                        placeholder="https://preview.example.com"
                        className={inputClass}
                    />
                </Field>
                <Field label="Note to the client" error={form.errors.note}>
                    <textarea
                        rows={2}
                        value={form.data.note}
                        onChange={(e) => form.setData('note', e.target.value)}
                        className={inputClass}
                    />
                </Field>
                <Button type="submit" disabled={form.processing}>
                    {again ? 'Send the new link' : 'Send for review'}
                </Button>
            </form>
        </Panel>
    );
}

function LiveForm({ change }: { change: ChangeDetail }) {
    const form = useForm({ note: '' });
    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ note: blank(data.note) }));
        form.post(`/website-changes/${change.id}/live`, { preserveScroll: true });
    }

    return (
        <Panel
            title="Put it live"
            description="The client approved the preview. Publish it, then mark it live and we'll tell them."
        >
            <form onSubmit={submit} className="space-y-3">
                <Field
                    label="Note to the client"
                    error={form.errors.note ?? (form.errors as Record<string, string | undefined>).live}
                >
                    <textarea
                        rows={2}
                        value={form.data.note}
                        onChange={(e) => form.setData('note', e.target.value)}
                        className={inputClass}
                    />
                </Field>
                <Button type="submit" disabled={form.processing}>
                    Mark live
                </Button>
            </form>
        </Panel>
    );
}

function TimeForm({ change, today }: { change: ChangeDetail; today: string }) {
    const form = useForm({ worked_on: today, hours: '', description: '' });
    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`/website-changes/${change.id}/time`, {
            preserveScroll: true,
            onSuccess: () => form.reset('hours', 'description'),
        });
    }

    return (
        <Panel
            title="Log time"
            description={
                change.billing === 'quote'
                    ? 'Kept on the request only. The quote already bills this work.'
                    : "Goes on the client's timesheet against their plan hours."
            }
        >
            <form onSubmit={submit} className="space-y-3">
                <div className="grid grid-cols-2 items-start gap-3">
                    <Field label="Date" error={form.errors.worked_on}>
                        <input
                            type="date"
                            value={form.data.worked_on}
                            onChange={(e) => form.setData('worked_on', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                    <Field label="Hours" error={form.errors.hours}>
                        <input
                            inputMode="decimal"
                            value={form.data.hours}
                            onChange={(e) => form.setData('hours', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                </div>
                <Field label="What you did" error={form.errors.description}>
                    <input
                        value={form.data.description}
                        onChange={(e) => form.setData('description', e.target.value)}
                        placeholder={change.title}
                        className={inputClass}
                    />
                </Field>
                <Button type="submit" variant="outline" disabled={form.processing}>
                    Log time
                </Button>
            </form>
        </Panel>
    );
}

function CommentForm({ change }: { change: ChangeDetail }) {
    const form = useForm({ body: '', internal: false });
    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`/website-changes/${change.id}/comments`, {
            preserveScroll: true,
            onSuccess: () => form.reset(),
        });
    }

    return (
        <Panel title="Comment">
            <form onSubmit={submit} className="space-y-3">
                <Field label="Message" error={form.errors.body}>
                    <textarea
                        rows={3}
                        value={form.data.body}
                        onChange={(e) => form.setData('body', e.target.value)}
                        className={inputClass}
                    />
                </Field>
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <label className="flex items-center gap-2 text-sm text-foreground">
                        <input
                            type="checkbox"
                            checked={form.data.internal}
                            onChange={(e) => form.setData('internal', e.target.checked)}
                        />
                        Internal note, staff only
                    </label>
                    <Button type="submit" disabled={form.processing}>
                        {form.data.internal ? 'Add note' : 'Send to the client'}
                    </Button>
                </div>
            </form>
        </Panel>
    );
}

function CancelForm({ change }: { change: ChangeDetail }) {
    const form = useForm({ note: '' });
    function submit(event: FormEvent) {
        event.preventDefault();
        if (!window.confirm('Cancel this change request? Its quote is withdrawn if the client hasn’t answered it.')) {
            return;
        }
        form.transform((data) => ({ note: blank(data.note) }));
        form.post(`/website-changes/${change.id}/cancel`, { preserveScroll: true });
    }

    return (
        <form onSubmit={submit} className="space-y-2">
            <Field
                label="Reason (the client sees it)"
                error={form.errors.note ?? (form.errors as Record<string, string | undefined>).cancel}
            >
                <input
                    value={form.data.note}
                    onChange={(e) => form.setData('note', e.target.value)}
                    className={inputClass}
                />
            </Field>
            <Button type="submit" variant="outline" size="sm" disabled={form.processing}>
                Cancel request
            </Button>
        </form>
    );
}

export default function ChangeShow({
    change,
    history,
    plans,
    quote,
    can_manage,
    can_quote,
    can_log_time,
    hourly_rate,
    today,
}: Props) {
    const errors = usePage().props.errors as Record<string, string | undefined>;
    const deciding = ['requested', 'quoted', 'declined'].includes(change.status);
    const working = ['in_progress', 'review', 'approved'].includes(change.status);
    const open = change.status !== 'live' && change.status !== 'cancelled';

    return (
        <AppLayout title={change.title}>
            <PageHeader
                title={change.title}
                description={
                    <>
                        {change.client && (
                            <Link href={`/clients/${change.client.id}`} className="hover:underline">
                                {change.client.name}
                            </Link>
                        )}
                        {change.website && (
                            <>
                                {' · '}
                                <Link href={`/websites/${change.website.id}`} className="hover:underline">
                                    {change.website.name}
                                </Link>
                            </>
                        )}
                    </>
                }
                actions={<ChangeBadge status={change.status} />}
            />
            <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
                <div className="space-y-6">
                    <Panel title="What the client asked for">
                        <Markdown html={change.details_html} />
                    </Panel>
                    {can_manage && can_quote && deciding && (
                        <QuoteForm change={change} rate={hourly_rate} today={today} />
                    )}
                    <Panel title="History">
                        <History entries={history} />
                    </Panel>
                    {can_manage && <CommentForm change={change} />}
                </div>
                <div className="space-y-6">
                    <Panel title="Details">
                        <dl className="space-y-3">
                            <Detail label="Billing">
                                {change.billing === 'hours'
                                    ? `Plan hours${change.estimate_hours ? `, about ${hours(change.estimate_hours)}` : ''}`
                                    : change.billing === 'quote'
                                      ? 'Quoted'
                                      : 'Not decided yet'}
                            </Detail>
                            <Detail label="Time logged">{hours(change.hours_logged)}</Detail>
                            {quote && (
                                <Detail label="Quote">
                                    <Link href={`/quotes/${quote.id}`} className="text-primary hover:underline">
                                        {quote.number}
                                    </Link>{' '}
                                    {formatMoney(quote.total)}, {quote.status}
                                    {quote.status === 'sent' && `, valid until ${formatDate(quote.expires_on)}`}
                                </Detail>
                            )}
                            {change.preview_url && (
                                <Detail label="Preview">
                                    <a
                                        href={change.preview_url}
                                        target="_blank"
                                        rel="noreferrer"
                                        className="text-primary hover:underline"
                                    >
                                        {change.preview_url}
                                    </a>
                                </Detail>
                            )}
                            {change.approved_at && (
                                <Detail label="Approved">{formatDateTime(change.approved_at)}</Detail>
                            )}
                            {change.live_at && <Detail label="Live">{formatDateTime(change.live_at)}</Detail>}
                            <Detail label="Asked">{formatDateTime(change.created_at)}</Detail>
                        </dl>
                    </Panel>
                    {can_manage && deciding && (
                        <>
                            {change.status === 'quoted' && (
                                <p className="rounded-md bg-info/10 px-3 py-2 text-sm text-foreground">
                                    Waiting on the client to answer the quote. Taking it on with plan hours or sending a
                                    new quote withdraws this one.
                                </p>
                            )}
                            <PlanHoursForm change={change} plans={plans} />
                        </>
                    )}
                    {can_manage && (change.status === 'in_progress' || change.status === 'review') && (
                        <PreviewForm change={change} />
                    )}
                    {can_manage && change.status === 'approved' && <LiveForm change={change} />}
                    {can_manage && working && can_log_time && <TimeForm change={change} today={today} />}
                    {can_manage && working && change.billing === 'hours' && plans.length > 0 && (
                        <Panel title="Plan hours">
                            <PlanHoursList plans={plans} />
                        </Panel>
                    )}
                    {can_manage && open && (
                        <Panel>
                            <CancelForm change={change} />
                        </Panel>
                    )}
                    {errors.hours && <p className="text-sm text-destructive">{errors.hours}</p>}
                </div>
            </div>
        </AppLayout>
    );
}
