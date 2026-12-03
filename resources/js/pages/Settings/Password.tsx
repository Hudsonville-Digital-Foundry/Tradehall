import { Form } from '@inertiajs/react';

import { Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

export default function Password() {
    return (
        <SettingsLayout title="Password" description="Changing your password signs you out on every other device.">
            <Panel>
                <Form action="/settings/password" method="put" className="max-w-lg space-y-4" resetOnSuccess>
                    {({ errors, processing }) => (
                        <>
                            <Field label="Current password" error={errors.current_password}>
                                <input
                                    name="current_password"
                                    type="password"
                                    autoComplete="current-password"
                                    className={inputClass}
                                />
                            </Field>
                            <Field label="New password" error={errors.password}>
                                <input
                                    name="password"
                                    type="password"
                                    autoComplete="new-password"
                                    className={inputClass}
                                />
                            </Field>
                            <Field label="Confirm new password" error={errors.password_confirmation}>
                                <input
                                    name="password_confirmation"
                                    type="password"
                                    autoComplete="new-password"
                                    className={inputClass}
                                />
                            </Field>
                            <Button type="submit" disabled={processing}>
                                Change password
                            </Button>
                        </>
                    )}
                </Form>
            </Panel>
        </SettingsLayout>
    );
}
