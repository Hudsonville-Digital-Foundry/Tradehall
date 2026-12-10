import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import type { SharedProps } from '@/types';

/** Whether the signed-in person can open Settings > Integrations. */
export function useCanIntegrations(): boolean {
    return usePage<SharedProps>().props.auth.user?.can_integrations ?? false;
}

/**
 * Links to Settings > Integrations for people who can open it, and shows plain text to everyone
 * else, so "connect it on Settings > Integrations" hints don't lead to a 403.
 */
export default function IntegrationsLink({
    hash = '',
    children = 'Settings > Integrations',
}: {
    hash?: string;
    children?: ReactNode;
}) {
    if (!useCanIntegrations()) {
        return <>{children}</>;
    }
    return (
        <Link href={`/settings/integrations${hash}`} className="text-primary hover:underline">
            {children}
        </Link>
    );
}
