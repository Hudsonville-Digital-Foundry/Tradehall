import { Link } from '@inertiajs/react';

import { Badge, Panel } from '@/components/ui';
import { formatDateTime } from '@/lib/format';
import type { EmailActivity, EmailTracking, TrackedEmail } from '@/types';

const problems: Record<string, { label: string; variant: 'destructive' | 'warning' }> = {
    bounced: { label: 'Bounced', variant: 'destructive' },
    dropped: { label: 'Not sent by SendGrid', variant: 'destructive' },
    blocked: { label: 'Blocked', variant: 'warning' },
    deferred: { label: 'Delayed', variant: 'warning' },
};

function plural(count: number, word: string) {
    return `${count} ${word}${count === 1 ? '' : 's'}`;
}

/** What became of one email: its delivery, then its first open and click. */
export function EmailStatus({ email, tracking }: { email: TrackedEmail; tracking: EmailTracking }) {
    const problem = problems[email.status];
    const people = email.opens - email.machine_opens;

    return (
        <div className="flex flex-wrap items-center gap-1.5">
            {problem ? (
                <Badge variant={problem.variant} title={email.status_detail ?? undefined}>
                    {problem.label}
                    {email.status_at && ` ${formatDateTime(email.status_at)}`}
                </Badge>
            ) : email.status === 'delivered' ? (
                <Badge variant="secondary">Delivered{email.status_at && ` ${formatDateTime(email.status_at)}`}</Badge>
            ) : (
                <Badge variant="secondary">Sent {formatDateTime(email.sent_at)}</Badge>
            )}
            {email.clicked_at && (
                <Badge
                    variant="success"
                    title={[plural(email.clicks, 'click'), email.last_url && `Last link: ${email.last_url}`]
                        .filter(Boolean)
                        .join('. ')}
                >
                    Clicked {formatDateTime(email.clicked_at)}
                </Badge>
            )}
            {email.opened_at &&
                (people > 0 ? (
                    <Badge
                        variant="info"
                        title={`${plural(email.opens, 'open')}, last ${formatDateTime(email.last_opened_at ?? email.opened_at)}`}
                    >
                        Opened {formatDateTime(email.opened_at)}
                    </Badge>
                ) : (
                    <Badge
                        variant="outline"
                        title="Apple Mail loads every email's images for privacy, whether or not anyone reads it, so this open may not be a person."
                    >
                        Opened by Apple Mail {formatDateTime(email.opened_at)}, maybe not read
                    </Badge>
                ))}
            {email.tracked && !email.opened_at && !email.clicked_at && !problem && (
                <span className="text-xs text-muted-foreground">Not opened yet</span>
            )}
            {!email.tracked && tracking.available && (tracking.opens || tracking.clicks) && (
                <span className="text-xs text-muted-foreground">Sent before tracking was on</span>
            )}
        </div>
    );
}

/** The emails about a record, with their delivery, opens, and clicks. */
export default function EmailActivityPanel({ activity, className }: { activity: EmailActivity; className?: string }) {
    const { tracking, emails } = activity;
    if (emails.length === 0) {
        return null;
    }
    const on = tracking.available && (tracking.opens || tracking.clicks);

    return (
        <Panel
            className={className}
            title="Emails"
            description={
                on ? (
                    'Opens are estimates: Apple Mail can open an email without anyone reading it, Gmail only reports the first open, and some mail filters click links to check them.'
                ) : (
                    <>
                        Opens and clicks aren't tracked.{' '}
                        <Link href="/settings/email#tracking" className="text-primary underline">
                            Settings &gt; Email
                        </Link>
                    </>
                )
            }
        >
            <ul className="divide-y">
                {emails.map((email) => (
                    <li
                        key={email.id}
                        className="flex flex-wrap items-center justify-between gap-2 py-2 first:pt-0 last:pb-0"
                    >
                        <div className="min-w-0">
                            <p className="truncate text-sm text-foreground">{email.recipient}</p>
                            <p className="truncate text-xs text-muted-foreground">{email.subject}</p>
                        </div>
                        <EmailStatus email={email} tracking={tracking} />
                    </li>
                ))}
            </ul>
        </Panel>
    );
}
