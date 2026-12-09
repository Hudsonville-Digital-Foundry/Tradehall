import { router } from '@inertiajs/react';
import { Mail, Phone } from 'lucide-react';

import Markdown from '@/components/Markdown';
import { Badge, Button } from '@/components/ui';
import type { ClientContact, DeliveryStatus } from '@/types';

const problems: Record<string, string> = {
    bounced: 'Bounced',
    blocked: 'Blocked',
    dropped: 'Not sent',
    failed: 'Failed',
    undelivered: 'Undelivered',
    deferred: 'Delayed',
};

/** A short note on an address that stopped taking messages or whose last one didn't arrive. */
function DeliveryNote({ status, kind }: { status?: DeliveryStatus | null; kind: 'Email' | 'Texts' }) {
    if (!status) {
        return null;
    }
    const day = (at: string | null) =>
        at
            ? new Date(at).toLocaleDateString(undefined, {
                  month: 'short',
                  day: 'numeric',
              })
            : '';

    if (!status.subscribed) {
        return (
            <Badge variant="destructive" title={status.last_detail ?? undefined}>
                {kind} off: {status.reason ?? 'unsubscribed'}
                {status.changed_at && ` ${day(status.changed_at)}`}
            </Badge>
        );
    }
    if (status.last_status && problems[status.last_status]) {
        return (
            <Badge variant="warning" title={status.last_detail ?? undefined}>
                {kind}: {problems[status.last_status].toLowerCase()} {day(status.last_status_at)}
            </Badge>
        );
    }
    if (status.last_status === 'delivered') {
        return (
            <span className="text-xs text-muted-foreground">
                {kind} delivered {day(status.last_status_at)}
            </span>
        );
    }

    return null;
}

/** A client's people, as cards that read the same on a phone as on a desk. */
export default function ContactList({
    contacts,
    empty,
    onEdit,
    canInvite,
    onViewAs,
}: {
    contacts: ClientContact[];
    empty: string;
    onEdit?: (contact: ClientContact) => void;
    canInvite?: boolean;
    /** Offers to show the portal as each contact who has a login. */
    onViewAs?: (contact: ClientContact) => void;
}) {
    if (contacts.length === 0) {
        return <p className="py-4 text-center text-sm text-muted-foreground">{empty}</p>;
    }

    return (
        <ul className="divide-y divide-border">
            {contacts.map((contact) => (
                <li key={contact.id} className="flex flex-wrap items-start gap-x-4 gap-y-2 py-3 first:pt-0 last:pb-0">
                    <div className="min-w-0 flex-1 basis-56">
                        <div className="flex flex-wrap items-center gap-1.5">
                            <span className="font-medium text-foreground">{contact.name}</span>
                            {contact.title && <span className="text-sm text-muted-foreground">{contact.title}</span>}
                        </div>
                        <div className="mt-1 flex flex-wrap gap-1">
                            {contact.is_primary && <Badge variant="info">Primary</Badge>}
                            {contact.is_billing && <Badge variant="secondary">Billing</Badge>}
                            {contact.portal === 'active' && <Badge variant="success">Portal</Badge>}
                            {contact.portal === 'invited' && <Badge variant="warning">Portal invite sent</Badge>}
                        </div>
                        <div className="mt-2 flex flex-col gap-1 text-sm sm:flex-row sm:flex-wrap sm:gap-x-4">
                            {contact.email && (
                                <a
                                    href={`mailto:${contact.email}`}
                                    className="inline-flex min-w-0 items-center gap-1.5 text-primary hover:underline"
                                >
                                    <Mail className="size-3.5 shrink-0" />
                                    <span className="truncate">{contact.email}</span>
                                </a>
                            )}
                            {contact.phone && (
                                <a
                                    href={`tel:${contact.phone}`}
                                    className="inline-flex items-center gap-1.5 text-primary hover:underline"
                                >
                                    <Phone className="size-3.5 shrink-0" />
                                    {contact.phone}
                                </a>
                            )}
                        </div>
                        {(contact.email_status || contact.text_status) && (
                            <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1">
                                <DeliveryNote status={contact.email_status} kind="Email" />
                                <DeliveryNote status={contact.text_status} kind="Texts" />
                            </div>
                        )}
                        {contact.notes_html && (
                            <Markdown html={contact.notes_html} className="mt-1 text-muted-foreground" />
                        )}
                    </div>
                    {(onEdit || (onViewAs && contact.user_id && contact.portal !== 'off')) && (
                        <div className="flex gap-2">
                            {onViewAs && contact.user_id && contact.portal !== 'off' && (
                                <Button variant="ghost" size="sm" onClick={() => onViewAs(contact)}>
                                    View as
                                </Button>
                            )}
                            {canInvite && contact.portal === 'invited' && (
                                <Button
                                    variant="ghost"
                                    size="sm"
                                    onClick={() =>
                                        router.post(
                                            `/clients/${contact.client_id}/contacts/${contact.id}/invitation`,
                                            {},
                                            { preserveScroll: true },
                                        )
                                    }
                                >
                                    Resend invite
                                </Button>
                            )}
                            {onEdit && (
                                <Button variant="outline" size="sm" onClick={() => onEdit(contact)}>
                                    Edit
                                </Button>
                            )}
                        </div>
                    )}
                </li>
            ))}
        </ul>
    );
}
