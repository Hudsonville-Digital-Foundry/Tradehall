import { Form, Link, usePage } from '@inertiajs/react';

import AuthCard from '@/components/AuthCard';
import { Button, Field, inputClass } from '@/components/ui';
import type { SharedProps } from '@/types';

export default function Login() {
    const { name } = usePage<SharedProps>().props;

    return (
        <AuthCard title="Log in" heading={`Log in to ${name}`}>
            <Form action="/login" method="post" className="space-y-4">
                {({ errors, processing }) => (
                    <>
                        <Field label="Email" error={errors.email}>
                            <input type="email" name="email" autoComplete="username" autoFocus className={inputClass} />
                        </Field>
                        <Field label="Password" error={errors.password}>
                            <input
                                type="password"
                                name="password"
                                autoComplete="current-password"
                                className={inputClass}
                            />
                        </Field>
                        <div className="flex items-center justify-between gap-2">
                            <label className="flex items-center gap-2 text-sm text-muted-foreground">
                                <input type="checkbox" name="remember" value="true" /> Remember me
                            </label>
                            <Link
                                href="/forgot-password"
                                className="text-sm text-muted-foreground underline hover:text-foreground"
                            >
                                Forgot password?
                            </Link>
                        </div>
                        <Button type="submit" disabled={processing} className="w-full">
                            Log in
                        </Button>
                    </>
                )}
            </Form>
        </AuthCard>
    );
}
