import { Form, Link, usePage } from '@inertiajs/react';

import AuthCard from '@/components/AuthCard';
import { Button, Field, inputClass } from '@/components/ui';
import type { SharedProps } from '@/types';

export default function AcceptInvitation({
    token,
    invitee,
}: {
    token: string;
    invitee: { name: string; email: string } | null;
}) {
    const { name } = usePage<SharedProps>().props;

    if (!invitee) {
        return (
            <AuthCard title="Invitation expired" heading="This invitation has expired">
                <p className="text-sm text-muted-foreground">
                    Invitations work for 7 days and only once. Ask whoever invited you to send a new one.
                </p>
                <Link href="/login" className="mt-4 block text-sm text-foreground underline">
                    Go to log in
                </Link>
            </AuthCard>
        );
    }

    return (
        <AuthCard title="Welcome" heading={`Welcome to ${name}, ${invitee.name}`}>
            <Form action="/invitations" method="post" className="space-y-4">
                {({ errors, processing }) => (
                    <>
                        <input type="hidden" name="token" value={token} />
                        {errors.token && <p className="text-sm text-destructive">{errors.token}</p>}
                        <Field label="Email">
                            <input
                                type="email"
                                value={invitee.email}
                                readOnly
                                autoComplete="username"
                                className={`${inputClass} bg-muted`}
                            />
                        </Field>
                        <Field label="Choose a password" error={errors.password}>
                            <input
                                type="password"
                                name="password"
                                autoComplete="new-password"
                                autoFocus
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Confirm password" error={errors.password_confirmation}>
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
