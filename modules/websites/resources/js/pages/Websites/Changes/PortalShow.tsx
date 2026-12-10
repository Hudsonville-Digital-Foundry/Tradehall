import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import Markdown from '@/components/Markdown';
import { Button, ButtonLink, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';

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
    quote: QuoteSummary | null;
    plans: PlanHours[] | null;
}

/** What happens next, in plain words, for the change's status. */
function NextStep({ change, quote }: { change: ChangeDetail; quote: QuoteSummary | null }) {
    const box = 'rounded-md bg-info/10 px-3 py-2 text-sm text-foreground';
    switch (change.status) {
        case 'requested':
            return <p className={box}>We've got your request and will be in touch shortly.</p>;
        case 'quoted':
            return (
                <div className={`${box} flex flex-wrap items-center justify-between gap-3`}>
                    <span>
                        This change needs a quote
                        {quote && <> of {formatMoney(quote.total)}</>}. Accept it to get us started.
                    </span>
                    {quote && <ButtonLink href={`/portal/quotes/${quote.id}`}>View the quote</ButtonLink>}
                </div>
            );
        case 'in_progress':
            return (
                <p className={box}>We're working on it. You'll get a preview to approve before anything goes live.</p>
            );
        case 'approved':
            return <p className={box}>Thanks for approving. We'll let you know as soon as it's live.</p>;
        case 'live':
            return <p className={box}>This change is live.</p>;
        case 'declined':
            return <p className={box}>You declined the quote. Reply below if you'd like to talk it over.</p>;
        default:
            return null;
    }
}

function Review({ change }: { change: ChangeDetail }) {
    const approve = useForm({ note: '' });
    const revise = useForm({ body: '' });
    const errors = { ...approve.errors, ...revise.errors } as Record<string, string | undefined>;

    function submitApproval(event: FormEvent) {
        event.preventDefault();
        approve.transform((data) => ({
            note: data.note.trim() === '' ? null : data.note,
        }));
        approve.post(`/portal/website-changes/${change.id}/approve`, {
            preserveScroll: true,
        });
    }
    function submitRevisions(event: FormEvent) {
        event.preventDefault();
        revise.post(`/portal/website-changes/${change.id}/revisions`, {
            preserveScroll: true,
        });
    }

    return (
        <Panel
            title="Ready for your review"
            description="Have a look at the preview. Nothing changes on your live site until you approve it."
        >
            <div className="space-y-5">
                {change.preview_url && (
                    <a
                        href={change.preview_url}
                        target="_blank"
                        rel="noreferrer"
                        className="block rounded-md border border-border px-3 py-2 text-sm break-all text-primary hover:underline"
                    >
                        Open the preview: {change.preview_url}
                    </a>
                )}
                <form onSubmit={submitApproval} className="space-y-3">
                    <Field label="Anything to add? (optional)" error={errors.note ?? errors.approve}>
                        <input
                            value={approve.data.note}
                            onChange={(e) => approve.setData('note', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                    <Button type="submit" disabled={approve.processing}>
                        Approve
                    </Button>
                </form>
                <form onSubmit={submitRevisions} className="space-y-3 border-t border-border pt-4">
                    <Field label="Or tell us what to change" error={errors.body}>
                        <textarea
                            rows={3}
                            value={revise.data.body}
                            onChange={(e) => revise.setData('body', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                    <Button type="submit" variant="outline" disabled={revise.processing}>
                        Ask for changes
                    </Button>
                </form>
            </div>
        </Panel>
    );
}

export default function PortalChange({ change, history, quote, plans }: Props) {
    const comment = useForm({ body: '' });
    const cancel = useForm({ note: '' });
    const open = change.status !== 'live' && change.status !== 'cancelled';

    function submitComment(event: FormEvent) {
        event.preventDefault();
        comment.post(`/portal/website-changes/${change.id}/comments`, {
            preserveScroll: true,
            onSuccess: () => comment.reset(),
        });
    }
    function submitCancel(event: FormEvent) {
        event.preventDefault();
        if (!window.confirm('Call off this request?')) {
            return;
        }
        cancel.post(`/portal/website-changes/${change.id}/cancel`, {
            preserveScroll: true,
        });
    }

    return (
        <AppLayout title={change.title}>
            <PageHeader
                title={change.title}
                description={
                    <>
                        <Link href="/portal/website-changes" className="hover:underline">
                            Website changes
                        </Link>
                        {change.website && <> · {change.website.name}</>}
                    </>
                }
                actions={<ChangeBadge status={change.status} forClient />}
            />
            <div className="max-w-3xl space-y-6">
                {change.status === 'review' ? <Review change={change} /> : <NextStep change={change} quote={quote} />}
                {change.billing === 'hours' && (
                    <Panel title="Covered by your plan">
                        <p className="mb-3 text-sm text-muted-foreground">
                            {change.estimate_hours
                                ? `We expect this to take about ${hours(change.estimate_hours)}`
                                : 'This is billed as time'}
                            {Number(change.hours_logged) > 0 &&
                                `, and we've spent ${hours(change.hours_logged)} so far`}
                            . Your plan's included hours cover it first.
                        </p>
                        {plans && plans.length > 0 && <PlanHoursList plans={plans} />}
                    </Panel>
                )}
                <Panel title="Your request">
                    <Markdown html={change.details_html} />
                </Panel>
                <Panel title="History">
                    <History entries={history} forClient />
                </Panel>
                {open && (
                    <Panel title="Reply">
                        <form onSubmit={submitComment} className="space-y-3">
                            <Field label="Message" error={comment.errors.body}>
                                <textarea
                                    rows={3}
                                    value={comment.data.body}
                                    onChange={(e) => comment.setData('body', e.target.value)}
                                    className={inputClass}
                                />
                            </Field>
                            <Button type="submit" disabled={comment.processing}>
                                Send
                            </Button>
                        </form>
                    </Panel>
                )}
                {change.client_may_cancel && (
                    <form onSubmit={submitCancel} className="flex flex-wrap items-end gap-3">
                        <Field
                            label="No longer needed?"
                            error={cancel.errors.note ?? (cancel.errors as Record<string, string>).cancel}
                        >
                            <input
                                value={cancel.data.note}
                                onChange={(e) => cancel.setData('note', e.target.value)}
                                placeholder="Reason (optional)"
                                className={inputClass}
                            />
                        </Field>
                        <Button type="submit" variant="outline" disabled={cancel.processing}>
                            Cancel request
                        </Button>
                    </form>
                )}
            </div>
        </AppLayout>
    );
}
