const money = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' });

export function formatMoney(value: string | number): string {
    return money.format(Number(value));
}

export function formatDate(value: string): string {
    const date = value.length === 10 ? new Date(`${value}T00:00:00`) : new Date(value);

    return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
}

export function formatDateTime(value: string): string {
    return new Date(value).toLocaleString('en-US', {
        month: 'short',
        day: 'numeric',
        hour: 'numeric',
        minute: '2-digit',
    });
}

export function titleCase(value: string): string {
    return value.charAt(0).toUpperCase() + value.slice(1);
}

/** A status key as people read it: "needs_approval" becomes "Needs approval". */
export function statusLabel(value: string): string {
    return titleCase(value.replaceAll('_', ' '));
}
