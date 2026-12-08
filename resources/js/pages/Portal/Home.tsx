import { usePage } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import ActivityFeed from '@/components/ActivityFeed';
import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { ButtonLink, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { Activity, Client, SharedProps } from '@/types';

export default function PortalHome({
    client,
    welcome_html,
    activities,
    custom_fields,
}: {
    client: Client;
    /** The business's welcome note, rendered from Markdown. */
    welcome_html: string;
    activities: Activity[];
    custom_fields?: CustomFieldPanel;
}) {
    const { auth, navigation, brand } = usePage<SharedProps>().props;

    return (
        <AppLayout title="Home">
            <PageHeader title={`Welcome, ${auth.user?.name ?? ''}`} description={client.name} />
            {(brand.portal_welcome || brand.support_email || brand.support_phone) && (
                <div className="mb-6">
                    <Panel>
                        {welcome_html && <Markdown html={welcome_html} />}
                        {(brand.support_email || brand.support_phone) && (
                            <p className={`text-sm text-muted-foreground ${brand.portal_welcome ? 'mt-3' : ''}`}>
                                Need help? Reach {brand.name}
                                {brand.support_email && (
                                    <>
                                        {' '}
                                        at{' '}
                                        <a className="text-primary underline" href={`mailto:${brand.support_email}`}>
                                            {brand.support_email}
                                        </a>
                                    </>
                                )}
                                {brand.support_phone && (
                                    <>
                                        {brand.support_email ? ' or ' : ' at '}
                                        <a className="text-primary underline" href={`tel:${brand.support_phone}`}>
                                            {brand.support_phone}
                                        </a>
                                    </>
                                )}
                                .
                            </p>
                        )}
                    </Panel>
                </div>
            )}
            <Panel>
                <div className="flex flex-wrap gap-2">
                    {navigation
                        .filter((item) => item.href !== '/portal' && item.href !== '/settings')
                        .map((item) => (
                            <ButtonLink key={item.href} href={item.href} variant="outline">
                                {item.label}
                            </ButtonLink>
                        ))}
                </div>
            </Panel>
            {custom_fields && custom_fields.fields.length > 0 && (
                <div className="mt-6">
                    <PortalCustomFields panel={custom_fields} title="Your account" />
                </div>
            )}
            <div className="mt-6">
                <Panel title="Recent activity">
                    <ActivityFeed activities={activities} linkable={false} />
                </Panel>
            </div>
        </AppLayout>
    );
}
