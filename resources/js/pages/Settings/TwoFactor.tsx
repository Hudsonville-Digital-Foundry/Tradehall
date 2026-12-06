import { Form, router } from '@inertiajs/react';

import { Badge, Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Setup {
    qr_code: string;
    secret: string;
}

export default function TwoFactor({
    enabled,
    required,
    setup,
    recovery_codes,
    remaining,
}: {
    enabled: boolean;
    required: boolean;
    setup: Setup | null;
    recovery_codes: string[] | null;
    remaining: number;
}) {
    return (
        <SettingsLayout
            title="Two-factor"
            description="After your password, sign-in asks for a code from an authenticator app on your phone."
            actions={enabled ? <Badge variant="success">On</Badge> : <Badge variant="secondary">Off</Badge>}
        >
            <div className="space-y-6">
                {required && !enabled && (
                    <div className="rounded-md border border-warning/30 bg-warning/10 p-4 text-sm text-foreground">
                        Your role requires two-factor. Set it up to keep using the app.
                    </div>
                )}

                {recovery_codes && recovery_codes.length > 0 && (
                    <Panel title="Your recovery codes">
                        <p className="mb-3 text-sm text-muted-foreground">
                            Each code signs you in once if you lose your phone. Save them somewhere safe, such as a
                            password manager. They won't be shown again.
                        </p>
                        <ul className="grid grid-cols-2 gap-2 rounded-md bg-muted p-4 font-mono text-sm sm:max-w-sm">
                            {recovery_codes.map((code) => (
                                <li key={code}>{code}</li>
                            ))}
                        </ul>
                        <Button
                            type="button"
                            variant="outline"
                            className="mt-3"
                            onClick={() => navigator.clipboard?.writeText(recovery_codes.join('\n'))}
                        >
                            Copy codes
                        </Button>
                    </Panel>
                )}

                {!enabled && !setup && (
                    <Panel>
                        <p className="mb-4 max-w-lg text-sm text-muted-foreground">
                            You'll need an authenticator app such as 1Password, Google Authenticator, Microsoft
                            Authenticator, or Authy.
                        </p>
                        <Button onClick={() => router.post('/settings/two-factor')}>Set up two-factor</Button>
                    </Panel>
                )}

                {!enabled && setup && (
                    <Panel title="Scan this code">
                        <div className="flex flex-col gap-6 sm:flex-row">
                            <div
                                className="size-48 shrink-0 rounded-md border border-border"
                                dangerouslySetInnerHTML={{ __html: setup.qr_code }}
                            />
                            <div className="max-w-sm space-y-4">
                                <p className="text-sm text-muted-foreground">
                                    Scan it with your authenticator app, or type this key into it:
                                </p>
                                <code className="block rounded-md bg-muted p-2 font-mono text-sm break-all">
                                    {setup.secret.match(/.{1,4}/g)?.join(' ')}
                                </code>
                                <Form
                                    action="/settings/two-factor/confirmation"
                                    method="post"
                                    className="space-y-4"
                                    resetOnError
                                >
                                    {({ errors, processing }) => (
                                        <>
                                            <Field label="Code the app shows" error={errors.code}>
                                                <input
                                                    name="code"
                                                    inputMode="numeric"
                                                    autoComplete="one-time-code"
                                                    maxLength={7}
                                                    className={`${inputClass} tracking-widest`}
                                                />
                                            </Field>
                                            <Button type="submit" disabled={processing}>
                                                Turn on two-factor
                                            </Button>
                                        </>
                                    )}
                                </Form>
                            </div>
                        </div>
                    </Panel>
                )}

                {enabled && (
                    <>
                        <Panel title="Recovery codes">
                            <p className="mb-4 max-w-lg text-sm text-muted-foreground">
                                {remaining === 1 ? 'You have 1 unused code.' : `You have ${remaining} unused codes.`}{' '}
                                Making new codes replaces all of them.
                            </p>
                            <PasswordForm
                                action="/settings/two-factor/recovery-codes"
                                method="post"
                                label="Make new codes"
                            />
                        </Panel>
                        {!required && (
                            <Panel title="Turn off two-factor">
                                <p className="mb-4 max-w-lg text-sm text-muted-foreground">
                                    Sign-in will ask for your password only.
                                </p>
                                <PasswordForm action="/settings/two-factor" method="delete" label="Turn off" danger />
                            </Panel>
                        )}
                    </>
                )}
            </div>
        </SettingsLayout>
    );
}

function PasswordForm({
    action,
    method,
    label,
    danger = false,
}: {
    action: string;
    method: 'post' | 'delete';
    label: string;
    danger?: boolean;
}) {
    return (
        <Form action={action} method={method} className="max-w-lg space-y-4" resetOnSuccess>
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
                    <Button
                        type="submit"
                        variant={danger ? 'outline' : 'default'}
                        className={danger ? 'text-destructive' : ''}
                        disabled={processing}
                    >
                        {label}
                    </Button>
                </>
            )}
        </Form>
    );
}
