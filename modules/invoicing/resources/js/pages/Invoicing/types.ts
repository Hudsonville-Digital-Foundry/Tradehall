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
    pdf_url: string | null;
    voided_at: string | null;
    void_reason: string | null;
    client?: { id: number; name: string };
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
