import type { ReplyChannel } from '@/types';

export type Status = 'open' | 'waiting' | 'closed';
export type Priority = 'low' | 'normal' | 'high' | 'urgent';

export interface Ticket {
    id: number;
    client_id: number;
    subject: string;
    status: Status;
    priority: Priority;
    assignee_id: number | null;
    /** How replies reach the client. A ticket stays on the channel it came in on. */
    channel: ReplyChannel;
    /** A switch the client seemed to ask for in a longer message, waiting for staff. */
    channel_request: ReplyChannel | null;
    last_reply_at: string | null;
    created_at: string;
    updated_at: string;
    client?: { id: number; name: string };
}

export interface Reply {
    id: number;
    body: string;
    /** A staff member's body, rendered from Markdown. Clients' replies stay plain text. */
    body_html?: string;
    internal: boolean;
    created_at: string;
    user: { id: number; name: string; client_id: number | null };
    attachments?: Attachment[];
}

export interface Attachment {
    id: number;
    name: string;
    content_type: string;
    size: number;
}

export const statusLabels: Record<Status, string> = {
    open: 'Waiting on us',
    waiting: 'Waiting on client',
    closed: 'Closed',
};

export const priorities: Priority[] = ['low', 'normal', 'high', 'urgent'];

export interface TextRecipient {
    name: string;
    phone: string;
    formatted: string;
    opted_out: boolean;
}

/** Who a staff reply goes to, and how. channel differs from the ticket's when nobody can be reached on that one. */
export interface Reach {
    channel: ReplyChannel;
    emails: { name: string; address: string }[] | null;
    texts: TextRecipient[] | null;
    note: string;
}

export const channelLabels: Record<ReplyChannel, string> = {
    email: 'Email',
    text: 'Text message',
};
