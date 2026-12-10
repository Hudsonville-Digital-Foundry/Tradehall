import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Choice, Code, Notice } from '@/components/SettingsParts';
import { Badge, Button, Checkbox, Field, Input, Panel, Select } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import type { EmailTracking } from '@/types';

type Mailer = 'log' | 'smtp' | 'sendgrid';

interface Props {
    settings: {
        mailer: string;
        smtp: { host: string; port: number; username: string; encryption: string };
        from_address: string;
        from_name: string;
        has_password: boolean;
        has_sendgrid_key: boolean;
        from_env: boolean;
    };
    events_on: boolean;
    tracking: EmailTracking;
}

const providers = [
    { name: 'SendGrid', host: 'smtp.sendgrid.net', port: '587', username: 'apikey', password: 'An API key' },
    {
        name: 'Postmark',
        host: 'smtp.postmarkapp.com',
        port: '587',
        username: 'Server API token',
        password: 'The same token',
    },
    {
        name: 'Mailgun',
        host: 'smtp.mailgun.org',
        port: '587',
        username: 'postmaster@your-domain',
        password: 'SMTP password',
    },
    {
        name: 'Amazon SES',
        host: 'email-smtp.<region>.amazonaws.com',
        port: '587',
        username: 'SMTP username',
        password: 'SMTP password',
    },
    {
        name: 'Microsoft 365',
        host: 'smtp.office365.com',
        port: '587',
        username: 'Mailbox address',
        password: 'Its password',
    },
    {
        name: 'Google Workspace',
        host: 'smtp.gmail.com',
        port: '587',
        username: 'Mailbox address',
        password: 'An app password',
    },
];

const mailerNames: Record<string, string> = {
    log: 'the log',
    smtp: 'SMTP',
    sendgrid: "SendGrid's API",
    resend: 'Resend',
    ses: 'Amazon SES',
    failover: 'the failover mailer',
};

