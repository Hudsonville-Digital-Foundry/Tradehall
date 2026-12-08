import { useForm } from '@inertiajs/react';

import { Notice } from '@/components/SettingsParts';
import { Button, Checkbox, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Props {
    settings: { enabled: boolean; agents: boolean };
    agents_configured: boolean;
}

export default function ChatSettings({ settings, agents_configured }: Props) {
    const form = useForm(settings);

    return (
        <SettingsLayout title="Chat" description="Turn staff chat on or off, and whether agents can join chats.">
            <Panel title="Chat">
                <form
                    className="space-y-4"
                    onSubmit={(event) => {
                        event.preventDefault();
                        form.put('/settings/chat', { preserveScroll: true });
                    }}
                >
                    <Toggle
                        checked={form.data.enabled}
                        onChange={(checked) => form.setData('enabled', checked)}
                        title="Turn on chat"
                        detail="Staff whose role can chat see Chat in the menu and can message each other in threads."
                    />
                    <Toggle
                        checked={form.data.agents}
                        disabled={!form.data.enabled}
                        onChange={(checked) => form.setData('agents', checked)}
                        title="Let agents join chats"
                        detail="People whose role can bring agents into chats can start a thread with an agent or add one. Agents answer when mentioned, and any change that needs approval waits in the thread for someone to approve it."
                    />
                    {!agents_configured && (
                        <Notice>
                            Agents can't answer until Claude is connected under Settings &gt; Integrations and the
                            agents module is installed.
                        </Notice>
                    )}
                    <Button type="submit" disabled={form.processing}>
                        Save
                    </Button>
                </form>
            </Panel>
        </SettingsLayout>
    );
}

function Toggle({
    checked,
    disabled,
    onChange,
    title,
    detail,
}: {
    checked: boolean;
    disabled?: boolean;
    onChange: (checked: boolean) => void;
    title: string;
    detail: string;
}) {
    return (
        <label className="flex items-start gap-3">
            <Checkbox
                className="mt-0.5"
                checked={checked}
                disabled={disabled}
                onChange={(event) => onChange(event.target.checked)}
            />
            <span className="text-sm">
                <span className="block font-medium text-foreground">{title}</span>
                <span className="text-muted-foreground">{detail}</span>
            </span>
        </label>
    );
}
