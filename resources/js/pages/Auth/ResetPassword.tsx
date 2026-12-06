import { Form, Link } from '@inertiajs/react';

import AuthCard from '@/components/AuthCard';
import { Button, Field, inputClass } from '@/components/ui';

export default function ResetPassword({ token, email, valid }: { token: string; email: string; valid: boolean }) {
    if (!valid) {
        return (
            <AuthCard title="Link expired" heading="This link has expired">
                <p className="text-sm text-muted-foreground">Reset links work for an hour and only once.</p>
                <Link href="/forgot-password" className="mt-4 block text-sm text-foreground underline">
                    Send a new link
                </Link>
            </AuthCard>
        );
    }

    return (
        <AuthCard title="Choose a new password" heading="Choose a new password">
            <Form action="/reset-password" method="post" className="space-y-4">
                {({ errors, processing }) => (
                    <>
                        <input type="hidden" name="token" value={token} />
                        <Field label="Email" error={errors.email}>
                            <input
                                type="email"
                                name="email"
                                value={email}
                                readOnly
                                autoComplete="username"
                                className={`${inputClass} bg-muted`}
                            />
                        </Field>
                        <Field label="New password" error={errors.password}>
                            <input
                                type="password"
                                name="password"
                                autoComplete="new-password"
                                autoFocus
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Confirm new password" error={errors.password_confirmation}>
                            <input
                                type="password"
                                name="password_confirmation"
                                autoComplete="new-password"
                                className={inputClass}
                            />
                        </Field>
                        <Button type="submit" disabled={processing} className="w-full">
                            Save password and log in
                        </Button>
                    </>
                )}
            </Form>
        </AuthCard>
    );
}
