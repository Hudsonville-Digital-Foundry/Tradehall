import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Code, Notice } from '@/components/SettingsParts';
import { Badge, Button, ButtonLink, Field, Input, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Props {
    settings: {
        account_sid: string;
        from: string;
        messaging_service_sid: string;
        has_auth_token: boolean;
        from_env: boolean;
    };
    ready: boolean;
    webhook_url: string;
    status_url: string;
}

export default function TextSettings({ settings, ready, webhook_url, status_url }: Props) {
    const locked = settings.from_env;
    const form = useForm({
        account_sid: settings.account_sid,
        auth_token: '',
        from: settings.from,
        messaging_service_sid: settings.messaging_service_sid,
    });
    const { data, setData, errors, processing } = form;
    const test = useForm({ to: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/settings/texts', { preserveScroll: true, onSuccess: () => setData('auth_token', '') });
    }

    function sendTest(event: FormEvent) {
        event.preventDefault();
        test.post('/settings/texts/test', { preserveScroll: true });
    }

    return (
        <SettingsLayout
            title="Text messages"
            description="Clients text your Twilio number to open a ticket or answer one, and staff replies go back by text."
            actions={
                ready && (
                    <ButtonLink variant="outline" href="/support/texts">
                        Texts
                    </ButtonLink>
                )
            }
        >
            <div className="space-y-6">
                {locked && (
                    <Notice>
                        The environment sets the Twilio account (<Code>TWILIO_ACCOUNT_SID</Code>), so it can't be
                        changed here. You can still send a test text.
                    </Notice>
                )}

                <Panel
                    title="Before you start"
                    description="US carriers block business texts from numbers that aren't registered, so register first."
                >
                    <ol className="list-decimal space-y-2 pl-5 text-sm text-muted-foreground">
                        <li>
                            In Twilio, buy a local number, then register your business for A2P 10DLC under Messaging
                            &gt; Regulatory compliance. Pick Low Volume Standard if you have an EIN, or Sole Proprietor
                            if you don't, and the Customer Care use case. Approval usually takes a few days.
                        </li>
                        <li>
                            Your website needs a privacy policy that says how people opt in to texts and that mobile
                            numbers aren't shared for marketing. Campaigns are most often turned down for missing this.
                        </li>
                        <li>
                            On the number in Twilio, under Messaging configuration, set "A message comes in" to this
                            webhook, using HTTP POST:
                            <span className="mt-1 block">
                                <Code>{webhook_url}</Code>
                            </span>
                            Delivery updates come back to <Code>{status_url}</Code> on their own.
                        </li>
                        <li>
                            Save a phone on each client contact who will text. Texts from numbers no contact has wait on
                            the Texts page until you say who sent them.
                        </li>
                    </ol>
                </Panel>

                {!locked && (
                    <form onSubmit={submit} className="space-y-6">
                        {errors.account_sid && <Notice tone="error">{errors.account_sid}</Notice>}
                        <Panel title="Twilio account" actions={ready && <Badge tone="good">Set up</Badge>}>
                            <div className="space-y-4">
                                <div className="grid gap-4 sm:grid-cols-2">
                                    <Field
                                        label="Account SID"
                                        hint="On the Twilio console's home page. Starts with AC."
                                    >
                                        <Input
                                            value={data.account_sid}
                                            onChange={(e) => setData('account_sid', e.target.value.trim())}
                                            placeholder="AC…"
                                            autoComplete="off"
                                        />
                                    </Field>
                                    <Field
                                        label="Auth token"
                                        error={errors.auth_token}
                                        hint={
                                            settings.has_auth_token
                                                ? 'Saved. Leave empty to keep it.'
                                                : 'Next to the Account SID.'
                                        }
                                    >
                                        <Input
                                            type="password"
                                            value={data.auth_token}
                                            onChange={(e) => setData('auth_token', e.target.value)}
                                            autoComplete="new-password"
                                            placeholder={settings.has_auth_token ? '••••••••' : ''}
                                        />
                                    </Field>
                                </div>
                                <div className="grid gap-4 sm:grid-cols-2">
                                    <Field label="Twilio number" error={errors.from} hint="The number clients text.">
                                        <Input
                                            value={data.from}
                                            onChange={(e) => setData('from', e.target.value)}
                                            placeholder="(616) 555-0100"
                                            inputMode="tel"
                                        />
                                    </Field>
                                    <Field
                                        label="Messaging service SID (optional)"
                                        error={errors.messaging_service_sid}
                                        hint="If your 10DLC campaign is on a messaging service, replies are sent through it. Starts with MG."
                                    >
                                        <Input
                                            value={data.messaging_service_sid}
                                            onChange={(e) => setData('messaging_service_sid', e.target.value.trim())}
                                            placeholder="MG…"
                                            autoComplete="off"
                                        />
                                    </Field>
                                </div>
                            </div>
                        </Panel>
                        <div className="flex justify-end">
                            <Button type="submit" disabled={processing}>
                                Save
                            </Button>
                        </div>
                    </form>
                )}

                {ready && (
                    <Panel title="Send a test text" description="Twilio texts this phone from your number now.">
                        <form onSubmit={sendTest} className="flex flex-wrap items-start gap-3">
                            <div className="min-w-48 flex-1">
                                <Field label="Phone" error={test.errors.to}>
                                    <Input
                                        value={test.data.to}
                                        onChange={(e) => test.setData('to', e.target.value)}
                                        placeholder="(616) 555-0123"
                                        inputMode="tel"
                                    />
                                </Field>
                            </div>
                            <Button type="submit" variant="outline" disabled={test.processing} className="field-offset">
                                Send test
                            </Button>
                        </form>
                    </Panel>
                )}
            </div>
        </SettingsLayout>
    );
}
