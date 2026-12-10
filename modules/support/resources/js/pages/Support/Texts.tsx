import { Link, router } from '@inertiajs/react';

import { Badge, Button, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import AssignToContact, { type AssignClient } from './AssignToContact';

type Outcome = '' | 'opened' | 'replied' | 'ignored' | 'rejected' | 'triage' | 'conversation';
type Status = 'received' | 'queued' | 'sent' | 'delivered' | 'failed' | 'undelivered';

interface Text {
    id: number;
    direction: 'in' | 'out';
    phone: string;
    formatted_phone: string;
    body: string;
    media_count: number;
    status: Status;
    outcome: Outcome;
    detail: string;
    ticket_id: number | null;
    created_at: string;
    contact?: { id: number; name: string; client_id: number } | null;
    user?: { id: number; name: string } | null;
}

interface Props {
    waiting: Text[];
    replies: Text[];
    texts: Text[];
    clients: AssignClient[];
    ready: boolean;
    number: string;
    can_set_up: boolean;
}

const outcomes: Record<
    Exclude<Outcome, ''>,
    {
        label: string;
        variant: 'success' | 'secondary' | 'destructive' | 'warning';
    }
> = {
    opened: { label: 'New ticket', variant: 'success' },
    replied: { label: 'Reply', variant: 'success' },
    ignored: { label: 'Ignored', variant: 'secondary' },
    rejected: { label: 'Turned away', variant: 'destructive' },
    triage: { label: 'Needs a client', variant: 'warning' },
    conversation: { label: 'Reply to a text', variant: 'secondary' },
};

const statuses: Record<Status, { label: string; variant: 'success' | 'secondary' | 'destructive' }> = {
    received: { label: 'Received', variant: 'secondary' },
    queued: { label: 'Sending', variant: 'secondary' },
    sent: { label: 'Sent', variant: 'secondary' },
    delivered: { label: 'Delivered', variant: 'success' },
    failed: { label: 'Not sent', variant: 'destructive' },
    undelivered: { label: 'Not delivered', variant: 'destructive' },
};

export function BlockButton({ phone }: { phone: string }) {
    return (
        <Button
            type="button"
            variant="ghost"
            size="sm"
            className="text-destructive"
            onClick={() => {
                if (window.confirm('Block this number? Its calls are refused and its texts set aside.')) {
                    router.post('/support/blocked-numbers', { phone }, { preserveScroll: true });
                }
            }}
        >
            Block number
        </Button>
    );
}

function who(text: Text) {
    if (text.direction === 'out') {
        return text.user
            ? `${text.user.name} to ${text.formatted_phone}`
            : `Automatic reply to ${text.formatted_phone}`;
    }
    return text.contact ? `${text.contact.name}, ${text.formatted_phone}` : text.formatted_phone;
}

export default function Texts({ waiting, replies, texts, clients, ready, number, can_set_up }: Props) {
    return (
        <AppLayout title="Texts">
            <PageHeader
                title="Texts"
                description={
                    ready
                        ? `Texts to and from ${number || 'your Twilio number'}. Texts from known contacts go straight to tickets.`
                        : 'Text messaging is off until a Twilio account is set up.'
                }
                actions={
                    can_set_up && (
                        <ButtonLink href="/settings/integrations#twilio" variant="outline">
                            Settings
                        </ButtonLink>
                    )
                }
            />
            <div className="space-y-6">
                {replies.length > 0 && (
                    <Panel
                        title="Unread replies"
                        description="Answers to texts sent from a client's Texts tab. Open the client to read and reply."
                    >
                        <ul className="divide-y divide-border">
                            {replies.map((text) => (
                                <li key={text.id} className="flex flex-wrap items-baseline justify-between gap-2 py-3">
                                    <span className="text-sm text-foreground">
                                        <span className="font-medium">{who(text)}</span>: {text.body || '(photo)'}
                                    </span>
                                    {text.contact && (
                                        <Link
                                            href={`/clients/${text.contact.client_id}/texts`}
                                            className="text-sm text-primary underline"
                                        >
                                            Open
                                        </Link>
                                    )}
                                </li>
                            ))}
                        </ul>
                    </Panel>
                )}
                {waiting.length > 0 && (
                    <Panel
                        title="Needs a client"
                        description="These came from numbers no contact has. Say who sent each one and it becomes a ticket, along with any later texts from the same number."
                    >
                        <ul className="divide-y divide-border">
                            {waiting.map((text) => (
                                <li key={text.id} className="space-y-3 py-4 first:pt-0 last:pb-0">
                                    <div className="flex flex-wrap items-baseline justify-between gap-2">
                                        <span className="font-medium text-foreground">{text.formatted_phone}</span>
                                        <span className="text-xs text-muted-foreground">
                                            {formatDateTime(text.created_at)}
                                        </span>
                                    </div>
                                    <p className="text-sm whitespace-pre-wrap text-foreground">
                                        {text.body || '(no text)'}
                                        {text.media_count > 0 && (
                                            <span className="ml-1 text-muted-foreground">
                                                + {text.media_count} photo
                                                {text.media_count === 1 ? '' : 's'}
                                            </span>
                                        )}
                                    </p>
                                    {text.detail && <p className="text-xs text-muted-foreground">{text.detail}</p>}
                                    <AssignToContact action={`/support/texts/${text.id}`} clients={clients} />
                                    <BlockButton phone={text.phone} />
                                </li>
                            ))}
                        </ul>
                    </Panel>
                )}
                <Panel title="Recent texts">
                    <Table headers={['Who', 'Text', 'Result', 'When']} hideOnPhones={[3, 4]} empty="No texts yet.">
                        {texts.map((text) => (
                            <tr key={text.id}>
                                <Cell>
                                    <span className="block text-xs text-muted-foreground">
                                        {text.direction === 'in' ? 'From' : 'To'}
                                    </span>
                                    <span className="text-foreground">{who(text)}</span>
                                </Cell>
                                <Cell>
                                    <span className="line-clamp-3 whitespace-pre-wrap">{text.body || '(photo)'}</span>
                                </Cell>
                                <Cell>
                                    {text.direction === 'in' && text.outcome ? (
                                        <Badge variant={outcomes[text.outcome].variant}>
                                            {outcomes[text.outcome].label}
                                        </Badge>
                                    ) : (
                                        <Badge variant={statuses[text.status].variant}>
                                            {statuses[text.status].label}
                                        </Badge>
                                    )}
                                    {text.ticket_id && (
                                        <Link
                                            href={`/tickets/${text.ticket_id}`}
                                            className="ml-2 text-sm text-muted-foreground underline"
                                        >
                                            #{text.ticket_id}
                                        </Link>
                                    )}
                                    {text.detail && (
                                        <span className="mt-1 block text-xs text-muted-foreground">{text.detail}</span>
                                    )}
                                </Cell>
                                <Cell className="whitespace-nowrap">{formatDateTime(text.created_at)}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
        </AppLayout>
    );
}
