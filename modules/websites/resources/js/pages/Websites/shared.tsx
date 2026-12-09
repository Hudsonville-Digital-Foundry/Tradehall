import { Badge } from '@/components/ui';
import { formatDate } from '@/lib/format';

export type Status = 'unknown' | 'up' | 'down' | 'paused';

export interface WebsiteRow {
    id: number;
    client_id: number;
    client?: { id: number; name: string } | null;
    name: string;
    url: string;
    host: string | null;
    stack: string | null;
    monitored: boolean;
    portal_visible: boolean;
    status: Status;
    last_checked_at: string | null;
    last_status_code: number | null;
    last_response_ms: number | null;
    last_error: string | null;
    down_since: string | null;
    cert_expires_at: string | null;
    cert_issuer: string | null;
    cert_error: string | null;
    uptime_30d: number | null;
    cert_days_left: number | null;
}

export const statusLabels: Record<Status, string> = {
    up: 'Up',
    down: 'Down',
    unknown: 'Not checked yet',
    paused: 'Checks off',
};

export function StatusBadge({ status }: { status: Status }) {
    const tone = { up: 'good', down: 'bad', unknown: 'neutral', paused: 'neutral' } as const;

    return <Badge tone={tone[status]}>{statusLabels[status]}</Badge>;
}

/** "99.95%", or a dash before there's anything to measure. */
export function uptimeLabel(uptime: number | null): string {
    if (uptime === null) {
        return '–';
    }
    if (uptime >= 99.995) {
        return '100%';
    }

    return `${uptime.toFixed(2)}%`;
}

/** The certificate's expiry, flagged when it's close, expired, or fails to verify. */
export function CertificateCell({ website }: { website: WebsiteRow }) {
    if (!website.cert_expires_at) {
        return (
            <span className="text-muted-foreground">
                {website.url.startsWith('https://') ? 'Not read yet' : 'No HTTPS'}
            </span>
        );
    }
    const left = website.cert_days_left ?? 0;
    const tone = website.cert_error || left < 7 ? 'text-destructive' : left <= 14 ? 'text-warning' : 'text-foreground';

    return (
        <div>
            <div className={tone}>{left < 0 ? 'Expired' : formatDate(website.cert_expires_at)}</div>
            {website.cert_error && <div className="text-xs text-destructive">{website.cert_error}</div>}
        </div>
    );
}

export function hostLabel(website: { host: string | null; stack: string | null }): string {
    return [website.stack, website.host].filter(Boolean).join(' on ');
}
