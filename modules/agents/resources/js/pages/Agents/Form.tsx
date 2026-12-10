import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { cn } from '@/lib/utils';

import type { Agent, AgentTool, Personality } from './types';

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
    personality: Personality;
}

interface Choice {
    key: string;
    label: string;
    hint: string;
    example?: string;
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
    tones: Choice[];
    lengths: Choice[];
}

const blank: Preset = {
    key: 'blank',
    name: '',
    description: '',
    instructions: '',
    tools: [],
    signals: [],
    intake: false,
    personality: { tone: 'friendly', length: 'balanced', sign_off: '', notes: '' },
};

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
    tones,
    lengths,
}: Props) {
    // A new agent starts from the first preset, so the form is never empty.
    const start = agent ? null : (presets[0] ?? blank);
    const [preset, setPreset] = useState(start?.key ?? null);
    const [nameTouched, setNameTouched] = useState(false);
    const [toolSearch, setToolSearch] = useState('');

    const form = useForm({
        name: agent?.name ?? start?.name ?? '',
        description: agent?.description ?? start?.description ?? '',
        role_id: role_id ?? roles[0]?.id ?? 0,
        model: agent?.model ?? models[0],
        effort: agent?.effort ?? 'medium',
        instructions: agent?.instructions ?? start?.instructions ?? '',
        personality: {
            tone: agent?.personality?.tone ?? start?.personality.tone ?? '',
            length: agent?.personality?.length ?? start?.personality.length ?? '',
            sign_off: agent?.personality?.sign_off ?? '',
            notes: agent?.personality?.notes ?? '',
        },
        tools: agent?.tools ?? start?.tools ?? ([] as AgentTool[]),
        signals: agent?.signals ?? start?.signals ?? ([] as string[]),
        intake: agent ? agent.intake_key !== null : (start?.intake ?? false),
        active: agent?.active ?? true,
        client_ids: client_ids,
        assigned_clients_only: assigned_clients_only,
        monthly_budget: agent?.monthly_budget_cents ? String(agent.monthly_budget_cents / 100) : '',
        daily_at: agent?.daily_at ?? '',
        daily_task: agent?.daily_task ?? '',
    });
    const { data, setData, errors, processing } = form;
    const fieldError = (key: string) => (errors as Record<string, string | undefined>)[key];

    const usePreset = (chosen: Preset) => {
        setPreset(chosen.key);
        setData({
            ...data,
            name: nameTouched ? data.name : chosen.name,
            description: chosen.description,
            instructions: chosen.instructions,
            tools: chosen.tools,
            signals: chosen.signals,
            intake: chosen.intake,
            personality: { ...data.personality, tone: chosen.personality.tone, length: chosen.personality.length },
        });
    };

    const setPersonality = (key: keyof Personality, value: string) =>
        setData('personality', { ...data.personality, [key]: value });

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

        form.transform((values) => ({
            ...values,
            monthly_budget: values.monthly_budget.trim() === '' ? null : Number(values.monthly_budget),
        }));
        if (agent) {
            form.put(`/agents/${agent.id}`);
        } else {
            form.post('/agents');
        }
    };

    const query = toolSearch.trim().toLowerCase();
    const shown = tools.filter(
        (tool) =>
            query === '' ||
            `${tool.title} ${tool.description} ${tool.module} ${tool.name}`.toLowerCase().includes(query),
    );
    const modules = [...new Set(shown.map((tool) => tool.module))];
    const waiting = data.tools.filter(
        (chosen) => chosen.approval && tools.find((tool) => tool.name === chosen.name)?.effect === 'write',
    ).length;
    const acting = data.tools.filter(
        (chosen) => !chosen.approval && tools.find((tool) => tool.name === chosen.name)?.effect === 'write',
    ).length;

    const chosenSignals = signals
        .filter((signal) => data.signals.includes(signal.key))
        .map((signal) => signal.label.charAt(0).toLowerCase() + signal.label.slice(1));
    if (data.intake) {
        chosenSignals.push('someone posts to its public intake address');
    }
    if (data.daily_at) {
        chosenSignals.push(`every day at ${data.daily_at}, with its summary emailed to you`);
    }
    const startsWhen =
        chosenSignals.length === 0
            ? 'only when you run it by hand or talk with it in chat.'
            : `${chosenSignals.join(', ').replace(/^./, (first) => first.toUpperCase())}. You can also run it by hand or in chat.`;

    const tone = tones.find((option) => option.key === data.personality.tone);
    const roleName = roles.find((role) => role.id === data.role_id)?.name ?? 'no role';
    const step = (n: number, title: string) => (agent ? title : `${n}. ${title}`);

    // Advanced settings open by themselves when one of them has an error, so it isn't hidden.
    const advancedError = ['role_id', 'model', 'effort', 'client_ids', 'monthly_budget'].some((key) => fieldError(key));
    const toolsError = Boolean(errors.tools);

    return (
        <AppLayout title={agent ? `Edit ${agent.name}` : 'New agent'}>
            <PageHeader
                title={agent ? `Edit ${agent.name}` : 'New agent'}
                description={
                    agent
                        ? undefined
                        : 'Pick a job, give it a name and a voice, and save. Everything else starts with a sensible default you can change later.'
                }
            />
            <form onSubmit={submit} className="space-y-6">
                {!agent && (
                    <Panel title={step(1, 'What should it do?')}>
                        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-4">
                            {[...presets, { ...blank, name: 'Start blank' }].map((option) => (
                                <button
                                    type="button"
                                    key={option.key}
                                    onClick={() => usePreset(option.key === 'blank' ? blank : option)}
                                    aria-pressed={preset === option.key}
                                    className={cn(
                                        'rounded-md border p-3 text-left transition-colors hover:border-primary',
                                        preset === option.key
                                            ? 'border-primary bg-primary/5 ring-1 ring-primary'
                                            : 'border-border',
                                    )}
                                >
                                    <div className="text-sm font-medium">{option.name}</div>
                                    <div className="mt-1 text-xs text-muted-foreground">
                                        {option.key === 'blank'
                                            ? 'Write its instructions and pick its tools yourself.'
                                            : option.description}
                                    </div>
                                </button>
                            ))}
                        </div>
                    </Panel>
                )}

                <Panel
                    title={step(2, 'Name and personality')}
                    description="How it introduces itself and how it sounds in notes, chat, and replies to clients."
                >
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                        <Field
                            label="Name"
                            error={errors.name}
                            hint="Shown on everything it does, like a teammate's name."
                        >
                            <input
                                value={data.name}
                                onChange={(event) => {
                                    setNameTouched(true);
                                    setData('name', event.target.value);
                                }}
                                placeholder="Sam"
                                className={inputClass}
                            />
                        </Field>
                        <Field
                            label="Signs replies as"
                            error={fieldError('personality.sign_off')}
                            hint="Optional. Added to replies it writes to clients."
                        >
                            <input
                                value={data.personality.sign_off}
                                onChange={(event) => setPersonality('sign_off', event.target.value)}
                                placeholder="Sam, Support team"
                                className={inputClass}
                            />
                        </Field>
                    </div>

                    <fieldset className="mt-5">
                        <legend className="mb-2 text-sm font-medium">Tone</legend>
                        <div className="grid grid-cols-2 gap-2 lg:grid-cols-4">
                            {tones.map((option) => (
                                <label
                                    key={option.key}
                                    className={cn(
                                        'cursor-pointer rounded-md border p-3 text-sm transition-colors hover:border-primary',
                                        data.personality.tone === option.key
                                            ? 'border-primary bg-primary/5 ring-1 ring-primary'
                                            : 'border-border',
                                    )}
                                >
                                    <input
                                        type="radio"
                                        name="tone"
                                        value={option.key}
                                        checked={data.personality.tone === option.key}
                                        onChange={() => setPersonality('tone', option.key)}
                                        className="sr-only"
                                    />
                                    <span className="font-medium">{option.label}</span>
                                    <span className="mt-0.5 block text-xs text-muted-foreground">{option.hint}</span>
                                </label>
                            ))}
                        </div>
                        {fieldError('personality.tone') && (
                            <p className="mt-1 text-sm text-destructive">{fieldError('personality.tone')}</p>
                        )}
                    </fieldset>

                    <fieldset className="mt-5">
                        <legend className="mb-2 text-sm font-medium">How much it says</legend>
                        <div className="inline-flex flex-wrap rounded-md border border-border p-0.5">
                            {lengths.map((option) => (
                                <label
                                    key={option.key}
                                    title={option.hint}
                                    className={cn(
                                        'cursor-pointer rounded px-3 py-1.5 text-sm',
                                        data.personality.length === option.key
                                            ? 'bg-primary text-primary-foreground'
                                            : 'text-muted-foreground hover:text-foreground',
                                    )}
                                >
                                    <input
                                        type="radio"
                                        name="length"
                                        value={option.key}
                                        checked={data.personality.length === option.key}
                                        onChange={() => setPersonality('length', option.key)}
                                        className="sr-only"
                                    />
                                    {option.label}
                                </label>
                            ))}
                        </div>
                        <p className="mt-1 text-xs text-muted-foreground">
                            {lengths.find((option) => option.key === data.personality.length)?.hint ??
                                'Pick how long its messages should be.'}
                        </p>
                    </fieldset>

                    <div className="mt-5 grid grid-cols-1 gap-4 md:grid-cols-2">
                        <Field
                            label="Anything else about how it talks"
                            error={fieldError('personality.notes')}
                            hint="Optional. A sentence or two is plenty."
                        >
                            <textarea
                                rows={4}
                                value={data.personality.notes}
                                onChange={(event) => setPersonality('notes', event.target.value)}
                                placeholder="Calls clients by their first name. Explains tech in plain words, without jargon."
                                className={inputClass}
                            />
                        </Field>
                        <div>
                            <span className="mb-1.5 block text-sm font-medium">Sounds like</span>
                            <div className="rounded-md border border-dashed border-border bg-muted/40 p-3 text-sm">
                                {tone?.example ? (
                                    <>
                                        <p>{tone.example}</p>
                                        <p className="mt-2 text-muted-foreground">
                                            {data.personality.sign_off.trim() || data.name.trim() || 'Your agent'}
                                        </p>
                                    </>
                                ) : (
                                    <p className="text-muted-foreground">Pick a tone to see a sample.</p>
                                )}
                            </div>
                            <p className="mt-1 text-xs text-muted-foreground">
                                A sample only. It writes each message fresh, in this voice.
                            </p>
                        </div>
                    </div>
                </Panel>

                <Panel title={step(3, 'What it does')}>
                    <div className="space-y-4">
                        <Field label="Job" error={errors.description} hint="One line, shown on the agents list.">
                            <input
                                value={data.description}
                                onChange={(event) => setData('description', event.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <Field
                            label="Instructions"
                            error={errors.instructions}
                            hint="Plain steps, as you'd explain the job to a new hire."
                        >
                            <textarea
                                rows={8}
                                value={data.instructions}
                                onChange={(event) => setData('instructions', event.target.value)}
                                className={inputClass}
                            />
                        </Field>

                        <div className="rounded-md border border-border">
                            <p className="px-3 py-2.5 text-sm">
                                <span className="font-medium">Starts when:</span> {startsWhen}
                            </p>
                            <details
                                open={Boolean(errors.signals || errors.daily_at || errors.daily_task) || undefined}
                                className="border-t border-border"
                            >
                                <summary className="cursor-pointer px-3 py-2 text-sm text-muted-foreground hover:text-foreground">
                                    Choose when it starts
                                </summary>
                                <div className="space-y-2 px-3 pt-1 pb-3 text-sm">
                                    {errors.signals && <p className="text-sm text-destructive">{errors.signals}</p>}
                                    <label className="flex items-center gap-2">
                                        <input
                                            type="checkbox"
                                            checked={data.intake}
                                            onChange={(event) => setData('intake', event.target.checked)}
                                        />
                                        Someone posts to a public intake address, such as a website form
                                    </label>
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
                                            checked={data.daily_at !== ''}
                                            onChange={(event) =>
                                                setData('daily_at', event.target.checked ? '07:00' : '')
                                            }
                                        />
                                        Every day at a set time, emailing you its summary
                                    </label>
                                    {data.daily_at !== '' && (
                                        <div className="space-y-3 pl-6">
                                            <Field
                                                label="Time"
                                                error={errors.daily_at}
                                                hint="In the portal's time zone."
                                            >
                                                <input
                                                    type="time"
                                                    value={data.daily_at}
                                                    onChange={(event) => setData('daily_at', event.target.value)}
                                                    className={cn(inputClass, 'w-36')}
                                                />
                                            </Field>
                                            <Field
                                                label="What to do each day"
                                                error={errors.daily_task}
                                                hint="Its task for the daily run, such as a morning digest."
                                            >
                                                <textarea
                                                    rows={3}
                                                    value={data.daily_task}
                                                    onChange={(event) => setData('daily_task', event.target.value)}
                                                    className={inputClass}
                                                />
                                            </Field>
                                        </div>
                                    )}
                                </div>
                            </details>
                        </div>

                        <div className="rounded-md border border-border">
                            <div className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5 text-sm">
                                <span>
                                    <span className="font-medium">Tools:</span>{' '}
                                    {data.tools.length === 0
                                        ? 'none yet, so it can only answer from its instructions.'
                                        : `${data.tools.length} chosen. ${toolSentence(waiting, acting)}`}
                                </span>
                            </div>
                            <details open={toolsError || undefined} className="border-t border-border">
                                <summary className="cursor-pointer px-3 py-2 text-sm text-muted-foreground hover:text-foreground">
                                    Choose tools
                                </summary>
                                <div className="space-y-4 px-3 pt-1 pb-3">
                                    {errors.tools && <p className="text-sm text-destructive">{errors.tools}</p>}
                                    <p className="text-xs text-muted-foreground">
                                        Its role still has to permit a tool. Tools that change something can wait for a
                                        person to approve each use.
                                    </p>
                                    <input
                                        type="search"
                                        value={toolSearch}
                                        onChange={(event) => setToolSearch(event.target.value)}
                                        placeholder="Find a tool, such as invoice or ticket"
                                        className={inputClass}
                                    />
                                    {modules.length === 0 && (
                                        <p className="text-sm text-muted-foreground">No tools match.</p>
                                    )}
                                    {modules.map((module) => (
                                        <div key={module}>
                                            <h3 className="mb-2 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                                                {module}
                                            </h3>
                                            <ul className="space-y-2">
                                                {shown
                                                    .filter((tool) => tool.module === module)
                                                    .map((tool) => {
                                                        const chosen = choice(tool.name);

                                                        return (
                                                            <li
                                                                key={tool.name}
                                                                className="flex items-start justify-between gap-4"
                                                            >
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
                                                                        <span className="font-medium">
                                                                            {tool.title}
                                                                        </span>
                                                                        <span className="block text-xs text-muted-foreground">
                                                                            {tool.description}
                                                                        </span>
                                                                    </span>
                                                                </label>
                                                                {chosen && tool.effect === 'write' && (
                                                                    <select
                                                                        value={chosen.approval ? 'approve' : 'act'}
                                                                        onChange={(event) =>
                                                                            setApproval(
                                                                                tool.name,
                                                                                event.target.value === 'approve',
                                                                            )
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
                            </details>
                        </div>
                    </div>
                </Panel>

                <details open={advancedError || undefined} className="group rounded-lg border bg-card">
                    <summary className="flex cursor-pointer flex-wrap items-baseline justify-between gap-2 px-4 py-3">
                        <span className="text-sm font-semibold">Advanced</span>
                        <span className="text-xs text-muted-foreground">
                            Works as {roleName}, {data.model} at {data.effort} effort,{' '}
                            {data.assigned_clients_only ? 'only its assigned clients' : 'any client'},{' '}
                            {data.active ? 'active' : 'paused'}
                        </span>
                    </summary>
                    <div className="space-y-5 border-t px-4 py-4">
                        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                            <Field
                                label="Works as role"
                                error={errors.role_id}
                                hint="Caps what its tools can do, like a staff member's role."
                            >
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
                            <Field
                                label="Model"
                                error={errors.model}
                                hint="The first one is the most capable. Haiku costs about a fortieth of Opus and suits triage and digests."
                            >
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
                            <Field
                                label="Effort"
                                error={errors.effort}
                                hint="More effort thinks longer and costs more."
                            >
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

                        <div className="space-y-3 text-sm">
                            <Field label="Clients" error={errors.client_ids}>
                                <select
                                    value={data.assigned_clients_only ? 'assigned' : 'any'}
                                    onChange={(event) =>
                                        setData('assigned_clients_only', event.target.value === 'assigned')
                                    }
                                    className={inputClass}
                                >
                                    <option value="any">Any client its role allows</option>
                                    <option value="assigned">Only the clients it's assigned to</option>
                                </select>
                            </Field>
                            <p className="text-xs text-muted-foreground">
                                Assigned clients include their sub-brands. Limited to them, the agent can't see or
                                change another client's records, whatever its role allows.
                            </p>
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

                        <Field
                            label="Monthly budget (USD)"
                            error={errors.monthly_budget}
                            hint="Optional. It pauses until the 1st once it has spent this much on Claude. The overall budget on the Agents page still applies."
                        >
                            <input
                                type="number"
                                min="0"
                                step="1"
                                inputMode="decimal"
                                placeholder="No limit of its own"
                                value={data.monthly_budget}
                                onChange={(event) => setData('monthly_budget', event.target.value)}
                                className={cn(inputClass, 'w-48')}
                            />
                        </Field>

                        <label className="flex items-center gap-2 text-sm">
                            <input
                                type="checkbox"
                                checked={data.active}
                                onChange={(event) => setData('active', event.target.checked)}
                            />
                            Active (turn off to pause it without losing its setup)
                        </label>
                    </div>
                </details>

                <Button type="submit" disabled={processing}>
                    {agent ? 'Save agent' : 'Create agent'}
                </Button>
            </form>
        </AppLayout>
    );
}

function toolSentence(waiting: number, acting: number): string {
    const parts: string[] = [];
    if (waiting > 0) {
        parts.push(`${waiting} ${waiting === 1 ? 'waits' : 'wait'} for your approval before changing anything`);
    }
    if (acting > 0) {
        parts.push(`${acting} ${acting === 1 ? 'acts' : 'act'} on its own`);
    }

    return parts.length === 0 ? 'All of them only read.' : `${parts.join(', ')}.`;
}
