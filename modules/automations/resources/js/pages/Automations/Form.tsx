import { useForm } from '@inertiajs/react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type Automation, type Trigger, codeClass } from './types';

interface Props {
    automation: Automation | null;
    role_id: number | null;
    roles: { id: number; name: string }[];
    triggers: Trigger[];
    secrets: string[];
    guide: string;
    starter: string;
}

export default function AutomationForm({ automation, role_id, roles, triggers, secrets, guide, starter }: Props) {
    const live = automation?.version;
    const form = useForm({
        name: automation?.name ?? '',
        description: automation?.description ?? '',
        role_id: role_id ?? roles[0]?.id ?? 0,
        trigger: live?.trigger ?? triggers[0]?.key ?? '',
        code: live?.code ?? starter,
        domains: (live?.allowed_domains ?? []).join('\n'),
    });
    const { data, setData, errors, processing } = form;
    const trigger = triggers.find((t) => t.key === data.trigger);

    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        form.transform((values) => ({
            ...values,
            allowed_domains: values.domains.split(/[\s,]+/).filter(Boolean),
        }));
        if (automation) {
            form.put(`/automations/${automation.id}`);
        } else {
            form.post('/automations');
        }
    };

    return (
        <AppLayout title={automation ? `Edit ${automation.name}` : 'New automation'}>
            <PageHeader
                title={automation ? `Edit ${automation.name}` : 'New automation'}
                description="Saving a change to the script, trigger, or domains makes a new version and puts it live."
            />
            <form onSubmit={submit} className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    <Panel>
                        <div className="space-y-4">
                            <Field label="Name" error={errors.name}>
                                <input
                                    className={inputClass}
                                    value={data.name}
                                    onChange={(e) => setData('name', e.target.value)}
                                />
                            </Field>
                            <Field label="Description" error={errors.description}>
                                <input
                                    className={inputClass}
                                    value={data.description}
                                    onChange={(e) => setData('description', e.target.value)}
                                />
                            </Field>
                            <div className="grid gap-4 sm:grid-cols-2">
                                <Field label="Runs when" error={errors.trigger}>
                                    <select
                                        className={inputClass}
                                        value={data.trigger}
                                        onChange={(e) => setData('trigger', e.target.value)}
                                    >
                                        {triggers.map((t) => (
                                            <option key={t.key} value={t.key}>
                                                {t.label}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                                <Field label="Works as role" error={errors.role_id}>
                                    <select
                                        className={inputClass}
                                        value={data.role_id}
                                        onChange={(e) => setData('role_id', Number(e.target.value))}
                                    >
                                        {roles.map((role) => (
                                            <option key={role.id} value={role.id}>
                                                {role.name}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                            </div>
                            <Field label="Script" error={errors.code}>
                                <textarea
                                    rows={18}
                                    spellCheck={false}
                                    className={codeClass}
                                    value={data.code}
                                    onChange={(e) => setData('code', e.target.value)}
                                />
                            </Field>
                            <Field
                                label="Allowed domains, one per line"
                                error={(errors as Record<string, string | undefined>).allowed_domains}
                            >
                                <textarea
                                    rows={3}
                                    className={inputClass}
                                    placeholder="us21.api.mailchimp.com"
                                    value={data.domains}
                                    onChange={(e) => setData('domains', e.target.value)}
                                />
                            </Field>
                            <Button type="submit" disabled={processing}>
                                {automation ? 'Save' : 'Create and turn on'}
                            </Button>
                        </div>
                    </Panel>
                </div>
                <div className="space-y-6">
                    {trigger && (
                        <Panel title="The event it gets">
                            <p className="mb-2 text-sm text-muted-foreground">{trigger.description}</p>
                            <pre className="overflow-x-auto rounded bg-muted p-2 text-xs">{trigger.example}</pre>
                        </Panel>
                    )}
                    <Panel title="Script reference">
                        <pre className="text-xs whitespace-pre-wrap text-foreground">{guide}</pre>
                    </Panel>
                    <Panel title="Secrets">
                        <p className="text-sm text-muted-foreground">
                            {secrets.length > 0 ? secrets.join(', ') : 'None yet.'} Add them under Settings, Automation
                            secrets.
                        </p>
                    </Panel>
                </div>
            </form>
        </AppLayout>
    );
}
