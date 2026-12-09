import { useForm } from '@inertiajs/react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import type { Agent, AgentTool } from './types';

interface ToolSummary {
    name: string;
    module: string;
    title: string;
    description: string;
    effect: 'read' | 'write';
}

interface Preset {
    key: string;
    name: string;
    description: string;
    instructions: string;
    tools: AgentTool[];
    signals: string[];
    intake: boolean;
}

interface Props {
    agent: Agent | null;
    role_id: number | null;
    roles: { id: number; name: string }[];
    clients: { id: number; name: string; parent_id: number | null }[];
    client_ids: number[];
    assigned_clients_only: boolean;
    tools: ToolSummary[];
    signals: { key: string; label: string }[];
    presets: Preset[];
    models: string[];
    efforts: string[];
}

export default function AgentForm({
    agent,
    role_id,
    roles,
    clients,
    client_ids,
    assigned_clients_only,
    tools,
    signals,
    presets,
    models,
    efforts,
}: Props) {
    const form = useForm({
        name: agent?.name ?? '',
        description: agent?.description ?? '',
        role_id: role_id ?? roles[0]?.id ?? 0,
        model: agent?.model ?? models[0],
        effort: agent?.effort ?? 'medium',
        instructions: agent?.instructions ?? '',
        tools: agent?.tools ?? ([] as AgentTool[]),
        signals: agent?.signals ?? ([] as string[]),
        intake: agent ? agent.intake_key !== null : false,
        active: agent?.active ?? true,
        client_ids: client_ids,
        assigned_clients_only: assigned_clients_only,
    });
    const { data, setData, errors, processing } = form;

    const usePreset = (preset: Preset) =>
        setData({
            ...data,
            name: data.name || preset.name,
            description: preset.description,
            instructions: preset.instructions,
            tools: preset.tools,
            signals: preset.signals,
            intake: preset.intake,
        });

    const choice = (name: string) => data.tools.find((tool) => tool.name === name);
    const toggleTool = (name: string, on: boolean) =>
        setData(
            'tools',
            on ? [...data.tools, { name, approval: true }] : data.tools.filter((tool) => tool.name !== name),
        );
    const setApproval = (name: string, approval: boolean) =>
        setData(
            'tools',
            data.tools.map((tool) => (tool.name === name ? { ...tool, approval } : tool)),
        );
    const toggleClient = (id: number, on: boolean) =>
        setData('client_ids', on ? [...data.client_ids, id] : data.client_ids.filter((chosen) => chosen !== id));
    const toggleSignal = (key: string, on: boolean) =>
        setData('signals', on ? [...data.signals, key] : data.signals.filter((signal) => signal !== key));

    const submit = (event: React.FormEvent) => {
        event.preventDefault();

        if (agent) {
            form.put(`/agents/${agent.id}`);
        } else {
            form.post('/agents');
        }
    };

    const modules = [...new Set(tools.map((tool) => tool.module))];

    return (
        <AppLayout title={agent ? `Edit ${agent.name}` : 'New agent'}>
            <PageHeader title={agent ? `Edit ${agent.name}` : 'New agent'} />
            <form onSubmit={submit} className="space-y-6">
                {!agent && (
                    <Panel title="Start from">
                        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                            {presets.map((preset) => (
                                <button
                                    type="button"
                                    key={preset.key}
                                    onClick={() => usePreset(preset)}
                                    className="rounded-md border border-border p-3 text-left hover:border-primary"
                                >
                                    <div className="text-sm font-medium">{preset.name}</div>
                                    <div className="mt-1 text-xs text-muted-foreground">{preset.description}</div>
                                </button>
                            ))}
                        </div>
                    </Panel>
                )}

                <Panel title="Agent">
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                        <Field label="Name" error={errors.name}>
                            <input
                                value={data.name}
                                onChange={(event) => setData('name', event.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Works as role" error={errors.role_id}>
                            <select
                                value={data.role_id}
                                onChange={(event) => setData('role_id', Number(event.target.value))}
                                className={inputClass}
                            >
                                {roles.map((role) => (
                                    <option key={role.id} value={role.id}>
                                        {role.name}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <Field label="Model" error={errors.model}>
                            <select
                                value={data.model}
                                onChange={(event) => setData('model', event.target.value)}
                                className={inputClass}
                            >
                                {models.map((model) => (
                                    <option key={model}>{model}</option>
                                ))}
                            </select>
                        </Field>
                        <Field label="Effort" error={errors.effort}>
                            <select
                                value={data.effort}
                                onChange={(event) => setData('effort', event.target.value)}
                                className={inputClass}
                            >
                                {efforts.map((effort) => (
                                    <option key={effort}>{effort}</option>
                                ))}
                            </select>
                        </Field>
                    </div>
                    <div className="mt-4 space-y-4">
                        <Field label="Description" error={errors.description}>
                            <input
                                value={data.description}
                                onChange={(event) => setData('description', event.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Instructions" error={errors.instructions}>
                            <textarea
                                rows={10}
                                value={data.instructions}
                                onChange={(event) => setData('instructions', event.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <label className="flex items-center gap-2 text-sm">
                            <input
                                type="checkbox"
                                checked={data.active}
                                onChange={(event) => setData('active', event.target.checked)}
                            />
                            Active
                        </label>
                    </div>
                </Panel>

                <Panel title="Clients">
                    <div className="space-y-3 text-sm">
                        <select
                            value={data.assigned_clients_only ? 'assigned' : 'any'}
                            onChange={(event) => setData('assigned_clients_only', event.target.value === 'assigned')}
                            className={inputClass}
                        >
                            <option value="any">Any client its role allows</option>
                            <option value="assigned">Only the clients it's assigned to</option>
                        </select>
                        <p className="text-xs text-muted-foreground">
                            Assigned clients include their sub-brands. Limited to them, the agent can't see or change
                            another client's records, whatever its role allows.
                        </p>
                        {errors.client_ids && <p className="text-sm text-destructive">{errors.client_ids}</p>}
                        {clients.length === 0 ? (
                            <p className="text-xs text-muted-foreground">No clients yet.</p>
                        ) : (
                            <div className="max-h-64 space-y-2 overflow-y-auto rounded-md border border-border p-3">
                                {clients.map((client) => (
                                    <label
                                        key={client.id}
                                        className={`flex items-center gap-2 ${client.parent_id ? 'pl-6' : ''}`}
                                    >
                                        <input
                                            type="checkbox"
                                            checked={data.client_ids.includes(client.id)}
                                            onChange={(event) => toggleClient(client.id, event.target.checked)}
                                        />
                                        {client.name}
                                    </label>
                                ))}
                            </div>
                        )}
                    </div>
                </Panel>

                <Panel title="Starts on">
                    <div className="space-y-2 text-sm">
                        {signals.map((signal) => (
                            <label key={signal.key} className="flex items-center gap-2">
                                <input
                                    type="checkbox"
                                    checked={data.signals.includes(signal.key)}
                                    onChange={(event) => toggleSignal(signal.key, event.target.checked)}
                                />
                                {signal.label}
                            </label>
                        ))}
                        <label className="flex items-center gap-2">
                            <input
                                type="checkbox"
                                checked={data.intake}
                                onChange={(event) => setData('intake', event.target.checked)}
                            />
                            Posts to a public intake address, such as a website form
                        </label>
                        <p className="text-xs text-muted-foreground">Every agent can also be run by hand.</p>
                        {errors.signals && <p className="text-sm text-destructive">{errors.signals}</p>}
                    </div>
                </Panel>

                <Panel title="Tools">
                    {errors.tools && <p className="mb-3 text-sm text-destructive">{errors.tools}</p>}
                    <p className="mb-4 text-xs text-muted-foreground">
                        The agent's role still has to permit a tool. Tools that change something can wait for a person
                        to approve each use.
                    </p>
                    <div className="space-y-5">
                        {modules.map((module) => (
                            <div key={module}>
                                <h3 className="mb-2 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                                    {module}
                                </h3>
                                <ul className="space-y-2">
                                    {tools
                                        .filter((tool) => tool.module === module)
                                        .map((tool) => {
                                            const chosen = choice(tool.name);

                                            return (
                                                <li key={tool.name} className="flex items-start justify-between gap-4">
                                                    <label className="flex items-start gap-2 text-sm">
                                                        <input
                                                            type="checkbox"
                                                            className="mt-1"
                                                            checked={chosen !== undefined}
                                                            onChange={(event) =>
                                                                toggleTool(tool.name, event.target.checked)
                                                            }
                                                        />
                                                        <span>
                                                            <span className="font-medium">{tool.title}</span>
                                                            <span className="block text-xs text-muted-foreground">
                                                                {tool.description}
                                                            </span>
                                                        </span>
                                                    </label>
                                                    {chosen && tool.effect === 'write' && (
                                                        <select
                                                            value={chosen.approval ? 'approve' : 'act'}
                                                            onChange={(event) =>
                                                                setApproval(tool.name, event.target.value === 'approve')
                                                            }
                                                            className="rounded-md border border-input px-2 py-1 text-xs"
                                                        >
                                                            <option value="approve">Needs approval</option>
                                                            <option value="act">Acts on its own</option>
                                                        </select>
                                                    )}
                                                </li>
                                            );
                                        })}
                                </ul>
                            </div>
                        ))}
                    </div>
                </Panel>

                <Button type="submit" disabled={processing}>
                    {agent ? 'Save agent' : 'Create agent'}
                </Button>
            </form>
        </AppLayout>
    );
}
