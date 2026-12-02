import { Form, Head, usePage } from '@inertiajs/react';

import { Button, Field, inputClass } from '@/components/ui';
import type { SharedProps } from '@/types';

export default function Login() {
    const { name } = usePage<SharedProps>().props;

    return (
        <div className="flex min-h-screen items-center justify-center bg-stone-100 px-4">
            <Head title="Log in" />
            <div className="w-full max-w-sm rounded-lg border border-stone-200 bg-white p-8 shadow-sm">
                <h1 className="mb-6 text-xl font-semibold text-stone-900">Log in to {name}</h1>
                <Form action="/login" method="post" className="space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <Field label="Email" error={errors.email}>
                                <input
                                    type="email"
                                    name="email"
                                    autoComplete="username"
                                    autoFocus
                                    className={inputClass}
                                />
                            </Field>
                            <Field label="Password" error={errors.password}>
                                <input
                                    type="password"
                                    name="password"
                                    autoComplete="current-password"
                                    className={inputClass}
                                />
                            </Field>
                            <label className="flex items-center gap-2 text-sm text-stone-600">
                                <input type="checkbox" name="remember" value="true" /> Remember me
                            </label>
                            <Button type="submit" disabled={processing} className="w-full">
                                Log in
                            </Button>
                        </>
                    )}
                </Form>
            </div>
        </div>
    );
}
