import { usePage } from '@inertiajs/react';

import type { SharedProps } from '@/types';

/**
 * One of the owner's markup slots from Settings > Custom code. Only owners can save it, and the
 * server sends it only to clients and guests. React inserts it as markup, so scripts in it don't run.
 */
export default function CustomHtml({
    slot,
    className,
}: {
    slot: keyof NonNullable<SharedProps['custom_html']>;
    className?: string;
}) {
    const html = usePage<SharedProps>().props.custom_html?.[slot];

    if (!html) {
        return null;
    }

    return <div className={className} data-custom-slot={slot} dangerouslySetInnerHTML={{ __html: html }} />;
}
