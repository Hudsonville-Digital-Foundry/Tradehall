import { Form, Link } from '@inertiajs/react';
import { useState } from 'react';

import AuthCard from '@/components/AuthCard';
import { Button, Field, inputClass } from '@/components/ui';

export default function TwoFactorChallenge() {
    const [recovery, setRecovery] = useState(false);

    return (
        <AuthCard title="Two-factor" heading="Enter your code">
            <Form action="/two-factor-challenge" method="post" className="space-y-4">
                {({ errors, processing }) => (
                    <>
                        {recovery ? (
                            <Field label="Recovery code" error={errors.code}>
                                <input
                                    key="recovery"
                                    name="code"
                                    autoComplete="off"
                                    autoCapitalize="none"
                                    spellCheck={false}
                                    placeholder="abcde-12345"
                                    autoFocus
                                    className={inputClass}
                                />
                            </Field>
                        ) : (
                            <Field label="Code from your authenticator app" error={errors.code}>
                                <input
                                    key="code"
                                    name="code"
                                    inputMode="numeric"
                                    autoComplete="one-time-code"
                                    pattern="[0-9 ]*"
                                    maxLength={7}
                                    autoFocus
                                    className={`${inputClass} tracking-widest`}
                                />
                            </Field>
                        )}
                        <Button type="submit" disabled={processing} className="w-full">
                            Continue
                        </Button>
                        <div className="flex items-center justify-between gap-2 text-sm">
                            <button
                                type="button"
                                onClick={() => setRecovery(!recovery)}
                                className="text-muted-foreground underline hover:text-foreground"
                            >
                                {recovery ? 'Use your app instead' : 'Use a recovery code'}
                            </button>
                            <Link href="/login" className="text-muted-foreground underline hover:text-foreground">
                                Start over
                            </Link>
                        </div>
                    </>
                )}
            </Form>
        </AuthCard>
    );
}
