import { Form } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

export default function Profile({ profile }: { profile: { name: string; email: string } }) {
    const [email, setEmail] = useState(profile.email);
    const emailChanged = email.trim().toLowerCase() !== profile.email;

    return (
        <SettingsLayout title="Profile" description="How you appear to your team and clients, and how you log in.">
            <Panel>
                <Form action="/settings/profile" method="put" className="max-w-lg space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <Field label="Name" error={errors.name}>
                                <input
                                    name="name"
                                    defaultValue={profile.name}
                                    autoComplete="name"
                                    className={inputClass}
                                />
                            </Field>
                            <Field label="Email" error={errors.email}>
                                <input
                                    name="email"
                                    type="email"
                                    value={email}
                                    onChange={(event) => setEmail(event.target.value)}
                                    autoComplete="username"
                                    className={inputClass}
                                />
                            </Field>
                            {emailChanged && (
                                <Field label="Current password" error={errors.current_password}>
                                    <input
                                        name="current_password"
                                        type="password"
                                        autoComplete="current-password"
                                        className={inputClass}
                                    />
                                    <span className="mt-1 block text-xs text-muted-foreground">
                                        You log in with your email, so changing it needs your password.
                                    </span>
                                </Field>
                            )}
                            <Button type="submit" disabled={processing}>
                                Save profile
                            </Button>
                        </>
                    )}
                </Form>
            </Panel>
        </SettingsLayout>
    );
}
