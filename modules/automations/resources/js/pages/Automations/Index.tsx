import { Form, Link } from '@inertiajs/react';

import { Badge, Button, ButtonLink, Cell, Field, PageHeader, Panel, Table, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import { type Automation, type Draft, type Run, type Trigger, runTone, triggerLabel } from './types';

interface Props {
    automations: Automation[];
    drafts: Draft[];
    runs: Run[];
    roles: { id: number; name: string }[];
    triggers: Trigger[];
    ai: boolean;
}

export default function AutomationsIndex({ automations, drafts, runs, roles, triggers, ai }: Props) {
    return (
        <AppLayout title="Automations">
            <PageHeader
                title="Automations"
                description="Rules that run a script when something happens in Tradehall."
                actions={<ButtonLink href="/automations/create">New automation</ButtonLink>}
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    <Panel title="Automations">
                        <Table headers={['Name', 'Runs on', 'Status']} hideOnPhones={[2]} empty="No automations yet.">
                            {automations.map((automation) => (
                                <tr key={automation.id}>
                                    <Cell>
                                        <Link
                                            className="text-primary hover:underline"
                                            href={`/automations/${automation.id}`}
                                        >
                                            {automation.name}
                                        </Link>
                                    </Cell>
                                    <Cell>{triggerLabel(triggers, automation.trigger)}</Cell>
                                    <Cell>
                                        <Badge tone={automation.status === 'active' ? 'good' : 'warn'}>
                                            {automation.status}
                                        </Badge>
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                    <Panel title="Recent runs">
                        <Table
                            headers={['Run', 'Automation', 'When', 'Status']}
                            hideOnPhones={[3]}
                            empty="No runs yet."
                        >
                            {runs.map((run) => (
                                <tr key={run.id}>
                                    <Cell>
                                        <Link
                                            className="text-primary hover:underline"
                                            href={`/automation-runs/${run.id}`}
                                        >
                                            #{run.id}
                                        </Link>
                                    </Cell>
                                    <Cell>{run.automation?.name}</Cell>
                                    <Cell>{formatDateTime(run.created_at)}</Cell>
                                    <Cell>
                                        <Badge tone={runTone[run.status]}>
                                            {run.dry_run ? `test, ${run.status}` : run.status}
                                        </Badge>
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                </div>
                <div className="space-y-6">
                    <Panel title="Describe a rule">
                        <Form action="/automation-drafts" method="post" className="space-y-3">
                            {({ errors, processing }) => (
                                <>
                                    <Field label="What should happen?" error={errors.prompt}>
                                        <textarea
                                            name="prompt"
                                            rows={4}
                                            className={inputClass}
                                            placeholder="When a client signs up, add them to Mailchimp with the tag new-client, and email me if they're on the managed IT plan."
                                        />
                                    </Field>
                                    <Field label="Works as role" error={errors.role_id}>
                                        <select name="role_id" className={inputClass}>
                                            {roles.map((role) => (
                                                <option key={role.id} value={role.id}>
                                                    {role.name}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                    <Button type="submit" disabled={processing || !ai}>
                                        Draft it
                                    </Button>
                                    <p className="text-xs text-muted-foreground">
                                        {ai
                                            ? 'An agent writes the script and tests it on recent events. Nothing goes live until you approve it.'
                                            : 'Connect Claude under Settings > Integrations to have an agent draft automations.'}
                                    </p>
                                </>
                            )}
                        </Form>
                    </Panel>
                    {drafts.length > 0 && (
                        <Panel title="Drafts">
                            <ul className="space-y-2 text-sm">
                                {drafts.map((draft) => (
                                    <li key={draft.id} className="flex items-center justify-between gap-2">
                                        <Link
                                            className="text-primary hover:underline"
                                            href={`/automation-drafts/${draft.id}`}
                                        >
                                            {draft.name ?? `Draft #${draft.id}`}
                                        </Link>
                                        <Badge tone={draft.status === 'ready' ? 'warn' : 'neutral'}>
                                            {draft.status === 'ready' ? 'Review' : 'Drafting'}
                                        </Badge>
                                    </li>
                                ))}
                            </ul>
                        </Panel>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}