export default function Email({ settings, events_on, tracking }: Props) {
    const locked = settings.from_env;
    const form = useForm({
        mailer: (locked ? 'log' : settings.mailer) as Mailer,
        host: settings.smtp.host,
        port: settings.smtp.port ? String(settings.smtp.port) : '',
        username: settings.smtp.username,
        password: '',
        encryption: settings.smtp.encryption || 'auto',
        from_address: settings.from_address,
        from_name: settings.from_name,
    });
    const { data, setData, processing } = form;
    const errors = form.errors as typeof form.errors & { test?: string };

    const payload = () => ({ ...data, port: data.port === '' ? 0 : Number(data.port) });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform(payload);
        form.put('/settings/email', {
            preserveScroll: true,
            onSuccess: () => setData('password', ''),
        });
    }

    function test() {
        form.transform(payload);
        form.post('/settings/email/test', { preserveScroll: true });
    }

    return (
        <SettingsLayout
            title="Email"
            description="How Tradehall sends invoices, ticket replies, sign-in links, and alerts."
        >
            <form onSubmit={submit} className="space-y-6">
                {locked && (
                    <Notice>
                        The environment sends email through {mailerNames[settings.mailer] ?? settings.mailer} (
                        <Code>MAIL_MAILER={settings.mailer}</Code>), as <Code>{settings.from_address}</Code>, so it
                        can't be changed here. You can still send a test email.
                    </Notice>
                )}
                {errors.mailer && <Notice tone="error">{errors.mailer}</Notice>}
                {errors.test && <Notice tone="error">{errors.test}</Notice>}

                {!locked && (
                    <>
                        <Panel title="Send email through" description="Pick where Tradehall hands its email off.">
                            <div className="space-y-3">
                                <Choice
                                    name="mailer"
                                    checked={data.mailer === 'smtp'}
                                    onChange={() => setData('mailer', 'smtp')}
                                    title="An SMTP server"
                                    detail="Any provider or mail server: SendGrid, Postmark, Mailgun, Amazon SES, Microsoft 365, Google Workspace, or your own."
                                />
                                <Choice
                                    name="mailer"
                                    checked={data.mailer === 'sendgrid'}
                                    onChange={() => setData('mailer', 'sendgrid')}
                                    title="SendGrid's API"
                                    detail="For hosts that block outgoing SMTP ports, such as DigitalOcean and some Railway and Render plans."
                                />
                                <Choice
                                    name="mailer"
                                    checked={data.mailer === 'log'}
                                    onChange={() => setData('mailer', 'log')}
                                    title="The log only"
                                    detail="Emails are written to Tradehall's log and never sent. Fine for trying Tradehall out."
                                />
                            </div>
                        </Panel>

                        {data.mailer === 'smtp' && (
                            <Panel
                                title="SMTP server"
                                actions={settings.mailer === 'smtp' && <Badge tone="good">Set up</Badge>}
                            >
                                <div className="space-y-4">
                                    <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
                                        <Field label="Host" error={errors.host}>
                                            <Input
                                                value={data.host}
                                                onChange={(e) => setData('host', e.target.value)}
                                                placeholder="smtp.sendgrid.net"
                                                autoComplete="off"
                                            />
                                        </Field>
                                        <Field label="Port" error={errors.port}>
                                            <Input
                                                value={data.port}
                                                onChange={(e) => setData('port', e.target.value.replace(/\D/g, ''))}
                                                inputMode="numeric"
                                                placeholder={data.encryption === 'tls' ? '465' : '587'}
                                            />
                                        </Field>
                                    </div>
                                    <div className="grid gap-4 sm:grid-cols-2">
                                        <Field
                                            label="Username"
                                            error={errors.username}
                                            hint="Leave empty if the server doesn't ask for a login."
                                        >
                                            <Input
                                                value={data.username}
                                                onChange={(e) => setData('username', e.target.value)}
                                                autoComplete="off"
                                            />
                                        </Field>
                                        <Field
                                            label="Password"
                                            error={errors.password}
                                            hint={settings.has_password ? 'Saved. Leave empty to keep it.' : undefined}
                                        >
                                            <Input
                                                type="password"
                                                value={data.password}
                                                onChange={(e) => setData('password', e.target.value)}
                                                autoComplete="new-password"
                                                placeholder={settings.has_password ? '••••••••' : ''}
                                            />
                                        </Field>
                                    </div>
                                    <Field
                                        label="Encryption"
                                        error={errors.encryption}
                                        hint="Automatic uses TLS on port 465 and STARTTLS elsewhere when the server offers it."
                                    >
                                        <Select
                                            value={data.encryption}
                                            onChange={(e) => setData('encryption', e.target.value)}
                                        >
                                            <option value="auto">Automatic</option>
                                            <option value="starttls">STARTTLS (usually port 587)</option>
                                            <option value="tls">TLS (usually port 465)</option>
                                            <option value="none">None (a relay on your own network only)</option>
                                        </Select>
                                    </Field>

                                    <details className="rounded-md border px-3 py-2 text-sm">
                                        <summary className="cursor-pointer font-medium text-foreground">
                                            Example settings
                                        </summary>
                                        <dl className="mt-2 grid gap-x-4 gap-y-1 text-xs sm:grid-cols-[9rem_1fr]">
                                            {providers.map((p) => (
                                                <div key={p.name} className="contents">
                                                    <dt className="font-medium text-muted-foreground">{p.name}</dt>
                                                    <dd className="[overflow-wrap:anywhere] text-foreground">
                                                        <Code>{p.host}</Code> port <Code>{p.port}</Code>, username{' '}
                                                        {p.username === 'apikey' ? (
                                                            <Code>apikey</Code>
                                                        ) : (
                                                            p.username.toLowerCase()
                                                        )}
                                                        , password {p.password.toLowerCase()}
                                                    </dd>
                                                </div>
                                            ))}
                                        </dl>
                                    </details>
                                </div>
                            </Panel>
                        )}

                        {data.mailer === 'sendgrid' && (
                            <Panel
                                title="SendGrid"
                                actions={settings.has_sendgrid_key && <Badge tone="good">Connected</Badge>}
                            >
                                <p className="text-sm text-muted-foreground">
                                    {settings.has_sendgrid_key
                                        ? 'SendGrid is connected. Change or disconnect its API key, and see delivery events, under '
                                        : 'Connect SendGrid first. Tradehall checks the API key and sets up delivery events for you, under '}
                                    <Link href="/settings/integrations#sendgrid" className="text-primary underline">
                                        Settings &gt; Integrations
                                    </Link>
                                    .
                                </p>
                            </Panel>
                        )}

                        <Panel
                            title="Sender"
                            description="Who emails come from. Your provider must allow this address, usually by verifying its domain."
                        >
                            <div className="grid gap-4 sm:grid-cols-2">
                                <Field label="From address" error={errors.from_address}>
                                    <Input
                                        type="email"
                                        value={data.from_address}
                                        onChange={(e) => setData('from_address', e.target.value)}
                                        placeholder="hello@example.com"
                                    />
                                </Field>
                                <Field label="From name" error={errors.from_name}>
                                    <Input
                                        value={data.from_name}
                                        onChange={(e) => setData('from_name', e.target.value)}
                                    />
                                </Field>
                            </div>
                        </Panel>
                    </>
                )}

                <div className="flex flex-wrap justify-end gap-2">
                    <Button type="button" variant="outline" onClick={test} disabled={processing}>
                        Send a test email
                    </Button>
                    {!locked && (
                        <Button type="submit" disabled={processing}>
                            Save
                        </Button>
                    )}
                </div>
            </form>

            <Panel
                className="mt-6"
                title="Delivery events"
                description="SendGrid tells Tradehall when an email bounces, is delivered, or someone unsubscribes or marks it as spam, and each contact card shows it."
                actions={events_on ? <Badge variant="success">On</Badge> : <Badge variant="secondary">Off</Badge>}
            >
                <p className="text-sm text-muted-foreground">
                    Connecting SendGrid under{' '}
                    <Link href="/settings/integrations#sendgrid" className="text-primary underline">
                        Settings &gt; Integrations
                    </Link>{' '}
                    turns these on.
                </p>
            </Panel>

            <TrackingPanel tracking={tracking} />
        </SettingsLayout>
    );
}

