import { Form, Link, usePage } from '@inertiajs/react';

import AuthCard from '@/components/AuthCard';
import { Button, buttonVariants, Field, inputClass } from '@/components/ui';
import type { SharedProps } from '@/types';

export default function Login({ sso }: { sso: { label: string; href: string } | null }) {
    const { name, demo, status } = usePage<SharedProps>().props;

    return (
        <AuthCard title="Log in" heading={`Log in to ${name}`}>
            {status && (
                <p role="status" className="mb-4 text-sm text-muted-foreground">
                    {status}
                </p>
            )}
            {sso && (
                <div className="mb-6 space-y-6">
                    {/* A full page load, since it leaves for the provider's sign-in page. */}
                    <a href={sso.href} className={buttonVariants({ variant: 'outline', className: 'w-full' })}>
                        Sign in with {sso.label}
                    </a>
                    <div className="flex items-center gap-3 text-xs text-muted-foreground">
                        <span className="h-px flex-1 bg-border" />
                        or with your password
                        <span className="h-px flex-1 bg-border" />
                    </div>
                </div>
            )}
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
                        {errors.demo && <p className="text-sm text-destructive">{errors.demo}</p>}
                    </>
                )}
            </Form>
            {demo && (
                <div className="mt-6 border-t border-border pt-5">
                    <p className="text-sm font-medium text-foreground">Try the demo</p>
                    <p className="mt-1 text-sm text-muted-foreground">
                        Sign in as anyone below. Other visitors share these accounts, and the demo starts over every{' '}
                        {demo.reset_hours === 1 ? 'hour' : `${demo.reset_hours} hours`}.
                    </p>
                    <div className="mt-3 grid gap-2">
                        {demo.logins.map((login) => (
                            <Form key={login.email} action="/login" method="post">
                                {({ processing }) => (
                                    <>
                                        <input type="hidden" name="email" value={login.email} />
                                        <input type="hidden" name="password" value={demo.password} />
                                        <Button
                                            type="submit"
                                            variant="outline"
                                            disabled={processing}
                                            className="w-full"
                                        >
                                            Sign in as {login.label.toLowerCase()}
                                        </Button>
                                    </>
                                )}
                            </Form>
                        ))}
                    </div>
                </div>
            )}
        </AuthCard>
    );
}
