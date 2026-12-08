import { Form, Link, router } from '@inertiajs/react';
import { useState } from 'react';

import AuthCard from '@/components/AuthCard';
import { Button, Field, inputClass } from '@/components/ui';

interface Delivery {
    by_email: boolean;
    to: string;
    reason?: string;
}

export default function TwoFactorChallenge({
    by_text = false,
    delivery = null,
    wait = null,
}: {
    by_text?: boolean;
    delivery?: Delivery | null;
    wait?: string | null;
}) {
    const [recovery, setRecovery] = useState(false);
    const [sending, setSending] = useState(false);

    const sendAgain = () =>
        router.post(
            '/two-factor-challenge/code',
            {},
            {
                preserveScroll: true,
                onFinish: () => setSending(false),
                onStart: () => setSending(true),
            },
        );

    let label = 'Code from your authenticator app';
    if (by_text) {
        label = delivery ? `Code we sent to ${delivery.to}` : 'Code we sent you';
    }

    return (
        <AuthCard title="Two-factor" heading="Enter your code">
            <Form action="/two-factor-challenge" method="post" className="space-y-4">
                {({ errors, processing }) => (
                    <>
                        {by_text && !recovery && (delivery?.reason || wait) && (
                            <p className="rounded-md border border-border bg-muted p-3 text-sm text-muted-foreground">
                                {delivery?.reason ?? wait}
                            </p>
                        )}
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
                            <Field label={label} error={errors.code}>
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
                        {by_text && !recovery && (
                            <Button
                                type="button"
                                variant="outline"
                                className="w-full"
                                disabled={sending}
                                onClick={sendAgain}
                            >
                                Send a new code
                            </Button>
                        )}
                        <div className="flex items-center justify-between gap-2 text-sm">
                            <button
                                type="button"
                                onClick={() => setRecovery(!recovery)}
                                className="text-muted-foreground underline hover:text-foreground"
                            >
                                {recovery
                                    ? by_text
                                        ? 'Use a texted code instead'
                                        : 'Use your app instead'
                                    : 'Use a recovery code'}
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
