export interface Invoice {
    id: number;
    client_id: number;
    number: string;
    status: 'open' | 'paid' | 'void';
    issued_on: string;
    due_on: string;
    notes: string | null;
    total: string;
    paid_at: string | null;
    tax: string;
    amount_paid: string;
    pdf_url: string | null;
    voided_at: string | null;
    void_reason: string | null;
    client?: { id: number; name: string };
}

export type PaymentMethod = 'check' | 'cash' | 'bank_transfer' | 'other' | 'online';

/** A payment against an invoice. Staff pages get memo and recorded_by; the portal never does. */
export interface Payment {
    id: number;
    amount: string;
    method: PaymentMethod;
    reference: string | null;
    paid_on: string;
    memo?: string | null;
    recorded_by?: string | null;
}

export const methodLabels: Record<PaymentMethod, string> = {
    check: 'Check',
    cash: 'Cash',
    bank_transfer: 'ACH or bank transfer',
    other: 'Other',
    online: 'Online',
};

export function isPartlyPaid(invoice: Invoice): boolean {
    return invoice.status === 'open' && Number(invoice.amount_paid ?? 0) > 0;
}

export interface InvoiceLine {
    id: number;
    description: string;
    quantity: string;
    unit_price: string;
    amount: string;
}

export function documentLink(invoice: Invoice): { href: string; label: string } {
    return invoice.pdf_url
        ? { href: invoice.pdf_url, label: 'Download PDF' }
        : { href: `/invoices/${invoice.id}/print`, label: 'Print or download' };
}

export function isOverdue(invoice: Invoice): boolean {
    return invoice.status === 'open' && new Date(`${invoice.due_on}T23:59:59`) < new Date();
}
