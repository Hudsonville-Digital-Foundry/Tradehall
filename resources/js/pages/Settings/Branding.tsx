import { Form, router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { contrastingText } from '@/lib/brand';
import type { SharedProps } from '@/types';

interface Profile {
    name: string;
    color: string | null;
    support_email: string | null;
    support_phone: string | null;
    portal_welcome: string | null;
    hide_powered_by: boolean;
}

export default function Branding({
    profile,
    default_name,
    default_color,
}: {
    profile: Profile;
    default_name: string;
    default_color: string;
}) {
    const { brand } = usePage<SharedProps>().props;
    const [color, setColor] = useState(profile.color ?? default_color);

    return (
        <SettingsLayout title="Branding" description="How your business appears to staff and clients.">
            <div className="space-y-6">
                <Panel title="Logo">
                    <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
                        <div className="flex h-20 w-40 shrink-0 items-center justify-center rounded-md border border-dashed border-stone-300 bg-stone-50">
                            {brand.logo_url ? (
                                <img
                                    src={brand.logo_url}
                                    alt="Your logo"
                                    className="max-h-16 max-w-36 object-contain"
                                />
                            ) : (
                                <span className="text-sm text-stone-400">No logo</span>
                            )}
                        </div>
                        <Form
                            action="/settings/branding/logo"
                            method="post"
                            className="flex-1 space-y-3"
                            resetOnSuccess
                        >
                            {({ errors, processing }) => (
                                <>
                                    <Field label="Upload a PNG, JPEG, GIF, or WebP, up to 512 KB" error={errors.logo}>
                                        <input
                                            type="file"
                                            name="logo"
                                            accept="image/png,image/jpeg,image/gif,image/webp"
                                            className="block w-full text-sm text-stone-600 file:mr-3 file:rounded-md file:border file:border-stone-300 file:bg-white file:px-3 file:py-1.5 file:text-sm"
                                        />
                                    </Field>
                                    <div className="flex flex-wrap gap-2">
                                        <Button type="submit" disabled={processing}>
                                            Upload
                                        </Button>
                                        {brand.logo_url && (
                                            <Button
                                                type="button"
                                                variant="secondary"
                                                onClick={() => router.delete('/settings/branding/logo')}
                                            >
                                                Remove
                                            </Button>
                                        )}
                                    </div>
                                </>
                            )}
                        </Form>
                    </div>
                </Panel>

                <Form action="/settings/branding" method="put" className="space-y-6">
                    {({ errors, processing }) => (
                        <>
                            <Panel title="Name and colour">
                                <div className="max-w-lg space-y-4">
                                    <Field label="Business name" error={errors.name}>
                                        <input
                                            name="name"
                                            defaultValue={profile.name}
                                            placeholder={default_name}
                                            className={inputClass}
                                        />
                                    </Field>
                                    <Field label="Accent colour" error={errors.color}>
                                        <div className="flex items-center gap-3">
                                            <input
                                                type="color"
                                                value={color}
                                                onChange={(event) => setColor(event.target.value)}
                                                aria-label="Pick a colour"
                                                className="h-10 w-12 shrink-0 cursor-pointer rounded border border-stone-300 bg-white p-1"
                                            />
                                            <input
                                                name="color"
                                                value={color}
                                                onChange={(event) => setColor(event.target.value)}
                                                className={inputClass}
                                            />
                                            <span
                                                className="shrink-0 rounded-md px-3 py-2 text-sm font-medium"
                                                style={{
                                                    background: /^#[0-9a-f]{6}$/i.test(color) ? color : default_color,
                                                    color: contrastingText(
                                                        /^#[0-9a-f]{6}$/i.test(color) ? color : default_color,
                                                    ),
                                                }}
                                            >
                                                Preview
                                            </span>
                                        </div>
                                    </Field>
                                </div>
                            </Panel>

                            <Panel title="Client portal">
                                <div className="max-w-lg space-y-4">
                                    <Field label="Support email" error={errors.support_email}>
                                        <input
                                            name="support_email"
                                            type="email"
                                            defaultValue={profile.support_email ?? ''}
                                            className={inputClass}
                                        />
                                    </Field>
                                    <Field label="Support phone" error={errors.support_phone}>
                                        <input
                                            name="support_phone"
                                            type="tel"
                                            defaultValue={profile.support_phone ?? ''}
                                            className={inputClass}
                                        />
                                    </Field>
                                    <Field
                                        label="Welcome message on the portal home page"
                                        error={errors.portal_welcome}
                                    >
                                        <textarea
                                            name="portal_welcome"
                                            rows={3}
                                            defaultValue={profile.portal_welcome ?? ''}
                                            className={inputClass}
                                        />
                                    </Field>
                                    <label className="flex items-start gap-3 text-sm">
                                        <input
                                            type="checkbox"
                                            name="hide_powered_by"
                                            value="true"
                                            defaultChecked={profile.hide_powered_by}
                                            className="mt-0.5 size-4 shrink-0"
                                        />
                                        <span>
                                            <span className="block text-stone-900">Hide "Powered by Tradehall"</span>
                                            <span className="block text-stone-500">
                                                Removes the line under the login form.
                                            </span>
                                        </span>
                                    </label>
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
