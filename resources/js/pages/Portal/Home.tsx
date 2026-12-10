import { usePage } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import ActivityFeed from '@/components/ActivityFeed';
import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { ButtonLink, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { cn } from '@/lib/utils';
import type { Activity, Client, SharedProps } from '@/types';

export default function PortalHome({
    client,
    welcome_html,
    activities,
    custom_fields,
    tasks,
}: {
    client: Client;
    /** The business's welcome note, rendered from Markdown. */
    welcome_html: string;
    activities: Activity[];
    custom_fields?: CustomFieldPanel;
    /** What the contact has to do, urgent first. */
    tasks: { action: string; title: string; detail: string; href: string; urgent: boolean }[];
}) {
    const { auth, brand } = usePage<SharedProps>().props;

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
            <Panel
                title="Waiting on you"
                description={tasks.length === 0 ? undefined : 'Things to pay, sign, or answer.'}
            >
                {tasks.length === 0 ? (
                    <p className="py-2 text-sm text-muted-foreground">
                        You're all caught up. Nothing needs you right now.
                    </p>
                ) : (
                    <ul className="-my-2 divide-y divide-border">
                        {tasks.map((task) => (
                            <li key={task.href} className="flex flex-wrap items-center justify-between gap-3 py-3">
                                <div className="min-w-0">
                                    <div className="font-medium break-words">{task.title}</div>
                                    <div
                                        className={cn(
                                            'text-sm',
                                            task.urgent ? 'font-medium text-destructive' : 'text-muted-foreground',
                                        )}
                                    >
                                        {task.detail}
                                    </div>
                                </div>
                                <ButtonLink href={task.href} variant={task.urgent ? 'default' : 'outline'}>
                                    {task.action}
                                </ButtonLink>
                            </li>
                        ))}
                    </ul>
                )}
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
