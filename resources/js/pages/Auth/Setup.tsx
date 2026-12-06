import { Form, Head, usePage } from '@inertiajs/react';

import { Button, Field, inputClass } from '@/components/ui';
import type { SharedProps } from '@/types';

export default function Setup() {
    const { name } = usePage<SharedProps>().props;

    return (
        <div className="flex min-h-screen items-center justify-center bg-muted px-4">
            <Head title="Set up" />
            <div className="w-full max-w-sm rounded-lg border border-border bg-card p-8 shadow-sm">
                <h1 className="mb-2 text-xl font-semibold text-foreground">Set up {name}</h1>
                <p className="mb-6 text-sm text-muted-foreground">
                    Create the owner account. The setup token is in the server log.
                </p>
                <Form action="/setup" method="post" className="space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <Field label="Setup token" error={errors.token}>
                                <input type="text" name="token" autoComplete="off" autoFocus className={inputClass} />
                            </Field>
                            <Field label="Your name" error={errors.name}>
                                <input type="text" name="name" autoComplete="name" className={inputClass} />
                            </Field>
                            <Field label="Email" error={errors.email}>
                                <input type="email" name="email" autoComplete="username" className={inputClass} />
                            </Field>
                            <Field label="Password" error={errors.password}>
                                <input
                                    type="password"
                                    name="password"
                                    autoComplete="new-password"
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
                                Create owner account
                            </Button>
                        </>
                    )}
                </Form>
            </div>
        </div>
    );
}
