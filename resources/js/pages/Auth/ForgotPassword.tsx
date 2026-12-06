import { Form, Link, usePage } from '@inertiajs/react';

import AuthCard from '@/components/AuthCard';
import { Button, Field, inputClass } from '@/components/ui';

export default function ForgotPassword() {
    const toast = usePage().flash?.toast;

    return (
        <AuthCard title="Forgot password" heading="Reset your password">
            {typeof toast === 'string' ? (
                <p className="rounded-md border border-success/30 bg-success/10 px-4 py-3 text-sm text-success">
                    {toast}
                </p>
            ) : (
                <Form action="/forgot-password" method="post" className="space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <p className="text-sm text-muted-foreground">
                                Enter your email and we'll send you a link to choose a new password.
                            </p>
                            <Field label="Email" error={errors.email}>
                                <input
                                    type="email"
                                    name="email"
                                    autoComplete="username"
                                    autoFocus
                                    className={inputClass}
                                />
                            </Field>
                            <Button type="submit" disabled={processing} className="w-full">
                                Email me a link
                            </Button>
                        </>
                    )}
                </Form>
            )}
            <Link href="/login" className="mt-4 block text-center text-sm text-muted-foreground underline">
                Back to log in
            </Link>
        </AuthCard>
    );
}
