export interface Contract {
    id: number;
    client_id: number;
    number: string;
    title: string;
    body: string;
    status: 'draft' | 'sent' | 'signed' | 'declined' | 'withdrawn';
    sent_at: string | null;
    viewed_at: string | null;
    signed_at: string | null;
    signer_name: string | null;
    signer_email: string | null;
    signer_ip: string | null;
    signer_user_agent: string | null;
    document_hash: string | null;
    declined_at: string | null;
    decline_reason: string | null;
    created_at: string;
    client?: { id: number; name: string };
}

export interface ContractTemplate {
    id: number;
    name: string;
    body: string;
    updated_at: string;
}
