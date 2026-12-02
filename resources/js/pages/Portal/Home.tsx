import { usePage } from '@inertiajs/react';

import { ButtonLink, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { Client, SharedProps } from '@/types';

export default function PortalHome({ client }: { client: Client }) {
    const { auth, navigation } = usePage<SharedProps>().props;

    return (
        <AppLayout title="Home">
            <PageHeader title={`Welcome, ${auth.user?.name ?? ''}`} description={client.name} />
            <Panel>
                <div className="flex flex-wrap gap-2">
                    {navigation
                        .filter((item) => item.href !== '/portal')
                        .map((item) => (
                            <ButtonLink key={item.href} href={item.href} variant="secondary">
                                {item.label}
                            </ButtonLink>
                        ))}
                </div>
            </Panel>
        </AppLayout>
    );
}
