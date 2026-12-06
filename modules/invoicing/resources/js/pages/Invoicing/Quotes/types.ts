export interface Quote {
    id: number;
    client_id: number;
    number: string;
    status: 'sent' | 'accepted' | 'declined' | 'withdrawn';
    issued_on: string;
    expires_on: string;
    due_days: number;
    notes: string | null;
    total: string;
    answered_at: string | null;
    invoice_id: number | null;
    answer_url: string | null;
    client?: { id: number; name: string };
}

export function isExpired(quote: Quote, today: string): boolean {
    return quote.status === 'sent' && quote.expires_on < today;
}
