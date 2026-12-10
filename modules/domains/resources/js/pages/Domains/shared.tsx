import { Badge } from '@/components/ui';
import { formatDate } from '@/lib/format';

export interface DomainRow {
    id: number;
    name: string;
    registrar: 'cloudflare' | 'namecheap' | 'other';
    status: string | null;
    expires_on: string | null;
    days_left: number | null;
    auto_renew: boolean | null;
    locked: boolean | null;
    zone_status: string | null;
    name_servers: string[];
    account_name: string | null;
    missing_since: string | null;
    excluded_at: string | null;
    portal_visible: boolean;
    client: { id: number; name: string } | null;
}

export interface DnsRecord {
    type: string;
    name: string;
    content: string | null;
    proxied: boolean;
    ttl?: number;
}

export const sectionLabels: Record<string, { label: string; detail: string }> = {
    registration: { label: 'Registration', detail: 'Expiry date, auto-renew, status, and registrant.' },
    security: { label: 'Security', detail: 'Transfer lock, WHOIS privacy, SSL mode, and DNSSEC.' },
    nameservers: { label: 'Nameservers', detail: 'Where the domain points for DNS.' },
    dns: { label: 'DNS records', detail: 'Record names and values. TXT values stay hidden.' },
};

export function plural(n: number, word: string) {
    return `${n} ${word}${Math.abs(n) === 1 ? '' : 's'}`;
}

/** The expiry date with how soon it is, coloured by urgency. */
export function ExpiryBadge({ days_left, auto_renew }: { days_left: number | null; auto_renew: boolean | null }) {
    if (days_left === null) {
        return <Badge variant="outline">Unknown</Badge>;
    }
    if (days_left < 0) {
        return <Badge variant="destructive">Expired</Badge>;
    }
    if (days_left <= 30) {
        return <Badge variant={auto_renew ? 'info' : 'warning'}>{plural(days_left, 'day')} left</Badge>;
    }

    return <Badge variant="secondary">{plural(days_left, 'day')}</Badge>;
}

export function RenewBadge({ auto_renew, registrar }: { auto_renew: boolean | null; registrar?: string }) {
    if (auto_renew === null || registrar === 'other') {
        return <Badge variant="outline">Elsewhere</Badge>;
    }

    return auto_renew ? <Badge variant="success">Auto-renews</Badge> : <Badge variant="warning">Manual</Badge>;
}

export function expires(value: string | null) {
    return value ? formatDate(value) : 'Not known';
}

export function yesNo(value: boolean | null, yes: string, no: string) {
    if (value === null) return 'Not known';
    return value ? yes : no;
}

export function titleOf(value: string | null) {
    if (!value) return 'Not known';
    return value.replace(/_/g, ' ').replace(/^\w/, (c) => c.toUpperCase());
}

export const sslLabels: Record<string, string> = {
    off: 'Off',
    flexible: 'Flexible',
    full: 'Full',
    strict: 'Full (strict)',
};

export function DnsTable({ records }: { records: DnsRecord[] }) {
    return (
        <div className="-mx-4 overflow-x-auto px-4">
            <table className="w-full text-sm">
                <thead>
                    <tr className="border-b text-left text-xs text-muted-foreground">
                        <th className="px-2 py-2 font-medium">Type</th>
                        <th className="px-2 py-2 font-medium">Name</th>
                        <th className="px-2 py-2 font-medium">Value</th>
                        <th className="px-2 py-2 font-medium max-sm:hidden">Proxied</th>
                    </tr>
                </thead>
                <tbody className="[&>tr]:border-b [&>tr:last-child]:border-0">
                    {records.map((record, i) => (
                        <tr key={i}>
                            <td className="px-2 py-2 align-top font-mono text-xs">{record.type}</td>
                            <td className="px-2 py-2 align-top break-all">{record.name}</td>
                            <td className="max-w-[18rem] px-2 py-2 align-top font-mono text-xs break-all text-muted-foreground">
                                {record.content ?? <span className="italic">Hidden</span>}
                            </td>
                            <td className="px-2 py-2 align-top max-sm:hidden">{record.proxied ? 'Yes' : 'No'}</td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    );
}

/** A label and value pair in a details grid. */
export function Detail({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-0.5 text-sm text-foreground">{children}</dd>
        </div>
    );
}