function TrackingPanel({ tracking }: { tracking: EmailTracking }) {
    const form = useForm({ opens: tracking.opens, clicks: tracking.clicks });
    const on = tracking.available && (tracking.opens || tracking.clicks);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/settings/email/tracking', { preserveScroll: true });
    }

    return (
        <section id="tracking">
            <Panel
                className="mt-6"
                title="Open and click tracking"
                description="Invoices, quotes, proposals, contracts, and ticket replies show when each email was delivered, opened, and clicked."
                actions={on ? <Badge variant="success">On</Badge> : <Badge variant="secondary">Off</Badge>}
            >
                <form onSubmit={submit} className="space-y-4">
                    {!tracking.available && <Notice>{tracking.reason}</Notice>}
                    <label className="flex items-start gap-3 text-sm">
                        <Checkbox
                            checked={form.data.opens}
                            onChange={(e) => form.setData('opens', e.target.checked)}
                            disabled={!tracking.available}
                            className="mt-0.5"
                        />
                        <span>
                            <span className="block text-foreground">Track opens</span>
                            <span className="block text-muted-foreground">
                                SendGrid adds a tiny image to the email and reports when it loads. Apple Mail loads
                                images for privacy whether or not anyone reads the email, so those opens are labelled as
                                maybe not read, and Gmail only reports the first open.
                            </span>
                        </span>
                    </label>
                    <label className="flex items-start gap-3 text-sm">
                        <Checkbox
                            checked={form.data.clicks}
                            onChange={(e) => form.setData('clicks', e.target.checked)}
                            disabled={!tracking.available}
                            className="mt-0.5"
                        />
                        <span>
                            <span className="block text-foreground">Track clicks</span>
                            <span className="block text-muted-foreground">
                                Links go through SendGrid first. Some mail filters click links to check them, so a click
                                right after delivery may be a machine. Sign-in emails are never tracked.
                            </span>
                        </span>
                    </label>
                    <div className="flex justify-end">
                        <Button type="submit" disabled={form.processing || !tracking.available}>
                            Save
                        </Button>
                    </div>
                </form>
            </Panel>
        </section>
    );
}
