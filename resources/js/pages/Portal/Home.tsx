import { usePage } from '@inertiajs/react';

import ActivityFeed from '@/components/ActivityFeed';
import { ButtonLink, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { Activity, Client, SharedProps } from '@/types';

export default function PortalHome({ client, activities }: { client: Client; activities: Activity[] }) {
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
            <div className="mt-6">
                <Panel title="Recent activity">
                    <ActivityFeed activities={activities} linkable={false} />
                </Panel>
            </div>
        </AppLayout>
    );
}
