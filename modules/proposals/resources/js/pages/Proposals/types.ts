export interface Proposal {
    id: number;
    client_id: number;
    number: string;
    title: string;
    body: string;
    status: 'draft' | 'sent' | 'accepted' | 'declined' | 'withdrawn';
    expires_on: string;
    due_days: number;
    total: string;
    contract_id: number | null;
    quote_id: number | null;
    invoice_id: number | null;
    sent_at: string | null;
    viewed_at: string | null;
    answered_at: string | null;
    accepted_name: string | null;
    accepted_ip: string | null;
    decline_reason: string | null;
    client?: { id: number; name: string };
}

export interface ProposalLine {
    id: number;
    description: string;
    quantity: string;
    unit_price: string;
    amount: string;
}

export function isExpired(proposal: Proposal, today: string): boolean {
    return proposal.status === 'sent' && proposal.expires_on < today;
}
