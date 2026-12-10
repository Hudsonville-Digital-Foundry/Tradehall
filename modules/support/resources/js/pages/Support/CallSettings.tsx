import { useForm } from '@inertiajs/react';

import { Button, ButtonLink, Checkbox, Field, Input, Panel, Select, Textarea } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { useCanIntegrations } from '@/components/IntegrationsLink';

interface Window {
    start: string;
    end: string;
}

interface Props {
    settings: {
        enabled: boolean;
        name: string;
        voice: string;
        greeting: string;
        tone: string;
        instructions: string;
        forward_to: string;
        timezone: string;
        hours: Window[];
        model: string;
    };
    twilio: boolean;
    number: string;
    webhook: string;
    voices: string[];
    models: string[];
    timezones: string[];
    claude: boolean;
}

const weekdays = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

const modelLabels: Record<string, string> = {
    'claude-opus-5-5': 'Claude Opus 5.5 (most careful)',
    'claude-sonnet-5-5': 'Claude Sonnet 5.5',
    'claude-haiku-5-5': 'Claude Haiku 5.5 (fastest replies)',
};

function voiceLabel(voice: string) {
    return voice.replace('Polly.', '').replace('-Neural', '');
}

export default function CallSettings({ settings, twilio, number, webhook, voices, models, timezones, claude }: Props) {
    const canIntegrations = useCanIntegrations();
    const form = useForm({ ...settings });
    const setHours = (day: number, window: Window) =>
        form.setData(
            'hours',
            form.data.hours.map((w, i) => (i === day ? window : w)),
        );

    return (
        <SettingsLayout
            title="Phone calls"
            description="A virtual attendant answers your Twilio number, finds out who is calling and why, then rings you, opens a ticket, or screens out spam."
        >
            <form
                className="space-y-6"
                onSubmit={(event) => {
                    event.preventDefault();
                    form.put('/settings/calls', { preserveScroll: true });
                }}
            >
                {(!twilio || !claude) && (
                    <Panel title="Before you start">
                        <ul className="list-disc space-y-1 pl-5 text-sm text-muted-foreground">
                            {!twilio && <li>Connect Twilio with a phone number under Settings, Integrations.</li>}
                            {!claude && <li>Connect Claude under Settings, Integrations. The attendant runs on it.</li>}
                        </ul>
                        {canIntegrations && (
                            <ButtonLink href="/settings/integrations" variant="outline" className="mt-3">
                                Integrations
                            </ButtonLink>
                        )}
                    </Panel>
                )}
                <Panel title="Attendant">
                    <div className="space-y-4">
                        <label className="flex items-start gap-2 text-sm text-foreground">
                            <Checkbox
                                className="mt-0.5"
                                checked={form.data.enabled}
                                disabled={!twilio}
                                onChange={(event) => form.setData('enabled', event.target.checked)}
                            />
                            <span>
                                Answer calls to {number || 'the Twilio number'} with the attendant
                                <span className="block text-xs text-muted-foreground">
                                    Tradehall points the number's calls at {webhook}. Turning this off puts back
                                    whatever answered before.
                                </span>
                            </span>
                        </label>
                        {form.errors.enabled && <p className="text-sm text-destructive">{form.errors.enabled}</p>}
                        <div className="grid gap-4 sm:grid-cols-3">
                            <Field label="Name" error={form.errors.name} hint="What it calls itself.">
                                <Input value={form.data.name} onChange={(e) => form.setData('name', e.target.value)} />
                            </Field>
                            <Field label="Voice" error={form.errors.voice}>
                                <Select value={form.data.voice} onChange={(e) => form.setData('voice', e.target.value)}>
                                    {voices.map((voice) => (
                                        <option key={voice} value={voice}>
                                            {voiceLabel(voice)}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                            <Field label="Model" error={form.errors.model} hint="Faster models keep pauses short.">
                                <Select value={form.data.model} onChange={(e) => form.setData('model', e.target.value)}>
                                    {models.map((model) => (
                                        <option key={model} value={model}>
                                            {modelLabels[model] ?? model}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                        </div>
                        <Field
                            label="Greeting"
                            error={form.errors.greeting}
                            hint="Leave empty to greet clients by name and ask everyone else who they are."
                        >
                            <Input
                                value={form.data.greeting}
                                placeholder={`Thanks for calling. This is ${form.data.name || 'Sam'}, the virtual assistant. How can I help?`}
                                onChange={(e) => form.setData('greeting', e.target.value)}
                            />
                        </Field>
                        <Field label="Tone" error={form.errors.tone} hint="How it should sound, in a few words.">
                            <Input value={form.data.tone} onChange={(e) => form.setData('tone', e.target.value)} />
                        </Field>
                        <Field
                            label="Instructions"
                            error={form.errors.instructions}
                            hint="When to ring you, what to tell people, anything it should know about your business."
                        >
                            <Textarea
                                rows={5}
                                value={form.data.instructions}
                                onChange={(e) => form.setData('instructions', e.target.value)}
                            />
                        </Field>
                    </div>
                </Panel>
                <Panel
                    title="Ringing you"
                    description="When a call needs a person, the attendant rings this phone during these hours. You hear who is calling and why, then enter the phone passcode from your profile and # to take it (or press 1 until anyone has set a passcode). Outside these hours, or if you don't pick up, it becomes a ticket."
                >
                    <div className="space-y-4">
                        <div className="grid gap-4 sm:grid-cols-2">
                            <Field
                                label="Your phone"
                                error={form.errors.forward_to}
                                hint="Your cell, or a UniFi Talk number. Leave empty to never ring anyone."
                            >
                                <Input
                                    value={form.data.forward_to}
                                    placeholder="(616) 555-0123"
                                    onChange={(e) => form.setData('forward_to', e.target.value)}
                                />
                            </Field>
                            <Field label="Time zone" error={form.errors.timezone}>
                                <Select
                                    value={form.data.timezone}
                                    onChange={(e) => form.setData('timezone', e.target.value)}
                                >
                                    {timezones.map((zone) => (
                                        <option key={zone} value={zone}>
                                            {zone.replaceAll('_', ' ')}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                        </div>
                        <div className="space-y-2">
                            {weekdays.map((name, day) => {
                                const window = form.data.hours[day];
                                const open = window.start !== '';

                                return (
                                    <div key={name} className="flex flex-wrap items-center gap-3">
                                        <label className="flex w-32 items-center gap-2 text-sm text-foreground">
                                            <Checkbox
                                                checked={open}
                                                onChange={(event) =>
                                                    setHours(
                                                        day,
                                                        event.target.checked
                                                            ? { start: '09:00', end: '17:00' }
                                                            : { start: '', end: '' },
                                                    )
                                                }
                                            />
                                            {name}
                                        </label>
                                        {open ? (
                                            <div className="flex items-center gap-2">
                                                <Input
                                                    type="time"
                                                    aria-label={`${name} start`}
                                                    className="w-32"
                                                    value={window.start}
                                                    onChange={(event) =>
                                                        setHours(day, {
                                                            ...window,
                                                            start: event.target.value,
                                                        })
                                                    }
                                                />
                                                <span className="text-sm text-muted-foreground">to</span>
                                                <Input
                                                    type="time"
                                                    aria-label={`${name} end`}
                                                    className="w-32"
                                                    value={window.end}
                                                    onChange={(event) =>
                                                        setHours(day, {
                                                            ...window,
                                                            end: event.target.value,
                                                        })
                                                    }
                                                />
                                            </div>
                                        ) : (
                                            <span className="text-sm text-muted-foreground">Tickets only</span>
                                        )}
                                    </div>
                                );
                            })}
                            {form.errors.hours && <p className="text-sm text-destructive">{form.errors.hours}</p>}
                        </div>
                        <p className="text-xs text-muted-foreground">
                            The same phone is rung first when you call a client back from Tradehall, so they see the
                            support number.
                        </p>
                    </div>
                </Panel>
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing}>
                        Save
                    </Button>
                </div>
            </form>
        </SettingsLayout>
    );
}
