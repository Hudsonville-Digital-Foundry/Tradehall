import { Badge } from '@/components/ui';
import { formatDate } from '@/lib/format';

export type Kind =
    | 'workstation'
    | 'laptop'
    | 'server'
    | 'network'
    | 'printer'
    | 'phone'
    | 'tablet'
    | 'camera'
    | 'other';
export type Status = 'in_use' | 'spare' | 'retired';

export interface AssetRow {
    id: number;
    client_id?: number;
    client?: { id: number; name: string } | null;
    site_id: number | null;
    site: string | null;
    name: string;
    kind: Kind;
    status: Status;
    manufacturer: string | null;
    model: string | null;
    serial: string | null;
    assigned_to: string | null;
    purchased_on: string | null;
    warranty_ends_on: string | null;
    warranty_days_left: number | null;
    ip_address?: string | null;
    portal_visible?: boolean;
}

export interface SiteRow {
    id: number;
    client_id: number;
    name: string;
    address: string | null;
    notes: string | null;
    assets: number;
}

export const kindLabels: Record<Kind, string> = {
    workstation: 'Workstation',
    laptop: 'Laptop',
    server: 'Server',
    network: 'Network',
    printer: 'Printer',
    phone: 'Phone',
    tablet: 'Tablet',
    camera: 'Camera',
    other: 'Other',
};

export const statusLabels: Record<Status, string> = { in_use: 'In use', spare: 'Spare', retired: 'Retired' };

/** Manufacturer and model on one line, when known. */
export function makeModel(asset: { manufacturer: string | null; model: string | null }): string {
    return [asset.manufacturer, asset.model].filter(Boolean).join(' ');
}

/** The warranty end date, flagged when it's within 30 days or past. */
export function WarrantyCell({ asset }: { asset: AssetRow }) {
    if (!asset.warranty_ends_on) {
        return <span className="text-muted-foreground">–</span>;
    }
    const left = asset.warranty_days_left ?? 0;
    if (asset.status !== 'retired' && left < 0) {
        return <Badge tone="bad">Ended {formatDate(asset.warranty_ends_on)}</Badge>;
    }

    return (
        <span className={asset.status !== 'retired' && left <= 30 ? 'text-warning' : 'text-foreground'}>
            {formatDate(asset.warranty_ends_on)}
        </span>
    );
}
