import { Form, router, usePage } from '@inertiajs/react';

import BrandingTabs from '@/components/BrandingTabs';
import { Button, Checkbox, Field, Input, Panel, Textarea } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

interface Profile {
    name: string;
    support_email: string | null;
    support_phone: string | null;
    portal_welcome: string | null;
    hide_powered_by: boolean;
    email_footer: string | null;
}

export default function Branding({ profile, default_name }: { profile: Profile; default_name: string }) {
    const { brand } = usePage<SharedProps>().props;

    return (
        <SettingsLayout title="Branding" description="How your business appears to staff, clients, and in email.">
            <BrandingTabs />
            <div className="space-y-6">
                <ImageUpload
                    title="Logo"
                    description="Shown in the sidebar, on the login page, and at the top of every email. A wide logo that includes your name takes the place of the name in the sidebar."
                    field="logo"
                    action="/settings/branding/logo"
                    url={brand.logo_url}
                    limit="512 KB"
                />
                <ImageUpload
                    title="Dark mode logo"
                    description="Optional. Shown instead of the logo in dark mode and on a dark sidebar. Use a version with light text on a transparent background. Emails and printed pages always use the logo above."
                    field="logo_dark"
                    action="/settings/branding/logo-dark"
                    url={brand.logo_dark_url}
                    limit="512 KB"
                    dark
                />
                <ImageUpload
                    title="Favicon"
                    description="The small icon in browser tabs and on a phone's home screen. Use a square PNG, 180 by 180 pixels or larger."
                    field="favicon"
                    action="/settings/branding/favicon"
                    url={brand.favicon_url}
                    limit="256 KB"
                    square
                />

                <Form action="/settings/branding" method="put" className="space-y-6">
                    {({ errors, processing }) => (
                        <>
                            <Panel title="Name">
                                <div className="max-w-lg">
                                    <Field
                                        label="Business name"
                                        error={errors.name}
                                        hint="Used in the sidebar, page titles, the login page, and email."
                                    >
                                        <Input name="name" defaultValue={profile.name} placeholder={default_name} />
                                    </Field>
                                </div>
                            </Panel>

                            <Panel title="Client portal">
                                <div className="max-w-lg space-y-4">
                                    <Field label="Support email" error={errors.support_email}>
                                        <Input
                                            name="support_email"
                                            type="email"
                                            defaultValue={profile.support_email ?? ''}
                                        />
                                    </Field>
                                    <Field label="Support phone" error={errors.support_phone}>
                                        <Input
                                            name="support_phone"
                                            type="tel"
                                            defaultValue={profile.support_phone ?? ''}
                                        />
                                    </Field>
                                    <Field
                                        label="Welcome message on the portal home page"
                                        error={errors.portal_welcome}
                                    >
                                        <Textarea
                                            name="portal_welcome"
                                            rows={3}
                                            defaultValue={profile.portal_welcome ?? ''}
                                        />
                                    </Field>
                                    <label className="flex items-start gap-3 text-sm">
                                        <Checkbox
                                            name="hide_powered_by"
                                            value="true"
                                            defaultChecked={profile.hide_powered_by}
                                            className="mt-0.5"
                                        />
                                        <span>
                                            <span className="block text-foreground">Hide "Powered by Tradehall"</span>
                                            <span className="block text-muted-foreground">
                                                Removes the line under the login form.
                                            </span>
                                        </span>
                                    </label>
                                </div>
                            </Panel>

                            <Panel
                                title="Email"
                                description="Emails use your logo, your name, and the theme's primary colour for buttons and links."
                            >
                                <div className="max-w-lg">
                                    <Field
                                        label="Footer"
                                        error={errors.email_footer}
                                        hint={`Shown at the bottom of every email. Leave empty for "© ${brand.name}. All rights reserved."`}
                                    >
                                        <Textarea
                                            name="email_footer"
                                            rows={2}
                                            defaultValue={profile.email_footer ?? ''}
                                        />
                                    </Field>
                                </div>
                            </Panel>

                            <Button type="submit" disabled={processing}>
                                Save branding
                            </Button>
                        </>
                    )}
                </Form>
            </div>
        </SettingsLayout>
    );
}

function ImageUpload({
    title,
    description,
    field,
    action,
    url,
    limit,
    square = false,
    dark = false,
}: {
    title: string;
    description: string;
    field: string;
    action: string;
    url: string | null;
    limit: string;
    square?: boolean;
    dark?: boolean;
}) {
    return (
        <Panel title={title} description={description}>
            <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
                <div
                    className={cn(
                        'flex shrink-0 items-center justify-center rounded-md border border-dashed border-input',
                        dark ? 'bg-sidebar text-sidebar-foreground' : 'bg-muted',
                        square ? 'size-20' : 'h-20 w-40',
                    )}
                >
                    {url ? (
                        <img
                            src={url}
                            alt={`Your ${title.toLowerCase()}`}
                            className={square ? 'size-12 object-contain' : 'max-h-16 max-w-36 object-contain'}
                        />
                    ) : (
                        <span className={cn('text-sm', dark ? 'opacity-70' : 'text-muted-foreground')}>None</span>
                    )}
                </div>
                <Form action={action} method="post" className="flex-1 space-y-3" resetOnSuccess>
                    {({ errors, processing }) => (
                        <>
                            <Field label={`Upload a PNG, JPEG, GIF, or WebP, up to ${limit}`} error={errors[field]}>
                                <Input
                                    type="file"
                                    name={field}
                                    accept="image/png,image/jpeg,image/gif,image/webp"
                                    className="h-auto py-1.5"
                                />
                            </Field>
                            <div className="flex flex-wrap gap-2">
                                <Button type="submit" disabled={processing}>
                                    Upload
                                </Button>
                                {url && (
                                    <Button type="button" variant="outline" onClick={() => router.delete(action)}>
                                        Remove
                                    </Button>
                                )}
                            </div>
                        </>
                    )}
                </Form>
            </div>
        </Panel>
    );
}
