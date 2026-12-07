import { useState } from 'react';

import { Code, Notice } from '@/components/SettingsParts';
import { ButtonLink, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';
import { cn } from '@/lib/utils';

import { HeldNotice, type Status, StatusBadge } from './shared';

interface Email {
    id: number;
    status: Status;
    error: string | null;
    mailer: string;
    from: string;
    to: string;
    cc: string;
    bcc: string;
    reply_to: string;
    subject: string;
    text: string | null;
    attachments: { name: string; content_type: string }[];
    private: boolean;
    created_at: string;
}

const mailers: Record<string, string> = {
    log: 'The log',
    smtp: 'SMTP',
    sendgrid: "SendGrid's API",
};

export default function SentEmailShow({ email, has_html, held }: { email: Email; has_html: boolean; held: boolean }) {
    const [view, setView] = useState<'html' | 'text'>(has_html ? 'html' : 'text');
    const details: [string, string][] = [
        ['From', email.from],
        ['To', email.to],
        ['Cc', email.cc],
        ['Bcc', email.bcc],
        ['Reply to', email.reply_to],
        ['When', formatDateTime(email.created_at)],
        ['Through', mailers[email.mailer] ?? email.mailer],
    ];

    return (
        <SettingsLayout
            title={email.subject || '(no subject)'}
            actions={
                <ButtonLink variant="outline" href="/settings/sent-email">
                    All sent email
                </ButtonLink>
            }
        >
            {held && <HeldNotice />}
            <div className="space-y-4">
                <Panel>
                    <dl className="grid gap-x-4 gap-y-2 text-sm sm:grid-cols-[8rem_1fr]">
                        <dt className="text-muted-foreground">Status</dt>
                        <dd>
                            <StatusBadge status={email.status} />
                        </dd>
                        {details
                            .filter(([, value]) => value)
                            .map(([label, value]) => (
                                <div key={label} className="contents">
                                    <dt className="text-muted-foreground">{label}</dt>
                                    <dd className="min-w-0 [overflow-wrap:anywhere] text-foreground">{value}</dd>
                                </div>
                            ))}
                        {email.attachments.length > 0 && (
                            <>
                                <dt className="text-muted-foreground">Attachments</dt>
                                <dd className="flex flex-wrap gap-1">
                                    {email.attachments.map((attachment) => (
                                        <Code key={attachment.name}>{attachment.name}</Code>
                                    ))}
                                </dd>
                            </>
                        )}
                    </dl>
                    {email.error && (
                        <div className="mt-4">
                            <Notice tone="error">{email.error}</Notice>
                        </div>
                    )}
                </Panel>
                {email.private ? (
                    <Notice>
                        This email holds a link that signs someone in, so Tradehall keeps its subject and recipients but
                        not what it said.
                    </Notice>
                ) : (
                    <Panel
                        title="Preview"
                        actions={
                            has_html &&
                            email.text && (
                                <div className="flex gap-1 rounded-lg bg-muted p-1">
                                    {(['html', 'text'] as const).map((option) => (
                                        <button
                                            key={option}
                                            type="button"
                                            aria-pressed={view === option}
                                            onClick={() => setView(option)}
                                            className={cn(
                                                'rounded-md px-3 py-1 text-sm font-medium text-muted-foreground',
                                                view === option && 'bg-background text-foreground shadow-sm',
                                            )}
                                        >
                                            {option === 'html' ? 'Formatted' : 'Plain text'}
                                        </button>
                                    ))}
                                </div>
                            )
                        }
                    >
                        {view === 'html' && has_html ? (
                            <iframe
                                title="Email preview"
                                src={`/settings/sent-email/${email.id}/html`}
                                sandbox="allow-popups allow-popups-to-escape-sandbox"
                                className="h-[70vh] w-full rounded-md border border-border bg-white"
                            />
                        ) : (
                            <pre className="text-sm whitespace-pre-wrap text-foreground [overflow-wrap:anywhere]">
                                {email.text || 'This email had no body.'}
                            </pre>
                        )}
                    </Panel>
                )}
            </div>
        </SettingsLayout>
    );
}
