import Markdown from '@/components/Markdown';
import { Badge } from '@/components/ui';
import { formatDateTime } from '@/lib/format';

export type ChangeStatus =
    | 'requested'
    | 'quoted'
    | 'in_progress'
    | 'review'
    | 'approved'
    | 'live'
    | 'declined'
    | 'cancelled';

export interface ChangeRow {
    id: number;
    client_id: number;
    website_id: number;
    title: string;
    status: ChangeStatus;
    billing: 'hours' | 'quote' | null;
    estimate_hours: string | null;
    hours_logged: string;
    preview_url: string | null;
    created_at: string;
    updated_at: string;
    approved_at: string | null;
    live_at: string | null;
    client: { id: number; name: string } | null;
    website: { id: number; name: string; url: string } | null;
}

export interface ChangeDetail extends ChangeRow {
    details_html: string;
    client_may_cancel?: boolean;
}

export interface Entry {
    id: number;
    kind:
        | 'requested'
        | 'comment'
        | 'hours'
        | 'quoted'
        | 'quote_accepted'
        | 'quote_declined'
        | 'time'
        | 'preview'
        | 'revisions'
        | 'approved'
        | 'live'
        | 'cancelled';
    body_html: string;
    hours: string | null;
    preview_url: string | null;
    internal: boolean;
    created_at: string;
    author: { id: number; name: string; is_client: boolean } | null;
}

export interface PlanHours {
    id: number;
    name: string;
    included_hours: string;
    used_hours: string;
    left_hours: string;
}

export interface QuoteSummary {
    id: number;
    number: string;
    status: 'sent' | 'accepted' | 'declined' | 'withdrawn';
    total: string;
    expires_on: string;
    invoice_id: number | null;
}

/** Status labels for staff, and for the client in the portal where the next step reads differently. */
export const staffLabels: Record<ChangeStatus, string> = {
    requested: 'New',
    quoted: 'Quote sent',
    in_progress: 'In progress',
    review: 'Waiting on sign-off',
    approved: 'Approved',
    live: 'Live',
    declined: 'Quote declined',
    cancelled: 'Cancelled',
};

export const clientLabels: Record<ChangeStatus, string> = {
    requested: 'Received',
    quoted: 'Quote ready',
    in_progress: 'In progress',
    review: 'Ready for your review',
    approved: 'Approved',
    live: 'Live',
    declined: 'Quote declined',
    cancelled: 'Cancelled',
};

const tones: Record<ChangeStatus, 'neutral' | 'good' | 'warn' | 'bad'> = {
    requested: 'warn',
    quoted: 'neutral',
    in_progress: 'neutral',
    review: 'warn',
    approved: 'good',
    live: 'good',
    declined: 'bad',
    cancelled: 'neutral',
};

export function ChangeBadge({ status, forClient = false }: { status: ChangeStatus; forClient?: boolean }) {
    return <Badge tone={tones[status]}>{(forClient ? clientLabels : staffLabels)[status]}</Badge>;
}

/** "1.5" from "1.50", and "2" from "2.00". */
export function hours(value: string | null): string {
    if (value === null) {
        return '';
    }
    const n = Number(value);

    return `${n} ${n === 1 ? 'hour' : 'hours'}`;
}

function headline(entry: Entry, forClient: boolean): string {
    const who = entry.author?.name ?? (forClient ? 'We' : 'Someone');
    switch (entry.kind) {
        case 'requested':
            return `${who} asked for this change`;
        case 'comment':
            return entry.internal ? `${who} left an internal note` : `${who} commented`;
        case 'hours':
            return entry.hours ? `Taken on with plan hours, about ${hours(entry.hours)}` : 'Taken on with plan hours';
        case 'quoted':
            return 'Quote sent';
        case 'quote_accepted':
            return `${who} accepted the quote`;
        case 'quote_declined':
            return `${who} declined the quote`;
        case 'time':
            return `${who} logged ${hours(entry.hours)}`;
        case 'preview':
            return 'Preview shared for review';
        case 'revisions':
            return `${who} asked for revisions`;
        case 'approved':
            return `${who} approved the preview`;
        case 'live':
            return 'Went live';
        case 'cancelled':
            return `${who} cancelled the request`;
    }
}

/** The request's history, oldest first. */
export function History({ entries, forClient = false }: { entries: Entry[]; forClient?: boolean }) {
    return (
        <ol className="space-y-3">
            {entries.map((entry) => {
                const tone = entry.internal
                    ? 'border-warning/30 bg-warning/10'
                    : entry.author?.is_client
                      ? 'border-border bg-card'
                      : 'border-info/20 bg-info/10';

                return (
                    <li key={entry.id} className={`rounded-lg border p-3 ${tone}`}>
                        <div className="flex flex-wrap items-baseline justify-between gap-2 text-sm">
                            <span className="font-medium text-foreground">{headline(entry, forClient)}</span>
                            <span className="text-xs text-muted-foreground">{formatDateTime(entry.created_at)}</span>
                        </div>
                        {entry.preview_url && (
                            <a
                                href={entry.preview_url}
                                target="_blank"
                                rel="noreferrer"
                                className="mt-1 block text-sm break-all text-primary hover:underline"
                            >
                                {entry.preview_url}
                            </a>
                        )}
                        {entry.body_html && (
                            <div className="mt-2">
                                <Markdown html={entry.body_html} />
                            </div>
                        )}
                    </li>
                );
            })}
        </ol>
    );
}

/** Each agreement's included hours this month and what's left of them. */
export function PlanHoursList({ plans }: { plans: PlanHours[] }) {
    return (
        <ul className="space-y-2 text-sm">
            {plans.map((plan) => (
                <li key={plan.id} className="flex flex-wrap items-baseline justify-between gap-2">
                    <span className="text-foreground">{plan.name}</span>
                    <span className="text-muted-foreground">
                        {Number(plan.used_hours)} of {hours(plan.included_hours)} used this month,{' '}
                        <span className={Number(plan.left_hours) > 0 ? 'text-foreground' : 'text-destructive'}>
                            {hours(plan.left_hours)} left
                        </span>
                    </span>
                </li>
            ))}
        </ul>
    );
}
