import { usePage } from '@inertiajs/react';

import type { SharedProps } from '@/types';

/**
 * On a portal list a parent client's contacts see, names the brand each record is for once the
 * list holds records for more than one of them.
 */
export function useBrandName(records: { client_id: number }[]): (clientId: number) => string | null {
    const brands = usePage<SharedProps>().props.brands;
    const several = new Set(records.map((record) => record.client_id)).size > 1;

    return (clientId) => (brands && several ? (brands[clientId] ?? null) : null);
}

export default function BrandName({ name }: { name: string | null }) {
    return name ? <span className="block text-xs text-muted-foreground">{name}</span> : null;
}
